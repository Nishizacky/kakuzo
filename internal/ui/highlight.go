package ui

import (
	"path/filepath"
	"strings"
	"unicode"
)

// Style identifies a semantic color/style for a cell.
type Style uint8

const (
	StyleNormal Style = iota
	StyleKeyword
	StyleString
	StyleNumber
	StyleComment
	StyleType
	StyleGutter
	StyleGutterCurrent
	StyleSel
	StyleSelMain
	StyleCursor
	StyleCursorMain
	StyleStatus
	StyleMode
	StyleModeNormal
	StyleModeInsert
	StyleModeSelect
	StyleModeMatch
	StyleModePrompt
	StyleError
	StylePopup
	StylePopupSel
	StyleDiagnostic
	StyleWhitespace
	styleLast // sentinel for iterating all styles in tests
)

// sgr maps a semantic style to standard ANSI SGR attributes and the eight
// base terminal colors (30-37 / 40-47). No 256-color or truecolor sequences are
// used, so every color comes from the user's terminal emulator/theme.
func sgr(s Style) string {
	switch s {
	case StyleKeyword:
		return "\x1b[1;34m" // bold blue
	case StyleString:
		return "\x1b[32m" // green
	case StyleNumber:
		return "\x1b[35m" // magenta
	case StyleComment:
		return "\x1b[2m" // faint, theme foreground
	case StyleType:
		return "\x1b[1;36m" // bold cyan
	case StyleGutter:
		return "\x1b[2m" // faint, theme foreground
	case StyleGutterCurrent:
		return "\x1b[1m" // bold, theme foreground
	case StyleSel:
		return "\x1b[4m" // underline
	case StyleSelMain:
		return "\x1b[1;4m" // bold underline
	case StyleCursor:
		return "\x1b[7m" // reverse theme colors
	case StyleCursorMain:
		return "\x1b[1;7m" // bold reverse
	case StyleStatus:
		return "\x1b[7m" // reverse theme colors
	case StyleMode:
		return "\x1b[1;7m" // bold reverse (fallback)
	case StyleModeNormal:
		return "\x1b[7;34m" // blue badge
	case StyleModeInsert:
		return "\x1b[7;32m" // green badge
	case StyleModeSelect:
		return "\x1b[7;35m" // magenta badge
	case StyleModeMatch:
		return "\x1b[7;36m" // cyan badge
	case StyleModePrompt:
		return "\x1b[7;33m" // yellow badge
	case StyleError:
		return "\x1b[1;31m" // bold red
	case StylePopup:
		return "\x1b[7m" // reverse theme colors
	case StylePopupSel:
		return "\x1b[1;7m" // bold reverse
	case StyleDiagnostic:
		return "\x1b[4;31m" // underlined red
	case StyleWhitespace:
		return "\x1b[2m" // faint, theme foreground
	default:
		return "\x1b[0m"
	}
}

// Span assigns Style to line byte range [Start, end of next span).
type Span struct {
	Start int
	Style Style
}

var keywords = map[string]bool{
	"func": true, "function": true, "def": true, "fn": true, "let": true,
	"var": true, "const": true, "if": true, "else": true, "for": true,
	"while": true, "return": true, "import": true, "package": true,
	"type": true, "struct": true, "enum": true, "match": true, "switch": true,
	"case": true, "default": true, "break": true, "continue": true,
	"in": true, "of": true, "class": true, "interface": true, "impl": true,
	"trait": true, "pub": true, "static": true, "async": true, "await": true,
	"try": true, "catch": true, "except": true, "throw": true, "raise": true,
	"true": true, "false": true, "nil": true, "null": true, "None": true,
	"self": true, "this": true, "new": true, "delete": true, "defer": true,
	"go": true, "select": true, "range": true, "map": true, "chan": true,
	"export": true, "from": true, "as": true, "with": true, "yield": true,
	"pass": true, "and": true, "or": true, "not": true, "void": true,
	"int": true, "float": true, "double": true, "bool": true, "str": true,
	"char": true, "string": true, "echo": true, "fi": true, "then": true,
}

var builtinTypes = map[string]bool{
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
	"float32": true, "float64": true, "byte": true, "rune": true, "error": true,
	"string": true, "bool": true, "any": true, "u8": true, "u16": true,
	"u32": true, "u64": true, "usize": true, "i8": true, "i16": true,
	"i32": true, "i64": true, "f32": true, "f64": true, "str": true,
}

// Highlighter tokenizes lines with simple per-language rules and block state.
type Highlighter struct {
	ext         string
	inBlock     bool
	hashComment bool
}

func NewHighlighter(path string) *Highlighter {
	ext := strings.ToLower(filepath.Ext(path))
	return &Highlighter{
		ext:         ext,
		hashComment: ext == ".py" || ext == ".sh" || ext == ".rb" || ext == ".toml" || ext == ".yaml" || ext == ".yml",
	}
}

func (h *Highlighter) Tokenize(line string) []Span {
	spans := []Span{{Start: 0, Style: StyleNormal}}
	set := func(pos int, s Style) {
		if len(spans) > 0 && spans[len(spans)-1].Start == pos {
			spans[len(spans)-1].Style = s
		} else {
			spans = append(spans, Span{Start: pos, Style: s})
		}
	}

	i := 0
	n := len(line)
	for i < n {
		if h.inBlock {
			end := strings.Index(line[i:], "*/")
			if end < 0 {
				set(i, StyleComment)
				return spans
			}
			set(i, StyleComment)
			i += end + 2
			h.inBlock = false
			set(i, StyleNormal)
			continue
		}
		c := line[i]
		if unicode.IsSpace(rune(c)) {
			i++
			continue
		}
		if strings.HasPrefix(line[i:], "//") || (h.hashComment && c == '#') {
			set(i, StyleComment)
			return spans
		}
		if strings.HasPrefix(line[i:], "/*") {
			h.inBlock = true
			set(i, StyleComment)
			i += 2
			continue
		}
		if c == '"' || c == '\'' || c == '`' {
			quote := c
			start := i
			i++
			for i < n {
				if line[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if line[i] == quote {
					i++
					break
				}
				i++
			}
			set(start, StyleString)
			set(i, StyleNormal)
			continue
		}
		if c >= '0' && c <= '9' {
			start := i
			for i < n && (isIdentByte(line[i]) || line[i] == '.') {
				i++
			}
			set(start, StyleNumber)
			set(i, StyleNormal)
			continue
		}
		if isIdentStart(c) {
			start := i
			for i < n && isIdentByte(line[i]) {
				i++
			}
			word := line[start:i]
			switch {
			case keywords[word]:
				set(start, StyleKeyword)
			case builtinTypes[word]:
				set(start, StyleType)
			default:
				set(start, StyleNormal)
			}
			set(i, StyleNormal)
			continue
		}
		i++
	}
	return spans
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

func isIdentByte(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}
