// Package kittyimage encodes and tracks terminal images using the Kitty Graphics Protocol.
package kittyimage

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// ChunkLimit is the maximum base64 payload size allowed per Kitty graphics escape sequence.
const ChunkLimit = 4096

// Rect is a 0-based terminal cell rectangle where an image placement lives.
type Rect struct {
	X, Y, W, H int
}

// Wanted reports whether a user image-mode setting asks for Kitty graphics in this terminal.
// Recognized values are "emoji"/"off"/"false" (disabled) and "image"/"kitty"/"on"/"true" (forced on).
// Any other value (including "" and "auto") falls back to Supported.
func Wanted(setting string, getenv func(string) string, extraBlockers ...string) bool {
	switch strings.ToLower(strings.TrimSpace(setting)) {
	case "emoji", "off", "false":
		return false
	case "image", "kitty", "on", "true":
		return true
	default:
		return Supported(getenv, extraBlockers...)
	}
}

// Supported reports whether the terminal displays Kitty graphics without an intervening
// multiplexer swallowing them. TERM and TERM_PROGRAM are set by the terminal itself, so they
// take precedence over environment variables inherited from a parent terminal. Any non-empty
// variable listed in extraBlockers also disables Kitty graphics (in addition to TMUX and STY).
func Supported(getenv func(string) string, extraBlockers ...string) bool {
	if getenv == nil {
		return false
	}
	env := func(name string) string { return strings.ToLower(strings.TrimSpace(getenv(name))) }
	if env("TMUX") != "" || env("STY") != "" {
		return false
	}
	for _, name := range extraBlockers {
		if name != "" && env(name) != "" {
			return false
		}
	}
	if term := env("TERM"); strings.Contains(term, "ghostty") || strings.Contains(term, "kitty") {
		return true
	}
	switch env("TERM_PROGRAM") {
	case "ghostty", "kitty", "wezterm":
		return true
	case "":
		return env("KITTY_WINDOW_ID") != "" || env("GHOSTTY_RESOURCES_DIR") != ""
	default:
		return false
	}
}

// EncodeTransmit encodes PNG image bytes as chunked Kitty graphics transmit sequences for id.
func EncodeTransmit(id uint32, png []byte) string {
	if len(png) == 0 {
		return ""
	}
	encoded := base64.StdEncoding.EncodeToString(png)
	var b strings.Builder
	for off := 0; off < len(encoded); off += ChunkLimit {
		end := min(off+ChunkLimit, len(encoded))
		more := 0
		if end < len(encoded) {
			more = 1
		}
		if off == 0 {
			fmt.Fprintf(&b, "\x1b_Ga=t,f=100,i=%d,q=2,m=%d;%s\x1b\\", id, more, encoded[off:end])
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;%s\x1b\\", more, encoded[off:end])
		}
	}
	return b.String()
}

// EncodePlace encodes a cursor move and Kitty graphics placement sequence for image id in r.
func EncodePlace(id, placement uint32, r Rect) string {
	return fmt.Sprintf("\x1b[%d;%dH\x1b_Ga=p,i=%d,p=%d,c=%d,r=%d,C=1,z=1,q=2\x1b\\", r.Y+1, r.X+1, id, placement, r.W, r.H)
}

// EncodeDeletePlacement deletes one placement while keeping the transmitted image data cached.
func EncodeDeletePlacement(id, placement uint32) string {
	return fmt.Sprintf("\x1b_Ga=d,d=i,i=%d,p=%d,q=2\x1b\\", id, placement)
}

// EncodeDeleteImage deletes all placements for id and frees the image data in the terminal.
func EncodeDeleteImage(id uint32) string {
	return fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id)
}
