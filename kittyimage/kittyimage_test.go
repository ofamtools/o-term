package kittyimage

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"ofam.dev/o-term/vt"
)

type fakeSurface struct {
	w, h    int
	cells   []vt.Cell
	cx, cy  int
	visible bool
}

func newFakeSurface(w, h int) *fakeSurface {
	return &fakeSurface{w: w, h: h, cells: make([]vt.Cell, w*h)}
}

func (f *fakeSurface) Size() (int, int)         { return f.w, f.h }
func (f *fakeSurface) Cursor() (int, int, bool) { return f.cx, f.cy, f.visible }
func (f *fakeSurface) CellAt(x, y int) vt.Cell {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return vt.Cell{}
	}
	return f.cells[y*f.w+x]
}

func (f *fakeSurface) fillRect(r Rect, ch rune, fg, bg vt.Color) {
	for y := r.Y; y < r.Y+r.H && y < f.h; y++ {
		for x := r.X; x < r.X+r.W && x < f.w; x++ {
			if x >= 0 && y >= 0 {
				f.cells[y*f.w+x] = vt.Cell{Rune: ch, FG: fg, BG: bg, Width: 1}
			}
		}
	}
}

func TestSupported(t *testing.T) {
	cases := []struct {
		name     string
		env      map[string]string
		blockers []string
		want     bool
	}{
		{"ghostty term program", map[string]string{"TERM_PROGRAM": "ghostty"}, nil, true},
		{"ghostty resources", map[string]string{"GHOSTTY_RESOURCES_DIR": "/Applications/Ghostty.app/Contents/Resources/ghostty"}, nil, true},
		{"kitty window", map[string]string{"KITTY_WINDOW_ID": "1"}, nil, true},
		{"wezterm", map[string]string{"TERM_PROGRAM": "WezTerm"}, nil, true},
		{"tmux blocks ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "TMUX": "/tmp/tmux-501/default,1,0"}, nil, false},
		{"screen blocks ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "STY": "1234.pts-0"}, nil, false},
		{"extra blocker blocks ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "BRIGHT_PANE_ID": "pane-1"}, []string{"MAB_PANE_ID", "BRIGHT_PANE_ID"}, false},
		{"unset extra blocker allows ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, []string{"MAB_PANE_ID", "BRIGHT_PANE_ID"}, true},
		{"vs code started from ghostty", map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "vscode", "GHOSTTY_RESOURCES_DIR": "/g"}, nil, false},
		{"kitty started from iterm", map[string]string{"TERM": "xterm-kitty", "TERM_PROGRAM": "iTerm.app"}, nil, true},
		{"plain xterm", map[string]string{"TERM": "xterm-256color"}, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Supported(func(k string) string { return tc.env[k] }, tc.blockers...)
			if got != tc.want {
				t.Fatalf("Supported(%v, %v) = %v, want %v", tc.env, tc.blockers, got, tc.want)
			}
		})
	}
	if Supported(nil) {
		t.Fatal("Supported(nil) = true, want false")
	}
}

func TestWanted(t *testing.T) {
	ghostty := func(k string) string {
		if k == "TERM_PROGRAM" {
			return "ghostty"
		}
		return ""
	}
	xterm := func(k string) string {
		if k == "TERM" {
			return "xterm-256color"
		}
		return ""
	}
	for _, setting := range []string{"emoji", "off", "false", " OFF "} {
		if Wanted(setting, ghostty) {
			t.Fatalf("Wanted(%q, ghostty) = true, want false", setting)
		}
	}
	for _, setting := range []string{"image", "kitty", "on", "true", " KITTY "} {
		if !Wanted(setting, xterm) {
			t.Fatalf("Wanted(%q, xterm) = false, want true", setting)
		}
	}
	if !Wanted("auto", ghostty) || Wanted("auto", xterm) {
		t.Fatal("Wanted(auto) did not delegate to Supported")
	}
}

func TestEncodeTransmitChunksAndRoundTrips(t *testing.T) {
	if got := EncodeTransmit(1, nil); got != "" {
		t.Fatalf("EncodeTransmit(1, nil) = %q, want empty", got)
	}

	// Build a payload large enough to span multiple 4096-byte base64 chunks.
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte("lantern-pixels-0123456789"), 400)...)
	seq := EncodeTransmit(7, png)
	if !strings.HasPrefix(seq, "\x1b_Ga=t,f=100,i=7,q=2,m=1;") {
		t.Fatalf("unexpected transmit prefix: %q", seq[:min(40, len(seq))])
	}

	var payload strings.Builder
	chunks := 0
	for chunk := range strings.SplitSeq(seq, "\x1b\\") {
		if chunk == "" {
			continue
		}
		chunks++
		_, data, ok := strings.Cut(chunk, ";")
		if !ok {
			t.Fatalf("missing payload separator in chunk %q", chunk)
		}
		if len(data) > ChunkLimit {
			t.Fatalf("chunk payload %d exceeds %d", len(data), ChunkLimit)
		}
		payload.WriteString(data)
	}
	if chunks < 3 {
		t.Fatalf("expected >= 3 chunks, got %d", chunks)
	}
	raw, err := base64.StdEncoding.DecodeString(payload.String())
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	if !bytes.Equal(raw, png) {
		t.Fatalf("decoded payload (%d bytes) differs from input (%d bytes)", len(raw), len(png))
	}
}

func TestEncodeControlSequences(t *testing.T) {
	if got := EncodePlace(1, 2, Rect{X: 2, Y: 0, W: 2, H: 1}); got != "\x1b[1;3H\x1b_Ga=p,i=1,p=2,c=2,r=1,C=1,z=1,q=2\x1b\\" {
		t.Fatalf("EncodePlace = %q", got)
	}
	if got := EncodeDeletePlacement(1, 2); got != "\x1b_Ga=d,d=i,i=1,p=2,q=2\x1b\\" {
		t.Fatalf("EncodeDeletePlacement = %q", got)
	}
	if got := EncodeDeleteImage(1); got != "\x1b_Ga=d,d=I,i=1,q=2\x1b\\" {
		t.Fatalf("EncodeDeleteImage = %q", got)
	}
}

func TestSlotLifecycleUploadPlaceSkipHideAndClear(t *testing.T) {
	scr := newFakeSurface(40, 10)
	scr.cx, scr.cy, scr.visible = 5, 3, true
	png := []byte{0x89, 'P', 'N', 'G', 1, 2, 3, 4}

	slot := NewSlot(1, 1, png)
	var out bytes.Buffer

	if slot.Active() {
		t.Fatal("slot should not be active before Begin(true)")
	}
	slot.Begin(true)
	if !slot.Active() {
		t.Fatal("slot should be active after Begin(true)")
	}
	slot.Mark(Rect{X: 2, Y: 0, W: 2, H: 1})
	slot.Sync(&out, scr, 0)
	first := out.String()
	if !strings.Contains(first, "a=t,f=100,i=1,q=2") {
		t.Fatalf("first sync missing transmit: %q", first)
	}
	if !strings.Contains(first, "\x1b[1;3H\x1b_Ga=p,i=1,p=1,c=2,r=1,C=1,z=1,q=2\x1b\\") {
		t.Fatalf("first sync missing placement at row 1 col 3: %q", first)
	}
	if !strings.Contains(first, "\x1b[4;6H\x1b[?25h") {
		t.Fatalf("first sync did not restore cursor: %q", first)
	}

	// Second unchanged frame: emits nothing.
	out.Reset()
	slot.Begin(true)
	slot.Mark(Rect{X: 2, Y: 0, W: 2, H: 1})
	slot.Sync(&out, scr, 0)
	if out.Len() != 0 {
		t.Fatalf("unchanged frame should emit nothing, got %q", out.String())
	}

	// Recoloring cells under the slot re-places without re-uploading (WezTerm behavior).
	const place = "a=p,i=1,p=1"
	out.Reset()
	scr.fillRect(Rect{X: 2, Y: 0, W: 2, H: 1}, ' ', vt.ColorDefault, vt.RGB(200, 80, 20))
	slot.Sync(&out, scr, 2)
	if got := out.String(); !strings.Contains(got, place) || strings.Contains(got, "a=t") {
		t.Fatalf("recolored slot should place again without upload, got %q", got)
	}

	// Same recolored cells again: emits nothing.
	out.Reset()
	slot.Sync(&out, scr, 2)
	if out.Len() != 0 {
		t.Fatalf("unchanged recolored cells should emit nothing, got %q", out.String())
	}

	// Full-screen flush re-places without re-uploading.
	out.Reset()
	slot.Sync(&out, scr, 40*10)
	if got := out.String(); !strings.Contains(got, place) || strings.Contains(got, "a=t") {
		t.Fatalf("full redraw should place again without upload, got %q", got)
	}

	// Invalidate forces re-placement without re-uploading.
	out.Reset()
	slot.Invalidate()
	slot.Sync(&out, scr, 0)
	if got := out.String(); !strings.Contains(got, place) || strings.Contains(got, "a=t") {
		t.Fatalf("Invalidate should force placement without upload, got %q", got)
	}

	// Slot overwritten by text: deletes placement.
	out.Reset()
	scr.fillRect(Rect{X: 2, Y: 0, W: 2, H: 1}, 'X', vt.ColorDefault, vt.ColorDefault)
	slot.Begin(true)
	slot.Mark(Rect{X: 2, Y: 0, W: 2, H: 1})
	slot.Sync(&out, scr, 0)
	if got := out.String(); got != "\x1b_Ga=d,d=i,i=1,p=1,q=2\x1b\\" {
		t.Fatalf("covered slot should delete placement, got %q", got)
	}

	// Clear deletes uploaded image; second Clear is a no-op.
	out.Reset()
	slot.Clear(&out)
	if got := out.String(); got != "\x1b_Ga=d,d=I,i=1,q=2\x1b\\" {
		t.Fatalf("Clear should delete image, got %q", got)
	}
	out.Reset()
	slot.Clear(&out)
	if out.Len() != 0 {
		t.Fatalf("second Clear should emit nothing, got %q", out.String())
	}
}

func TestSlotZeroValueConfigureAndLargeRect(t *testing.T) {
	scr := newFakeSurface(80, 28)
	png := []byte{0x89, 'P', 'N', 'G', 9, 8, 7, 6}
	var slot Slot
	var out bytes.Buffer

	// Unconfigured zero-value slot is a safe no-op.
	slot.Begin(true)
	slot.Mark(Rect{X: 1, Y: 1, W: 4, H: 2})
	slot.Sync(&out, scr, 0)
	if out.Len() != 0 {
		t.Fatalf("unconfigured slot should emit nothing, got %q", out.String())
	}

	// Configure lazily (as zero-value wrapper structs do) and place a large splash rect.
	rect := Rect{X: 29, Y: 6, W: 22, H: 11}
	slot.Configure(2, 2, png)
	slot.Begin(true)
	slot.Mark(rect)
	slot.Sync(&out, scr, 80*28)
	first := out.String()
	if !strings.Contains(first, "a=t,f=100,i=2,q=2") {
		t.Fatalf("splash sync missing transmit for image id 2: %q", first)
	}
	if !strings.Contains(first, "\x1b[7;30H\x1b_Ga=p,i=2,p=2,c=22,r=11,C=1,z=1,q=2\x1b\\") {
		t.Fatalf("splash sync missing placement at row 7 col 30: %q", first)
	}
	if strings.Contains(first, "\x1b[?25h") {
		t.Fatalf("hidden cursor should not be shown: %q", first)
	}

	// Identical Configure + unchanged partial flush emits nothing.
	out.Reset()
	slot.Configure(2, 2, png)
	slot.Begin(true)
	slot.Mark(rect)
	slot.Sync(&out, scr, 40)
	if out.Len() != 0 {
		t.Fatalf("unchanged splash frame should emit nothing, got %d bytes", out.Len())
	}

	// Updating PNG triggers re-upload on next Sync.
	out.Reset()
	slot.Configure(2, 2, []byte{0x89, 'P', 'N', 'G', 5, 5, 5, 5})
	slot.Sync(&out, scr, 0)
	if got := out.String(); !strings.Contains(got, "a=t,f=100,i=2,q=2") {
		t.Fatalf("updated PNG should re-upload, got %q", got)
	}

	// Clear frees image id 2.
	out.Reset()
	slot.Clear(&out)
	if got := out.String(); got != "\x1b_Ga=d,d=I,i=2,q=2\x1b\\" {
		t.Fatalf("Clear should delete image id 2, got %q", got)
	}
}
