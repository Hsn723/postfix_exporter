package exporter

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/hsn723/postfix_exporter/logsource"
	"github.com/prometheus/client_golang/prometheus"
	io_prometheus_client "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
)

// flakyLogSource fails to open its stream a number of times, then returns lines.
type flakyLogSource struct {
	logsource.LogSourceDefaults

	mu       sync.Mutex
	failures int
	reads    int
}

func (s *flakyLogSource) Path() string { return "flaky" }

func (s *flakyLogSource) Read(ctx context.Context) (string, error) {
	s.mu.Lock()
	s.reads++
	if s.failures > 0 {
		s.failures--
		s.mu.Unlock()
		return "", logsource.ErrLogStreamUnavailable
	}
	s.mu.Unlock()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(10 * time.Millisecond):
	}
	return "Feb 11 16:49:24 letterman postfix/smtpd[12345]: connect from unknown[192.0.2.1]", nil
}

func TestStartMetricCollection_RetriesUnavailableLogStream(t *testing.T) {
	minDelay, maxDelay := logSourceMinRetryDelay, logSourceMaxRetryDelay
	logSourceMinRetryDelay, logSourceMaxRetryDelay = time.Millisecond, 4*time.Millisecond
	t.Cleanup(func() { logSourceMinRetryDelay, logSourceMaxRetryDelay = minDelay, maxDelay })

	src := &flakyLogSource{failures: 3}
	e := NewPostfixExporter(nil, src, false)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		e.StartMetricCollection(ctx)
		close(done)
	}()

	up := e.postfixUp.WithLabelValues("flaky")
	assert.Eventually(t, func() bool { return gaugeValue(up) == 1 }, 2*time.Second, 5*time.Millisecond,
		"the exporter should read the log source again once its stream is back")

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StartMetricCollection did not return after the context was cancelled")
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	assert.GreaterOrEqual(t, src.reads, 4)
	assert.Equal(t, float64(0), gaugeValue(up))
}

func gaugeValue(g prometheus.Gauge) float64 {
	var m io_prometheus_client.Metric
	if err := g.Write(&m); err != nil {
		return -1
	}
	return m.GetGauge().GetValue()
}
