//go:build !nosystemd && linux
// +build !nosystemd,linux

package logsource

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/coreos/go-systemd/v22/sdjournal"
	"github.com/stretchr/testify/assert"
)

func TestNewSystemdLogSource(t *testing.T) {
	j := &fakeSystemdJournal{}
	src, err := NewSystemdLogSource(j, "apath", "aunit", "aslice")
	if err != nil {
		t.Fatalf("NewSystemdLogSource failed: %v", err)
	}

	assert.Equal(t, []string{"_SYSTEMD_SLICE=aslice"}, j.addMatchCalls, "A match should be added for slice.")
	assert.Equal(t, 1, j.seekTailCalls, "A call to SeekTail should be made.")
	assert.Equal(t, []uint64{1}, j.previousSkipCalls, "The last entry should be the starting position.")
	assert.Empty(t, j.seekRealtimeCalls, "No seek by time should be needed.")
	assert.Equal(t, 0, len(j.waitCalls), "No call to Wait should be made yet.")

	if err := src.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	assert.Equal(t, 1, j.closeCalls, "A call to Close should be made.")
}

func TestNewSystemdLogSource_NoMatchingEntry(t *testing.T) {
	j := &fakeSystemdJournal{empty: true}
	src, err := NewSystemdLogSource(j, "apath", "aunit", "aslice")
	if err != nil {
		t.Fatalf("NewSystemdLogSource failed: %v", err)
	}
	defer src.Close()

	assert.Equal(t, []uint64{uint64(timeNow().UnixMicro())}, j.seekRealtimeCalls, "Without an entry to start from, reading should start from now.")
}

func TestSystemdLogSource_Path(t *testing.T) {
	j := &fakeSystemdJournal{}
	src, err := NewSystemdLogSource(j, "apath", "aunit", "aslice")
	if err != nil {
		t.Fatalf("NewSystemdLogSource failed: %v", err)
	}
	defer src.Close()

	assert.Equal(t, "apath", src.Path(), "Path should be set by New.")
}

func TestSystemdLogSource_Read(t *testing.T) {
	ctx := context.Background()

	j := &fakeSystemdJournal{
		getEntryValues: []sdjournal.JournalEntry{
			{
				Fields: map[string]string{
					"_HOSTNAME":         "ahost",
					"SYSLOG_IDENTIFIER": "anid",
					"_PID":              "123",
					"MESSAGE":           "aline",
				},
				RealtimeTimestamp: 1234567890000000,
			},
		},
		nextValues: []uint64{1},
	}
	src, err := NewSystemdLogSource(j, "apath", "aunit", "aslice")
	if err != nil {
		t.Fatalf("NewSystemdLogSource failed: %v", err)
	}
	defer src.Close()

	s, err := src.Read(ctx)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	assert.Empty(t, j.waitCalls, "An entry that is already there should be read without waiting.")
	assert.Equal(t, "Feb 13 23:31:30 ahost anid[123]: aline", s, "Read should get data from the journal entry.")
}

func TestSystemdLogSource_ReadEOF(t *testing.T) {
	ctx := context.Background()

	j := &fakeSystemdJournal{
		nextValues: []uint64{0},
	}
	src, err := NewSystemdLogSource(j, "apath", "aunit", "aslice")
	if err != nil {
		t.Fatalf("NewSystemdLogSource failed: %v", err)
	}
	defer src.Close()

	_, err = src.Read(ctx)
	assert.Equal(t, SystemdNoMoreEntries, err, "Should interpret Next 0 as no more entries.")
	assert.Equal(t, []time.Duration{10 * time.Second}, j.waitCalls, "A Wait call should be made")
}

func TestSystemdLogSource_ReadBurst(t *testing.T) {
	ctx := context.Background()

	j := &fakeSystemdJournal{
		getEntryValues: []sdjournal.JournalEntry{
			{Fields: map[string]string{"MESSAGE": "first"}},
			{Fields: map[string]string{"MESSAGE": "second"}},
			{Fields: map[string]string{"MESSAGE": "third"}},
		},
		nextValues: []uint64{1, 1, 1},
		// journald sends one notification for a whole batch of entries
		waitValues: []int{sdjournal.SD_JOURNAL_APPEND},
	}
	src, err := NewSystemdLogSource(j, "apath", "aunit", "aslice")
	if err != nil {
		t.Fatalf("NewSystemdLogSource failed: %v", err)
	}
	defer src.Close()

	for _, message := range []string{"first", "second", "third"} {
		s, err := src.Read(ctx)
		if err != nil {
			t.Fatalf("Read failed: %v", err)
		}
		assert.Contains(t, s, message)
	}
}

func TestSystemdLogSource_ReadAfterRotation(t *testing.T) {
	ctx := context.Background()

	j := &fakeSystemdJournal{
		getEntryValues: []sdjournal.JournalEntry{
			{Fields: map[string]string{"MESSAGE": "aline"}},
		},
		nextValues: []uint64{0, 1},
		waitValues: []int{sdjournal.SD_JOURNAL_INVALIDATE},
	}
	src, err := NewSystemdLogSource(j, "apath", "aunit", "aslice")
	if err != nil {
		t.Fatalf("NewSystemdLogSource failed: %v", err)
	}
	defer src.Close()

	s, err := src.Read(ctx)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	assert.Contains(t, s, "aline")
	assert.Equal(t, 1, j.seekTailCalls, "Rotation should not move the read position.")
}

func TestMain(m *testing.M) {
	// We compare Unix timestamps to date strings, so make it deterministic.
	os.Setenv("TZ", "UTC")
	timeNow = func() time.Time { return time.Date(2009, 2, 13, 23, 31, 30, 0, time.UTC) }
	defer func() {
		timeNow = time.Now
	}()

	os.Exit(m.Run())
}

type fakeSystemdJournal struct {
	getEntryError     error
	nextError         error
	getEntryValues    []sdjournal.JournalEntry
	nextValues        []uint64
	addMatchCalls     []string
	previousSkipCalls []uint64
	waitCalls         []time.Duration
	waitValues        []int
	closeCalls        int
	seekRealtimeCalls []uint64
	seekTailCalls     int
	empty             bool
}

func (j *fakeSystemdJournal) AddMatch(match string) error {
	j.addMatchCalls = append(j.addMatchCalls, match)
	return nil
}

func (j *fakeSystemdJournal) Close() error {
	j.closeCalls++
	return nil
}

func (j *fakeSystemdJournal) GetEntry() (*sdjournal.JournalEntry, error) {
	if len(j.getEntryValues) == 0 {
		return nil, j.getEntryError
	}
	e := j.getEntryValues[0]
	j.getEntryValues = j.getEntryValues[1:]
	return &e, nil
}

func (j *fakeSystemdJournal) Next() (uint64, error) {
	if len(j.nextValues) == 0 {
		return 0, j.nextError
	}
	v := j.nextValues[0]
	j.nextValues = j.nextValues[1:]
	return v, nil
}

func (j *fakeSystemdJournal) SeekRealtimeUsec(usec uint64) error {
	j.seekRealtimeCalls = append(j.seekRealtimeCalls, usec)
	return nil
}

func (j *fakeSystemdJournal) SeekTail() error {
	j.seekTailCalls++
	return nil
}

func (j *fakeSystemdJournal) PreviousSkip(skip uint64) (uint64, error) {
	j.previousSkipCalls = append(j.previousSkipCalls, skip)
	if j.empty {
		return 0, nil
	}
	return skip, nil
}

func (j *fakeSystemdJournal) Wait(timeout time.Duration) int {
	j.waitCalls = append(j.waitCalls, timeout)
	if j.waitValues != nil {
		if len(j.waitValues) == 0 {
			return sdjournal.SD_JOURNAL_NOP
		}
		v := j.waitValues[0]
		j.waitValues = j.waitValues[1:]
		return v
	}
	if len(j.waitCalls) == 1 {
		// first wait call
		return sdjournal.SD_JOURNAL_INVALIDATE
	}
	return sdjournal.SD_JOURNAL_APPEND
}
