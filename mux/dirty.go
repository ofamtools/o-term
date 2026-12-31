package mux

import (
	"sync"
	"time"
)

// DefaultDirtyCoalesce is the default per-pane trailing-edge coalescing window
// (~60Hz) applied to bursty PTY dirty notifications.
const DefaultDirtyCoalesce = 16 * time.Millisecond

type dirtyEntry struct {
	timer    *time.Timer
	lastFire time.Time
	gen      uint64
}

// dirtyCoalescer collapses rapid per-pane dirty notifications into a bounded
// cadence while guaranteeing a trailing-edge callback after every burst.
// Strictly encapsulated.
type dirtyCoalescer struct {
	mu       sync.Mutex
	interval time.Duration
	panes    map[string]*dirtyEntry
	emit     func(paneID string)
}

func newDirtyCoalescer(emit func(paneID string), interval time.Duration) *dirtyCoalescer {
	if interval < 0 {
		interval = 0
	}
	return &dirtyCoalescer{
		interval: interval,
		panes:    make(map[string]*dirtyEntry),
		emit:     emit,
	}
}

func (c *dirtyCoalescer) setCallback(fn func(paneID string)) {
	c.mu.Lock()
	c.emit = fn
	if fn == nil {
		c.stopAllLocked()
	}
	c.mu.Unlock()
}

func (c *dirtyCoalescer) setInterval(d time.Duration) {
	if d < 0 {
		d = 0
	}
	c.mu.Lock()
	c.interval = d
	var flush []string
	var emit func(string)
	if d == 0 {
		emit = c.emit
		for id, ent := range c.panes {
			if ent.timer != nil {
				ent.gen++
				ent.timer.Stop()
				ent.timer = nil
				ent.lastFire = time.Now()
				flush = append(flush, id)
			}
		}
	}
	c.mu.Unlock()
	if emit != nil {
		for _, id := range flush {
			emit(id)
		}
	}
}

func (c *dirtyCoalescer) getInterval() time.Duration {
	c.mu.Lock()
	d := c.interval
	c.mu.Unlock()
	return d
}

// trigger records a dirty notification for paneID. When coalescing is enabled
// (interval > 0), the first trigger after a quiet period fires immediately and
// subsequent rapid triggers arm at most one trailing timer per pane.
func (c *dirtyCoalescer) trigger(paneID string) {
	c.mu.Lock()
	emit := c.emit
	if emit == nil {
		c.mu.Unlock()
		return
	}
	interval := c.interval
	if interval <= 0 {
		c.mu.Unlock()
		emit(paneID)
		return
	}
	now := time.Now()
	ent := c.panes[paneID]
	if ent == nil {
		ent = &dirtyEntry{}
		c.panes[paneID] = ent
	}
	if ent.timer != nil {
		c.mu.Unlock()
		return
	}
	elapsed := now.Sub(ent.lastFire)
	if ent.lastFire.IsZero() || elapsed >= interval {
		ent.lastFire = now
		c.mu.Unlock()
		emit(paneID)
		return
	}
	wait := interval - elapsed
	ent.gen++
	gen := ent.gen
	ent.timer = time.AfterFunc(wait, func() {
		c.fireTimer(paneID, gen)
	})
	c.mu.Unlock()
}

func (c *dirtyCoalescer) fireTimer(paneID string, gen uint64) {
	c.mu.Lock()
	ent := c.panes[paneID]
	if ent == nil || ent.gen != gen || ent.timer == nil {
		c.mu.Unlock()
		return
	}
	ent.timer = nil
	ent.lastFire = time.Now()
	emit := c.emit
	c.mu.Unlock()
	if emit != nil {
		emit(paneID)
	}
}

// flush cancels any pending coalesced timer for paneID and fires onDirty immediately.
func (c *dirtyCoalescer) flush(paneID string) {
	c.mu.Lock()
	if ent := c.panes[paneID]; ent != nil {
		ent.gen++
		if ent.timer != nil {
			ent.timer.Stop()
			ent.timer = nil
		}
		ent.lastFire = time.Now()
	}
	emit := c.emit
	c.mu.Unlock()
	if emit != nil {
		emit(paneID)
	}
}

// flushAndForget stops any pending timer for paneID, removes its coalescer state,
// and fires onDirty immediately so subscribers observe exit/close without delay.
func (c *dirtyCoalescer) flushAndForget(paneID string) {
	c.mu.Lock()
	if ent := c.panes[paneID]; ent != nil {
		ent.gen++
		if ent.timer != nil {
			ent.timer.Stop()
			ent.timer = nil
		}
		delete(c.panes, paneID)
	}
	emit := c.emit
	c.mu.Unlock()
	if emit != nil {
		emit(paneID)
	}
}

// clear stops all pending timers, removes all pane entries, and clears the callback.
func (c *dirtyCoalescer) clear() {
	c.mu.Lock()
	c.emit = nil
	c.stopAllLocked()
	c.mu.Unlock()
}

func (c *dirtyCoalescer) stopAllLocked() {
	for id, ent := range c.panes {
		ent.gen++
		if ent.timer != nil {
			ent.timer.Stop()
			ent.timer = nil
		}
		delete(c.panes, id)
	}
}

func (c *dirtyCoalescer) pendingCount() int {
	c.mu.Lock()
	n := 0
	for _, ent := range c.panes {
		if ent.timer != nil {
			n++
		}
	}
	c.mu.Unlock()
	return n
}

func (c *dirtyCoalescer) trackedCount() int {
	c.mu.Lock()
	n := len(c.panes)
	c.mu.Unlock()
	return n
}
