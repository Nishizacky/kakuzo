package term

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

// KeyType identifies a key's semantic type.
type KeyType uint8

const (
	KeyRune KeyType = iota
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPgUp
	KeyPgDn
	KeyInsert
	KeyDelete
	KeyBackspace
	KeyTab
	KeyEnter
	KeyEsc
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyResize
	KeyPaste // a complete bracketed-paste payload in Key.Text
)

// Mod is a bitmask of modifier keys.
type Mod uint8

const (
	ModNone Mod = 0
	ModCtrl Mod = 1 << iota
	ModAlt
	ModShift
)

// Key represents one decoded input event.
type Key struct {
	Type KeyType
	Rune rune
	Mod  Mod
	Text string // payload for KeyPaste
}

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
	maxPaste   = 4 << 20 // guard against an unterminated paste
)

// IsRune reports whether the key is a plain (unmodified) printable rune.
func (k Key) IsRune(r rune) bool {
	return k.Type == KeyRune && k.Mod == ModNone && k.Rune == r
}

// IsCtrl reports whether the key is Ctrl+r.
func (k Key) IsCtrl(r rune) bool {
	return k.Type == KeyRune && k.Mod == ModCtrl && k.Rune == r
}

// IsAlt reports whether the key is Alt+r.
func (k Key) IsAlt(r rune) bool {
	return k.Type == KeyRune && k.Mod == ModAlt && k.Rune == r
}

// Parser incrementally decodes UTF-8 and ANSI escape sequences from a byte stream.
type Parser struct {
	buf      []byte
	queue    []Key
	altEsc   bool
	inPaste  bool
	pasteBuf []byte
}

// SetAltEsc controls how ESC followed by a printable rune is decoded. When
// enabled, it becomes Alt+rune (macOS Option-as-Alt); otherwise it stays
// KeyEsc then rune so fast Esc+key sequences are never swallowed.
func (p *Parser) SetAltEsc(v bool) { p.altEsc = v }

// Feed appends bytes and decodes any complete keys into the internal queue.
func (p *Parser) Feed(data []byte) {
	if len(data) == 0 {
		return
	}
	// Collapse CRLF into a single Enter so pasted/terminal CRLF input does
	// not insert blank lines.
	clean := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' && ((len(clean) > 0 && clean[len(clean)-1] == '\r') ||
			(len(clean) == 0 && len(p.buf) > 0 && p.buf[len(p.buf)-1] == '\r')) {
			continue
		}
		clean = append(clean, data[i])
	}
	p.buf = append(p.buf, clean...)
	for len(p.buf) > 0 {
		if p.inPaste {
			if idx := bytes.Index(p.buf, []byte(pasteEnd)); idx >= 0 {
				p.pasteBuf = append(p.pasteBuf, p.buf[:idx]...)
				p.queue = append(p.queue, Key{Type: KeyPaste, Text: string(p.pasteBuf)})
				p.pasteBuf = p.pasteBuf[:0]
				p.inPaste = false
				p.buf = p.buf[idx+len(pasteEnd):]
				continue
			}
			// Hold back any trailing prefix of the end marker so a split
			// ESC[201~ is not swallowed into the paste payload.
			hold := pasteEndPartial(p.buf)
			p.pasteBuf = append(p.pasteBuf, p.buf[:len(p.buf)-hold]...)
			p.buf = append(p.buf[:0], p.buf[len(p.buf)-hold:]...)
			if len(p.pasteBuf) >= maxPaste {
				p.queue = append(p.queue, Key{Type: KeyPaste, Text: string(p.pasteBuf)})
				p.pasteBuf = p.pasteBuf[:0]
				p.inPaste = false
			}
			return
		}
		if bytes.HasPrefix(p.buf, []byte(pasteStart)) {
			p.inPaste = true
			p.buf = p.buf[len(pasteStart):]
			continue
		}
		key, consumed, ok := parseOne(p.buf, p.altEsc)
		if !ok {
			break
		}
		p.queue = append(p.queue, key)
		p.buf = p.buf[consumed:]
	}
}

// Poll returns the next decoded key, if any.
func (p *Parser) Poll() (Key, bool) {
	if len(p.queue) == 0 {
		return Key{}, false
	}
	k := p.queue[0]
	p.queue = p.queue[1:]
	if len(p.queue) == 0 {
		p.queue = p.queue[:0]
	}
	return k, true
}

// NeedsMore reports whether bytes are buffered awaiting more input.
func (p *Parser) NeedsMore() bool { return len(p.buf) > 0 }

// FlushEscape resolves a lone trailing ESC after an input timeout.
func (p *Parser) FlushEscape() {
	if len(p.buf) > 0 && p.buf[0] == 0x1b {
		p.buf = p.buf[1:]
		p.queue = append(p.queue, Key{Type: KeyEsc})
	}
}

// pasteEndPartial returns the length of the longest suffix of b that is a
// proper prefix of pasteEnd, so split end markers can be held until complete.
func pasteEndPartial(b []byte) int {
	for n := len(pasteEnd) - 1; n > 0; n-- {
		if len(b) >= n && bytes.Equal(b[len(b)-n:], []byte(pasteEnd[:n])) {
			return n
		}
	}
	return 0
}

func parseOne(b []byte, altEsc bool) (Key, int, bool) {
	c := b[0]
	if c == 0x1b {
		return parseEscape(b, altEsc)
	}
	if c < 0x20 || c == 0x7f {
		switch c {
		case 0x00:
			return Key{Type: KeyRune, Rune: ' ', Mod: ModCtrl}, 1, true
		case 0x08, 0x7f:
			return Key{Type: KeyBackspace}, 1, true
		case 0x09:
			return Key{Type: KeyTab}, 1, true
		case 0x0d, 0x0a:
			return Key{Type: KeyEnter}, 1, true
		default:
			return Key{Type: KeyRune, Rune: rune('a' + c - 1), Mod: ModCtrl}, 1, true
		}
	}
	r, size := utf8.DecodeRune(b)
	if r == utf8.RuneError && size == 1 {
		if len(b) < 4 && !utf8.FullRune(b) {
			return Key{}, 0, false
		}
		return Key{Type: KeyRune, Rune: utf8.RuneError}, 1, true
	}
	return Key{Type: KeyRune, Rune: r}, size, true
}

func parseEscape(b []byte, altEsc bool) (Key, int, bool) {
	if len(b) < 2 {
		return Key{}, 0, false
	}
	switch b[1] {
	case '[':
		return parseCSI(b)
	case 'O':
		if len(b) < 3 {
			return Key{}, 0, false
		}
		if key, ok := ss3Key(b[2]); ok {
			return key, 3, true
		}
		return Key{Type: KeyEsc}, 1, true
	case 0x1b:
		return Key{Type: KeyEsc, Mod: ModAlt}, 2, true
	default:
		if altEsc {
			// Opt-in (macOS Option-as-Alt): ESC + printable rune becomes Alt+rune.
			r, size := utf8.DecodeRune(b[1:])
			if r == utf8.RuneError && size == 1 && !utf8.FullRune(b[1:]) {
				return Key{}, 0, false // wait for the rest of a multi-byte rune
			}
			if r >= 0x20 && r != 0x7f && r != utf8.RuneError {
				return Key{Type: KeyRune, Rune: r, Mod: ModAlt}, 1 + size, true
			}
		}
		// Default: a lone ESC followed by a printable rune is treated as
		// Escape itself (not Alt+rune), so fast Esc+key sequences never get
		// swallowed. Alt+arrows still work via CSI modifier parameters.
		return Key{Type: KeyEsc}, 1, true
	}
}

func parseCSI(b []byte) (Key, int, bool) {
	// Find the final byte (0x40..0x7E).
	end := 2
	for end < len(b) {
		c := b[end]
		if c >= 0x40 && c <= 0x7e {
			break
		}
		end++
	}
	if end >= len(b) {
		if len(b) > 64 { // malformed, avoid unbounded buffering
			return Key{Type: KeyEsc}, 1, true
		}
		return Key{}, 0, false
	}
	final := b[end]
	paramStr := string(b[2:end])
	params := parseParams(paramStr)
	mod := modBits(extractMod(params, final))
	consumed := end + 1

	switch final {
	case 'A':
		return Key{Type: KeyUp, Mod: mod}, consumed, true
	case 'B':
		return Key{Type: KeyDown, Mod: mod}, consumed, true
	case 'C':
		return Key{Type: KeyRight, Mod: mod}, consumed, true
	case 'D':
		return Key{Type: KeyLeft, Mod: mod}, consumed, true
	case 'H':
		return Key{Type: KeyHome, Mod: mod}, consumed, true
	case 'F':
		return Key{Type: KeyEnd, Mod: mod}, consumed, true
	case 'Z':
		return Key{Type: KeyTab, Mod: mod | ModShift}, consumed, true
	case '~':
		code := 0
		if len(params) > 0 {
			code = params[0]
		}
		switch code {
		case 1, 7:
			return Key{Type: KeyHome, Mod: mod}, consumed, true
		case 2:
			return Key{Type: KeyInsert, Mod: mod}, consumed, true
		case 3:
			return Key{Type: KeyDelete, Mod: mod}, consumed, true
		case 4, 8:
			return Key{Type: KeyEnd, Mod: mod}, consumed, true
		case 5:
			return Key{Type: KeyPgUp, Mod: mod}, consumed, true
		case 6:
			return Key{Type: KeyPgDn, Mod: mod}, consumed, true
		case 11, 12, 13, 14, 15, 17, 18, 19, 20, 21, 23, 24:
			fKey := map[int]KeyType{
				11: KeyF1, 12: KeyF2, 13: KeyF3, 14: KeyF4, 15: KeyF5,
				17: KeyF6, 18: KeyF7, 19: KeyF8, 20: KeyF9, 21: KeyF10,
				23: KeyF11, 24: KeyF12,
			}[code]
			return Key{Type: fKey, Mod: mod}, consumed, true
		}
	}
	// Unknown sequence: drop only the ESC so remaining text isn't lost.
	return Key{Type: KeyEsc}, 1, true
}

func ss3Key(c byte) (Key, bool) {
	switch c {
	case 'A':
		return Key{Type: KeyUp}, true
	case 'B':
		return Key{Type: KeyDown}, true
	case 'C':
		return Key{Type: KeyRight}, true
	case 'D':
		return Key{Type: KeyLeft}, true
	case 'H':
		return Key{Type: KeyHome}, true
	case 'F':
		return Key{Type: KeyEnd}, true
	case 'P':
		return Key{Type: KeyF1}, true
	case 'Q':
		return Key{Type: KeyF2}, true
	case 'R':
		return Key{Type: KeyF3}, true
	case 'S':
		return Key{Type: KeyF4}, true
	}
	return Key{}, false
}

func parseParams(s string) []int {
	if s == "" {
		return nil
	}
	// Strip CSI private markers ('<', '=', '>', '?') and subparam colons.
	s = strings.TrimLeft(s, "<=>?")
	parts := strings.Split(s, ";")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if i := strings.IndexByte(p, ':'); i >= 0 {
			p = p[:i]
		}
		if p == "" {
			out = append(out, 0)
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 {
			out = append(out, 0)
			continue
		}
		out = append(out, n)
	}
	return out
}

func extractMod(params []int, final byte) int {
	if final == '~' {
		if len(params) > 1 {
			return params[1]
		}
		return 0
	}
	if len(params) == 1 && params[0] >= 2 && params[0] <= 8 {
		// Some terminals send CSI 5A instead of CSI 1;5A.
		return params[0]
	}
	if len(params) > 1 {
		return params[len(params)-1]
	}
	return 0
}

func modBits(code int) Mod {
	if code <= 1 {
		return ModNone
	}
	m := code - 1
	var out Mod
	if m&1 != 0 {
		out |= ModShift
	}
	if m&2 != 0 {
		out |= ModAlt
	}
	if m&4 != 0 {
		out |= ModCtrl
	}
	return out
}
