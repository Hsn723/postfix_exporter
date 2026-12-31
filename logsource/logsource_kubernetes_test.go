package logsource

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alecthomas/kingpin/v2"
	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func TestKubernetesLogSourceFactory_Init(t *testing.T) {
	app := kingpin.New("test", "test")
	factory := &kubernetesLogSourceFactory{enable: true}

	factory.Init(app)

	// Parse some test flags
	args := []string{
		"--kubernetes.enable",
		"--kubernetes.namespace", "default",
		"--kubernetes.service", "postfix-svc",
		"--kubernetes.container", "postfix",
		"--kubernetes.kubeconfig", "/path/to/kubeconfig",
	}

	_, err := app.Parse(args)
	assert.NoError(t, err)

	assert.True(t, factory.enable)
	assert.Equal(t, "default", factory.namespace)
	assert.Equal(t, "postfix-svc", factory.serviceName)
	assert.Equal(t, "postfix", factory.containerName)
	assert.Equal(t, "/path/to/kubeconfig", factory.kubeconfigPath)
}

func TestKubernetesLogSourceFactory_New_NoConfig(t *testing.T) {
	ctx := context.Background()
	factory := &kubernetesLogSourceFactory{enable: true}

	// Should return nil when not configured
	src, err := factory.New(ctx)
	assert.NoError(t, err)
	assert.Nil(t, src)
}

func TestKubernetesLogSource_Path(t *testing.T) {
	source := &KubernetesLogSource{
		namespace:     "test-namespace",
		podName:       "test-pod",
		containerName: "test-container",
	}
	expected := "kubernetes://test-namespace/test-pod/test-container"
	assert.Equal(t, expected, source.Path())
}

func TestKubernetesLogSourceFactory_EnvironmentVariables(t *testing.T) {
	// Set environment variables
	os.Setenv("KUBERNETES_POD_NAME", "test-pod-from-env")
	os.Setenv("KUBERNETES_NAMESPACE", "test-ns-from-env")
	os.Setenv("KUBERNETES_SERVICE", "test-postfix-svc")
	os.Setenv("KUBERNETES_CONTAINER", "test-container-from-env")

	defer func() {
		// Clean up environment variables
		os.Unsetenv("KUBERNETES_POD_NAME")
		os.Unsetenv("KUBERNETES_NAMESPACE")
		os.Unsetenv("KUBERNETES_SERVICE")
		os.Unsetenv("KUBERNETES_CONTAINER")
	}()

	// Create a new kingpin app and factory
	app := kingpin.New("test", "test")
	factory := &kubernetesLogSourceFactory{enable: true}
	factory.Init(app)

	// Parse empty args (should use environment variables)
	_, err := app.Parse([]string{})
	assert.NoError(t, err)

	// Verify environment variables were used
	assert.Equal(t, "test-pod-from-env", factory.podName)
	assert.Equal(t, "test-ns-from-env", factory.namespace)
	assert.Equal(t, "test-postfix-svc", factory.serviceName)
	assert.Equal(t, "test-container-from-env", factory.containerName)
}

// fakeAPIServer serves a running pod and its logs after a number of failures.
type fakeAPIServer struct {
	podFailures atomic.Int32
	logFailures atomic.Int32
	logRequests atomic.Int32
}

func (s *fakeAPIServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/log") {
		s.logRequests.Add(1)
		if s.logFailures.Add(-1) >= 0 {
			http.Error(w, "502 Bad Gateway", http.StatusBadGateway)
			return
		}
		fmt.Fprintln(w, "test log line")
		return
	}
	if s.podFailures.Add(-1) >= 0 {
		http.Error(w, "502 Bad Gateway", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"kind":"Pod","apiVersion":"v1","metadata":{"name":"test-pod"},"status":{"phase":"Running"}}`)
}

func setupTestLogSource(t *testing.T, api *fakeAPIServer, retryDelay time.Duration) (*KubernetesLogSource, *kubernetesLogSourceFactory) {
	t.Helper()
	backoff := logStreamBackoff
	logStreamBackoff = wait.Backoff{Duration: retryDelay, Factor: 2, Steps: 4}
	t.Cleanup(func() { logStreamBackoff = backoff })

	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	clientset, err := kubernetes.NewForConfig(&rest.Config{Host: server.URL})
	assert.NoError(t, err)

	fuse := &atomic.Bool{}
	source := &KubernetesLogSource{
		clientset:     clientset,
		fuse:          fuse,
		namespace:     "test-namespace",
		podName:       "test-pod",
		containerName: "test-container",
	}
	factory := &kubernetesLogSourceFactory{
		clientset:   clientset,
		fuse:        fuse,
		namespace:   source.namespace,
		podName:     source.podName,
		watchedPods: []string{source.podName},
		enable:      true,
	}
	return source, factory
}

func TestKubernetesLogSource_Read_TransientError(t *testing.T) {
	ctx := context.Background()
	api := &fakeAPIServer{}
	api.podFailures.Store(1)
	api.logFailures.Store(2)
	source, factory := setupTestLogSource(t, api, time.Millisecond)

	line, err := source.Read(ctx)
	assert.NoError(t, err)
	assert.Equal(t, "test log line", line)
	assert.Equal(t, int32(3), api.logRequests.Load())
	assert.False(t, factory.Watchdog(ctx))
}

func TestKubernetesLogSource_Read_PermanentError(t *testing.T) {
	ctx := context.Background()
	api := &fakeAPIServer{}
	api.logFailures.Store(100)
	source, factory := setupTestLogSource(t, api, time.Millisecond)
	assert.False(t, factory.Watchdog(ctx))

	_, err := source.Read(ctx)
	assert.ErrorContains(t, err, "giving up after 4 attempts")
	assert.Equal(t, int32(4), api.logRequests.Load())
	assert.True(t, factory.Watchdog(ctx))

	// Should not reload while the API server is unavailable
	api.podFailures.Store(1)
	assert.False(t, factory.Watchdog(ctx))
	assert.True(t, factory.Watchdog(ctx))
}

func TestKubernetesLogSource_Read_ContextCancelled(t *testing.T) {
	api := &fakeAPIServer{}
	api.podFailures.Store(100)
	source, factory := setupTestLogSource(t, api, time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := source.Read(ctx)
	assert.ErrorContains(t, err, context.DeadlineExceeded.Error())
	assert.False(t, factory.fuse.Load())
}
