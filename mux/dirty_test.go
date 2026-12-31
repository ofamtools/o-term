package mux

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDirtyCoalesceBurstAndTrailingDelivery(t *testing.T) {
	var count atomic.Int64
	var latestWritten atomic.Int64
	var lastObserved atomic.Int64

	m := New(func(paneID string) {
		if paneID == "burst-pane" {
			count.Add(1)
			lastObserved.Store(latestWritten.Load())
		}
	})
	defer m.StopAll()

	if got := m.DirtyCoalesce(); got != DefaultDirtyCoalesce {
		t.Fatalf("default DirtyCoalesce = %v, want %v", got, DefaultDirtyCoalesce)
	}

	// Fire 200 rapid dirty triggers for one pane.
	for i := int64(1); i <= 200; i++ {
		latestWritten.Store(i)
		m.fireDirty("burst-pane")
	}

	// Wait for the trailing-edge coalesced notification to fire.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if lastObserved.Load() == 200 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}

	if got := lastObserved.Load(); got != 200 {
		t.Fatalf("trailing dirty state not delivered: lastObserved=%d, want 200", got)
	}
	if got := count.Load(); got < 1 || got > 10 {
		t.Fatalf("coalesced callbacks = %d, want in [1, 10]", got)
	}
	if pending := m.dirty.pendingCount(); pending != 0 {
		t.Fatalf("expected 0 pending timers after trailing delivery, got %d", pending)
	}

	// Verify per-pane independence: bursting pane A must not suppress pane B.
	var paneBCount atomic.Int64
	m.SetDirtyCallback(func(paneID string) {
		if paneID == "pane-b" {
			paneBCount.Add(1)
		}
	})
	for range 50 {
		m.fireDirty("pane-a")
	}
	m.fireDirty("pane-b")
	if got := paneBCount.Load(); got != 1 {
		t.Fatalf("pane-b immediate callback = %d, want 1", got)
	}

	// Verify zero-leak cleanup on forget / StopAll while timers are armed.
	for range 50 {
		m.fireDirty("pane-a")
		m.fireDirty("pane-b")
	}
	m.StopAll()
	if pending := m.dirty.pendingCount(); pending != 0 {
		t.Fatalf("expected 0 pending timers after StopAll, got %d", pending)
	}
	if tracked := m.dirty.trackedCount(); tracked != 0 {
		t.Fatalf("expected 0 tracked entries after StopAll, got %d", tracked)
	}
}

func TestDirtyCoalesceDisabledInstantMode(t *testing.T) {
	var count atomic.Int64
	m := New(func(string) { count.Add(1) })
	defer m.StopAll()

	m.SetDirtyCoalesce(0)
	if got := m.DirtyCoalesce(); got != 0 {
		t.Fatalf("DirtyCoalesce = %v, want 0", got)
	}
	for range 200 {
		m.fireDirty("instant-pane")
	}
	if got := count.Load(); got != 200 {
		t.Fatalf("instant mode callbacks = %d, want 200", got)
	}
}

func TestDirtyCoalesceCloseStopsPendingTimer(t *testing.T) {
	m := New(func(string) {})
	defer m.StopAll()

	m.SetDirtyCoalesce(100 * time.Millisecond)
	info, err := m.Spawn(SpawnOptions{
		ID:      "close-timer-pane",
		Harness: "shell",
		Command: "printf 'hello\\n'; sleep 5",
		Cols:    80,
		Rows:    20,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}

	// Wait for initial output, then trigger rapid dirty events so a 100ms timer is armed.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if txt, _ := m.SnapshotText(info.ID); strings.Contains(txt, "hello") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for range 20 {
		m.fireDirty(info.ID)
	}
	if pending := m.dirty.pendingCount(); pending == 0 {
		t.Fatalf("expected an armed coalescing timer before Close")
	}

	if err := m.Close(info.ID); err != nil {
		t.Fatalf("close: %v", err)
	}
	if pending := m.dirty.pendingCount(); pending != 0 {
		t.Fatalf("expected 0 pending timers immediately after Close, got %d", pending)
	}
	if tracked := m.dirty.trackedCount(); tracked != 0 {
		t.Fatalf("expected 0 tracked entries immediately after Close, got %d", tracked)
	}

	// Verify cancelled trailing timer never fires after forget/StopAll.
	var postForget atomic.Int64
	var armed atomic.Bool
	m.SetDirtyCallback(func(id string) {
		if id == "synthetic-pane" && armed.Load() {
			postForget.Add(1)
		}
	})
	for range 10 {
		m.fireDirty("synthetic-pane")
	}
	if pending := m.dirty.pendingCount(); pending != 1 {
		t.Fatalf("expected 1 armed timer for synthetic-pane, got %d", pending)
	}
	m.fireDirtyAndForget("synthetic-pane")
	armed.Store(true)
	if pending := m.dirty.pendingCount(); pending != 0 {
		t.Fatalf("expected 0 pending timers after forget, got %d", pending)
	}
	time.Sleep(130 * time.Millisecond)
	if got := postForget.Load(); got != 0 {
		t.Fatalf("leaked timer fired %d callbacks after forget, want 0", got)
	}
}
