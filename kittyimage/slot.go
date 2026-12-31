package kittyimage

import (
	"bytes"
	"fmt"
	"io"

	"ofam.dev/o-term/vt"
)

// Surface is the read-only screen buffer queried when syncing an image placement.
// Any screen exposing grid dimensions, hardware cursor state, and cells satisfies Surface.
type Surface interface {
	Size() (int, int)
	Cursor() (int, int, bool)
	CellAt(x, y int) vt.Cell
}

// Slot tracks the upload and placement lifecycle of one Kitty graphics image across frames.
// Call Begin at the start of each frame, Mark when the layout reserves blank cells for the
// image, Sync right after flushing the screen buffer, Invalidate after a resize or screen
// reset, and Clear before leaving the alt screen.
type Slot struct {
	imageID     uint32
	placementID uint32
	png         []byte
	active      bool
	want        bool
	wantRect    Rect
	uploaded    bool
	placed      bool
	lastRect    Rect
	lastCells   []vt.Cell
	forceSync   bool
}

// NewSlot returns a Slot configured for the given Kitty image ID, placement ID, and PNG bytes.
func NewSlot(imageID, placementID uint32, png []byte) Slot {
	return Slot{
		imageID:     imageID,
		placementID: placementID,
		png:         png,
	}
}

// Configure sets or updates the image identity and PNG payload on a Slot.
// It is a no-op when imageID, placementID, and png are unchanged.
func (s *Slot) Configure(imageID, placementID uint32, png []byte) {
	if s.imageID == imageID && s.placementID == placementID && sameBytes(s.png, png) {
		return
	}
	s.imageID = imageID
	s.placementID = placementID
	s.png = png
	s.uploaded = false
	s.forceSync = true
}

// Active reports whether the current frame enabled this slot via Begin(true).
func (s *Slot) Active() bool { return s.active }

// Begin starts a frame, resetting any previously marked placement rectangle.
func (s *Slot) Begin(active bool) {
	s.active, s.want, s.wantRect = active, false, Rect{}
}

// Mark records the blank screen rectangle reserved for the image in this frame.
func (s *Slot) Mark(r Rect) {
	if s.active && r.W > 0 && r.H > 0 {
		s.want, s.wantRect = true, r
	}
}

// Invalidate forces the next Sync to re-place the image even if its rect and cells are unchanged.
func (s *Slot) Invalidate() { s.forceSync = true }

// Sync brings the terminal in line with the current frame. Call it right after flushing the
// screen buffer, passing the number of flushed cells. Terminals such as WezTerm wipe a cell-bound
// image whenever its underlying cells are rewritten, so Sync re-places without re-uploading when
// underlying cells change or a full-screen flush occurs.
func (s *Slot) Sync(w io.Writer, surface Surface, flushed int) {
	clear, changed := s.inspectSlot(surface, s.wantRect)
	if !s.active || !s.want || !clear || s.imageID == 0 || len(s.png) == 0 {
		if s.placed && w != nil && s.imageID != 0 {
			_, _ = io.WriteString(w, EncodeDeletePlacement(s.imageID, s.placementID))
		}
		s.placed, s.forceSync = false, false
		return
	}
	sw, sh := surface.Size()
	rewritten := changed || flushed >= sw*sh
	if s.placed && s.lastRect == s.wantRect && !rewritten && !s.forceSync {
		return
	}

	var buf bytes.Buffer
	buf.WriteString("\x1b[?2026h\x1b[?25l")
	if !s.uploaded {
		buf.WriteString(EncodeTransmit(s.imageID, s.png))
	}
	buf.WriteString(EncodePlace(s.imageID, s.placementID, s.wantRect))
	restoreCursor(&buf, surface)
	buf.WriteString("\x1b[?2026l")
	if w != nil {
		_, _ = w.Write(buf.Bytes())
	}

	s.uploaded, s.placed, s.forceSync = true, true, false
	s.lastRect = s.wantRect
	s.captureSlot(surface, s.wantRect)
}

// Clear deletes the image and its placement from the terminal, freeing terminal memory.
func (s *Slot) Clear(w io.Writer) {
	if !s.uploaded && !s.placed {
		return
	}
	if w != nil && s.imageID != 0 {
		_, _ = io.WriteString(w, EncodeDeleteImage(s.imageID))
	}
	s.uploaded, s.placed, s.want, s.lastCells = false, false, false, nil
}

// inspectSlot checks that every cell in r is on screen and blank, and whether any cell
// differs from the cells last captured in s.lastCells.
func (s *Slot) inspectSlot(surface Surface, r Rect) (clear, changed bool) {
	if surface == nil || r.W <= 0 || r.H <= 0 {
		return false, false
	}
	sw, sh := surface.Size()
	if r.X < 0 || r.Y < 0 || r.W > sw-r.X || r.H > sh-r.Y {
		return false, false
	}
	n := r.W * r.H
	changed = len(s.lastCells) != n
	i := 0
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c := surface.CellAt(x, y)
			if c.Rune != 0 && c.Rune != ' ' {
				return false, false
			}
			if !changed && s.lastCells[i] != c {
				changed = true
			}
			i++
		}
	}
	return true, changed
}

// captureSlot snapshots the cells inside r into s.lastCells, reusing backing storage.
func (s *Slot) captureSlot(surface Surface, r Rect) {
	n := r.W * r.H
	if cap(s.lastCells) < n {
		s.lastCells = make([]vt.Cell, 0, n)
	} else {
		s.lastCells = s.lastCells[:0]
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			s.lastCells = append(s.lastCells, surface.CellAt(x, y))
		}
	}
}

func sameBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 || &a[0] == &b[0] {
		return true
	}
	return bytes.Equal(a, b)
}

func restoreCursor(buf *bytes.Buffer, surface Surface) {
	cx, cy, visible := surface.Cursor()
	if !visible {
		return
	}
	sw, sh := surface.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	fmt.Fprintf(buf, "\x1b[%d;%dH\x1b[?25h", max(1, min(cy+1, sh)), max(1, min(cx+1, sw)))
}
