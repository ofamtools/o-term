package mux

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// KeyProtocol is the form in which a program asked for its keys: flags of the
// Kitty keyboard protocol, or a level of xterm's modifyOtherKeys. The zero
// value means legacy terminal encoding.
type KeyProtocol struct {
	Kitty  int
	Modify int
}

// DecodedKey is one key event decoded from raw terminal bytes, ready to be
// encoded for a pane's active KeyProtocol or for legacy terminal input.
type DecodedKey struct {
	Legacy  []byte
	RawFor  func(KeyProtocol) []byte
	NewLine bool
}

// KeyDecoder splits raw terminal input bytes into individual DecodedKeys.
type KeyDecoder func(raw []byte) []DecodedKey

const (
	kittyDisambiguate = 1 << iota
	kittyEvents
	kittyAlternates
	kittyAllKeys
	kittyText
)

const (
	modShift = 1 << iota
	modAlt
	modCtrl
	modSuper
	modHyper
	modMeta
	modLocks = 64 | 128
)

type keyToken struct {
	name string
	r    rune
	raw  []byte
}

type keyStroke struct {
	code    int
	shifted int
	mods    int
	event   string // "", "2" repeat, "3" release
}

// DecodeKeys parses raw terminal input bytes into DecodedKeys capable of
// translating between legacy VT sequences, Kitty CSI-u, and xterm modifyOtherKeys.
func DecodeKeys(buf []byte) []DecodedKey {
	tokens := decodeKeyTokens(buf)
	out := make([]DecodedKey, len(tokens))
	for i, tok := range tokens {
		k := tok
		out[i] = DecodedKey{
			Legacy:  k.legacyRaw(),
			RawFor:  k.rawFor,
			NewLine: k.newLine(),
		}
	}
	return out
}

func isEnhancedKeySeq(raw []byte) bool {
	if len(raw) < 4 || raw[0] != 0x1b || raw[1] != '[' {
		return false
	}
	last := raw[len(raw)-1]
	if last == 'u' {
		return true
	}
	return last == '~' && len(raw) >= 7 && raw[2] == '2' && raw[3] == '7' && raw[4] == ';'
}

func (k keyToken) legacyRaw() []byte {
	if strings.HasPrefix(k.name, "release:") {
		return nil
	}
	if !isEnhancedKeySeq(k.raw) {
		return k.raw
	}
	switch k.name {
	case "esc", "ctrl+[":
		return []byte{0x1b}
	case "enter", "shift+enter":
		return []byte{'\r'}
	case "tab":
		return []byte{'\t'}
	case "backtab":
		return []byte("\x1b[Z")
	case "backspace":
		return []byte{0x7f}
	case "space", "shift+space":
		return []byte{' '}
	case "ctrl+space":
		return []byte{0x00}
	case `ctrl+\`:
		return []byte{0x1c}
	case "ctrl+]":
		return []byte{0x1d}
	case "ctrl+^":
		return []byte{0x1e}
	case "ctrl+_":
		return []byte{0x1f}
	case "alt+enter":
		return []byte{0x1b, '\r'}
	case "alt+backspace":
		return []byte{0x1b, 0x7f}
	}
	if rest, ok := strings.CutPrefix(k.name, "ctrl+"); ok && len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z' {
		return []byte{byte(rest[0] - 'a' + 1)}
	}
	if rest, ok := strings.CutPrefix(k.name, "alt+"); ok {
		r, sz := utf8.DecodeRuneInString(rest)
		if r != utf8.RuneError && sz == len(rest) && r >= 0x20 {
			return append([]byte{0x1b}, []byte(rest)...)
		}
	}
	if k.r != 0 {
		return []byte(string(k.r))
	}
	return k.raw
}

func (k keyToken) rawFor(p KeyProtocol) []byte {
	enhanced := p.Kitty&(kittyDisambiguate|kittyAllKeys) != 0
	s, ok := k.stroke()
	release := strings.HasPrefix(k.name, "release:")
	switch {
	case release && (p.Kitty&kittyEvents == 0 || !enhanced):
		return nil
	case !ok && release:
		return k.raw
	case !ok, !enhanced && p.Modify == 0:
		return k.legacyRaw()
	case enhanced:
		return s.kitty(p.Kitty)
	}
	return s.modified(k, p.Modify)
}

func (k keyToken) newLine() bool {
	s, ok := k.stroke()
	return ok && s.newLine()
}

func (k keyToken) stroke() (keyStroke, bool) {
	if isEnhancedKeySeq(k.raw) {
		return parseKeyStroke(string(k.raw[2:]))
	}
	if len(k.raw) == 0 || len(k.raw) > 2 && k.raw[0] == 0x1b && (k.raw[1] == '[' || k.raw[1] == 'O') {
		return keyStroke{}, false
	}
	return nameKeyStroke(k.name)
}

func parseKeyStroke(body string) (keyStroke, bool) {
	var s keyStroke
	if rest, ok := strings.CutPrefix(strings.TrimSuffix(body, "~"), "27;"); ok && strings.HasSuffix(body, "~") {
		mods, code, _ := strings.Cut(rest, ";")
		s.code, _ = strconv.Atoi(code)
		s.mods, _ = strconv.Atoi(mods)
	} else {
		fields := strings.Split(strings.TrimSuffix(body, "u"), ";")
		codes := strings.Split(fields[0], ":")
		s.code, _ = strconv.Atoi(codes[0])
		if len(codes) > 1 {
			s.shifted, _ = strconv.Atoi(codes[1])
		}
		if len(fields) > 1 {
			mods, event, _ := strings.Cut(fields[1], ":")
			s.mods, _ = strconv.Atoi(mods)
			if event != "1" {
				s.event = event
			}
		}
	}
	s.mods = max(s.mods-1, 0)
	switch {
	case s.code == 57414: // keypad enter
		s.code = '\r'
	case s.code == '\n' && s.pressed() != 0:
		s.code = '\r'
	case s.code == '\n':
		s.code, s.mods = 'j', s.mods|modCtrl
	case s.code == '[' && s.pressed() == modCtrl:
		s.code, s.mods = 0x1b, s.mods&^modCtrl
	case s.code < 0x10000 && unicode.IsUpper(rune(s.code)):
		s.shifted, s.code = s.code, int(unicode.ToLower(rune(s.code)))
		s.mods |= modShift
	}
	return s, s.code > 0
}

func nameKeyStroke(name string) (keyStroke, bool) {
	var s keyStroke
	if name == "backtab" {
		return keyStroke{code: '\t', mods: modShift}, true
	}
	for _, m := range []struct {
		prefix string
		mod    int
	}{{"ctrl+", modCtrl}, {"alt+", modAlt}, {"super+", modSuper}, {"shift+", modShift}} {
		if rest, ok := strings.CutPrefix(name, m.prefix); ok && rest != "" {
			name, s.mods = rest, s.mods|m.mod
		}
	}
	switch name {
	case "enter":
		s.code = '\r'
	case "tab":
		s.code = '\t'
	case "esc":
		s.code = 0x1b
	case "space":
		s.code = ' '
	case "backspace":
		s.code = 0x7f
	default:
		r, n := utf8.DecodeRuneInString(name)
		if n == 0 || n != len(name) || r == utf8.RuneError {
			return keyStroke{}, false
		}
		s.code = int(r)
		if unicode.IsUpper(r) {
			s.shifted, s.code, s.mods = s.code, int(unicode.ToLower(r)), s.mods|modShift
		}
	}
	return s, true
}

func (s keyStroke) newLine() bool { return s.code == '\r' && s.pressed() != 0 && s.event != "3" }
func (s keyStroke) pressed() int  { return s.mods &^ modLocks }

func (s keyStroke) text() rune {
	if s.pressed()&^modShift != 0 || s.code < 0x20 || s.code == 0x7f || s.code >= 57344 && s.code <= 63743 {
		return 0
	}
	if s.pressed() == 0 || s.code == ' ' {
		return rune(s.code)
	}
	return rune(s.upper())
}

func (s keyStroke) upper() int {
	if s.shifted != 0 {
		return s.shifted
	}
	if up := int(unicode.ToUpper(rune(s.code))); up != s.code {
		return up
	}
	return 0
}

func (s keyStroke) kitty(flags int) []byte {
	text := s.text()
	if flags&kittyAllKeys == 0 {
		plain := s.code == '\r' || s.code == '\t' || s.code == 0x7f
		switch {
		case s.event == "3" && plain:
			return nil
		case s.event == "3":
		case plain && s.pressed() == 0:
			return []byte{byte(s.code)}
		case text != 0:
			return []byte(string(text))
		}
	}
	out := "\x1b[" + strconv.Itoa(s.code)
	if up := s.upper(); flags&kittyAlternates != 0 && s.mods&modShift != 0 && up != 0 {
		out += ":" + strconv.Itoa(up)
	}
	event := s.event
	if flags&kittyEvents == 0 {
		event = ""
	}
	typed := flags&kittyText != 0 && text != 0 && event != "3"
	if s.mods != 0 || event != "" || typed {
		out += ";" + strconv.Itoa(s.mods+1)
	}
	if event != "" {
		out += ":" + event
	}
	if typed {
		out += ";" + strconv.Itoa(int(text))
	}
	return []byte(out + "u")
}

func (s keyStroke) modified(k keyToken, level int) []byte {
	mods := s.pressed()
	if text := s.text(); text != 0 {
		return []byte(string(text))
	}
	switch {
	case mods == 0, s.code == '\t' && mods == modShift:
		return k.legacyRaw()
	case level == 1 && (mods == modAlt || mods == modCtrl && (s.code >= 'a' && s.code <= 'z' || strings.ContainsRune(`[\]^_@ `, rune(s.code)))):
		return k.legacyRaw()
	}
	code := s.code
	if up := s.upper(); mods&modShift != 0 && up != 0 {
		code = up
	}
	return []byte("\x1b[27;" + strconv.Itoa(mods+1) + ";" + strconv.Itoa(code) + "~")
}

func decodeKeyTokens(buf []byte) []keyToken {
	var out []keyToken
	for i := 0; i < len(buf); {
		b := buf[i]
		if b == 0x1b {
			if i+1 >= len(buf) {
				out = append(out, keyToken{name: "esc", raw: []byte{0x1b}})
				i++
				continue
			}
			next := buf[i+1]
			if next == '[' {
				if i+2 < len(buf) && buf[i+2] == 'M' {
					if i+5 < len(buf) {
						out = append(out, keyToken{name: "mouse", raw: append([]byte(nil), buf[i:i+6]...)})
						i += 6
						continue
					}
					break
				}
				end := i + 2
				for end < len(buf) && (buf[end] < 0x40 || buf[end] > 0x7e) {
					end++
				}
				if end < len(buf) {
					out = append(out, decodeCSIToken(buf[i:end+1]))
					i = end + 1
					continue
				}
				out = append(out, keyToken{name: "esc", raw: []byte{0x1b}})
				i++
				continue
			}
			if next == 'O' && i+2 < len(buf) {
				out = append(out, keyToken{name: "ss3", raw: append([]byte(nil), buf[i:i+3]...)})
				i += 3
				continue
			}
			if next == '\r' || next == '\n' {
				out = append(out, keyToken{name: "alt+enter", raw: []byte{0x1b, next}})
				i += 2
				continue
			}
			if next == 0x7f || next == 0x08 {
				out = append(out, keyToken{name: "alt+backspace", raw: []byte{0x1b, next}})
				i += 2
				continue
			}
			r, sz := utf8.DecodeRune(buf[i+1:])
			out = append(out, keyToken{name: fmt.Sprintf("alt+%c", r), raw: append([]byte(nil), buf[i:i+1+sz]...)})
			i += 1 + sz
			continue
		}
		switch b {
		case 0x00:
			out = append(out, keyToken{name: "ctrl+space", raw: []byte{b}})
			i++
		case '\r':
			out = append(out, keyToken{name: "enter", raw: []byte{b}})
			i++
		case '\n':
			out = append(out, keyToken{name: "ctrl+j", raw: []byte{b}})
			i++
		case '\t':
			out = append(out, keyToken{name: "tab", raw: []byte{b}})
			i++
		case 0x7f, 0x08:
			out = append(out, keyToken{name: "backspace", raw: []byte{b}})
			i++
		case 0x1c:
			out = append(out, keyToken{name: `ctrl+\`, raw: []byte{b}})
			i++
		case 0x1d:
			out = append(out, keyToken{name: "ctrl+]", raw: []byte{b}})
			i++
		case 0x1e:
			out = append(out, keyToken{name: "ctrl+^", raw: []byte{b}})
			i++
		case 0x1f:
			out = append(out, keyToken{name: "ctrl+_", raw: []byte{b}})
			i++
		case ' ':
			out = append(out, keyToken{name: "space", r: ' ', raw: []byte{' '}})
			i++
		default:
			if b >= 1 && b <= 26 {
				out = append(out, keyToken{name: fmt.Sprintf("ctrl+%c", rune('a'+(b-1))), raw: []byte{b}})
				i++
				continue
			}
			r, sz := utf8.DecodeRune(buf[i:])
			if r == utf8.RuneError && sz == 1 {
				i++
				continue
			}
			out = append(out, keyToken{name: string(r), r: r, raw: append([]byte(nil), buf[i:i+sz]...)})
			i += sz
		}
	}
	return out
}

func decodeCSIToken(seq []byte) keyToken {
	raw := append([]byte(nil), seq...)
	body := string(seq[2:])
	switch body {
	case "Z":
		return keyToken{name: "backtab", raw: raw}
	case "13;2u", "27;2;13~", "10;2u", "27;2;10~":
		return keyToken{name: "shift+enter", raw: raw}
	case "13;3u", "27;3;13~", "10;3u", "27;3;10~":
		return keyToken{name: "alt+enter", raw: raw}
	case "9;2u", "27;2;9~":
		return keyToken{name: "backtab", raw: raw}
	}
	if tok, ok := decodeKittyCSIToken(body, raw); ok {
		return tok
	}
	if tok, ok := decodeModifyOtherKeysToken(body, raw); ok {
		return tok
	}
	return keyToken{name: "csi:" + body, raw: raw}
}

func formatKeyMods(modParam int, keyName string) string {
	mask := (modParam - 1) & 0x0f
	if mask <= 0 {
		return keyName
	}
	if mask == 1 && keyName == "tab" {
		return "backtab"
	}
	var parts []string
	if mask&4 != 0 {
		parts = append(parts, "ctrl")
	}
	if mask&2 != 0 {
		parts = append(parts, "alt")
	}
	if mask&8 != 0 {
		parts = append(parts, "super")
	}
	if mask&1 != 0 {
		parts = append(parts, "shift")
	}
	parts = append(parts, keyName)
	return strings.Join(parts, "+")
}

func codepointKeyName(cp int) (string, rune) {
	switch cp {
	case 9:
		return "tab", 0
	case 13, 57414:
		return "enter", 0
	case 27:
		return "esc", 0
	case 32:
		return "space", ' '
	case 127, 8:
		return "backspace", 0
	}
	if cp >= 'A' && cp <= 'Z' {
		return string(rune(cp + ('a' - 'A'))), rune(cp)
	}
	if cp >= 0x20 && cp <= 0x10FFFF && utf8.ValidRune(rune(cp)) {
		return string(rune(cp)), rune(cp)
	}
	return "", 0
}

func decodeKittyCSIToken(body string, raw []byte) (keyToken, bool) {
	if len(body) < 2 || body[len(body)-1] != 'u' {
		return keyToken{}, false
	}
	inner := body[:len(body)-1]
	cpPart, modPart, hasMod := strings.Cut(inner, ";")
	cpStr, cpRest, _ := strings.Cut(cpPart, ":")
	shiftedStr, _, _ := strings.Cut(cpRest, ":")
	cp, err := strconv.Atoi(cpStr)
	if err != nil || cp <= 0 {
		return keyToken{}, false
	}
	mod := 1
	release := false
	if hasMod && modPart != "" {
		mStr, evStr, _ := strings.Cut(modPart, ":")
		if m, merr := strconv.Atoi(mStr); merr == nil && m >= 1 {
			mod = m
		}
		release = evStr == "3"
	}
	mask := (mod - 1) & 0x0f
	var name string
	var r rune
	if cp == 10 {
		if mask != 0 {
			name = "enter"
		} else {
			name = "ctrl+j"
		}
	} else {
		name, r = codepointKeyName(cp)
	}
	if name == "" {
		return keyToken{}, false
	}
	full := formatKeyMods(mod, name)
	if mask == 4 && cp == '[' {
		full = "esc"
	}
	if mask == 5 && (cp == '_' || shiftedStr == "95") {
		full = "ctrl+_"
	}
	if mask != 0 && !(mask == 1 && cp == 32) {
		r = 0
	}
	if release {
		return keyToken{name: "release:" + full, raw: raw}, true
	}
	return keyToken{name: full, r: r, raw: raw}, true
}

func decodeModifyOtherKeysToken(body string, raw []byte) (keyToken, bool) {
	if len(body) < 5 || body[len(body)-1] != '~' {
		return keyToken{}, false
	}
	params := strings.Split(body[:len(body)-1], ";")
	if len(params) != 3 || params[0] != "27" {
		return keyToken{}, false
	}
	mod, err1 := strconv.Atoi(params[1])
	cp, err2 := strconv.Atoi(params[2])
	if err1 != nil || err2 != nil {
		return keyToken{}, false
	}
	mask := (mod - 1) & 0x0f
	var name string
	var r rune
	if cp == 10 {
		if mask != 0 {
			name = "enter"
		} else {
			name = "ctrl+j"
		}
	} else {
		name, r = codepointKeyName(cp)
	}
	if name == "" {
		return keyToken{}, false
	}
	if mask != 0 && !(mask == 1 && cp == 32) {
		r = 0
	}
	full := formatKeyMods(mod, name)
	if mask == 4 && cp == '[' {
		full = "esc"
	}
	if mask == 5 && cp == '_' {
		full = "ctrl+_"
	}
	return keyToken{name: full, r: r, raw: raw}, true
}
