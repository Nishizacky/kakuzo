// Package ui renders the editor state to an ANSI terminal. Syntax
// highlighting uses TextMate grammars through textmate-go (a pure-Go port of
// Microsoft's vscode-textmate), so tokenization matches VS Code's engine.
package ui

import (
	"slices"
	"unicode/utf8"

	textmate "github.com/eugenioenko/textmate-go"
	"github.com/eugenioenko/textmate-go/grammars"
)

// Style identifies a semantic color/style for a cell. The syntax styles
// below mirror textmate-go's TokenCategory values; the rest are UI chrome.
type Style uint8

const (
	StyleNormal Style = iota
	StyleKeyword
	StyleString
	StyleNumber
	StyleComment
	StyleType
	StyleRegexp
	StyleOperator
	StyleFunction
	StyleTag
	StyleAttribute
	StyleBuiltin
	StyleVariable
	StyleHeading
	StyleBold
	StyleItalic
	StyleQuote
	StyleInserted
	StyleDeleted
	StylePunctuation
	StyleInvalid
	StyleGutter
	StyleGutterCurrent
	StyleSel
	StyleSelMain
	StyleSelEOL     // selection crossing a newline: reverse marker, no underline
	StyleSelMainEOL // main selection crossing a newline
	StyleCursor     // block cursor (normal mode)
	StyleCursorMain // main block cursor
	StyleCursorBar  // bar cursor (insert mode)
	StyleCursorBarMain
	StyleCursorSelect // reverse + bar cursor (visual/select mode)
	StyleCursorSelectMain
	StyleStatus
	StyleStatusInfo // status text after the mode badge: fixed, unobtrusive colors
	StyleMode
	StyleModeNormal
	StyleModeInsert
	StyleModeSelect
	StyleModeMatch
	StyleModePrompt
	StyleError
	StylePopup
	StylePopupSel
	StyleCompletionSel // selected ':' candidate: reverse band, no bold so glyphs keep their advance
	StyleDiagnostic
	StyleWhitespace
	StyleWinFrame       // inactive split window frame: faint single line
	StyleWinFrameActive // active split window frame: bold double line
	styleLast           // sentinel for iterating all styles in tests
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
	case StyleRegexp:
		return "\x1b[1;32m" // bold green
	case StyleOperator:
		return "\x1b[33m" // yellow
	case StyleFunction:
		return "\x1b[1;33m" // bold yellow
	case StyleTag:
		return "\x1b[1;31m" // bold red
	case StyleAttribute:
		return "\x1b[36m" // cyan
	case StyleBuiltin:
		return "\x1b[1;32m" // bold green
	case StyleVariable:
		return "\x1b[34m" // blue
	case StyleHeading:
		return "\x1b[1;4m" // bold underline
	case StyleBold:
		return "\x1b[1m" // bold
	case StyleItalic:
		return "\x1b[3m" // italic
	case StyleQuote:
		return "\x1b[2;36m" // faint cyan
	case StyleInserted:
		return "\x1b[4;32m" // underlined green
	case StyleDeleted:
		return "\x1b[4;31m" // underlined red
	case StylePunctuation:
		return "\x1b[37m" // theme foreground
	case StyleInvalid:
		return "\x1b[1;4;31m" // bold underlined red
	case StyleGutter:
		return "\x1b[2m" // faint, theme foreground
	case StyleGutterCurrent:
		return "\x1b[1m" // bold, theme foreground
	case StyleSel:
		return "\x1b[4m" // underline
	case StyleSelMain:
		return "\x1b[1;4m" // bold underline
	case StyleSelEOL:
		return "\x1b[7m" // reverse marker: selection crosses a newline
	case StyleSelMainEOL:
		return "\x1b[1;7m" // bold reverse: main selection crosses a newline
	case StyleCursor:
		return "\x1b[7m" // reverse theme colors: block cursor
	case StyleCursorMain:
		return "\x1b[1;7m" // bold reverse: main block cursor
	case StyleCursorBar:
		return "\x1b[37m" // bright foreground: bar cursor in insert mode
	case StyleCursorBarMain:
		return "\x1b[1;37m" // bold bright foreground: main bar cursor
	case StyleCursorSelect:
		return "\x1b[7;37m" // reverse, bright: select cursor
	case StyleCursorSelectMain:
		return "\x1b[1;7;37m" // bold reverse, bright: main select cursor
	case StyleStatus:
		return "\x1b[7m" // reverse theme colors
	case StyleStatusInfo:
		return "\x1b[0;37;40m" // fixed: bright gray on black; never inherits the mode badge color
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
	case StyleCompletionSel:
		return "\x1b[7;36m" // reverse with a distinct band; no bold (bold shifts glyphs by a few pixels)
	case StyleDiagnostic:
		return "\x1b[4;31m" // underlined red
	case StyleWhitespace:
		return "\x1b[2m" // faint, theme foreground
	case StyleWinFrame:
		return "\x1b[2m" // faint single-line frame for inactive windows
	case StyleWinFrameActive:
		return "\x1b[1;36m" // bold cyan double-line frame for the active window
	default:
		return "\x1b[0m"
	}
}

// styleFor maps a coarse TextMate token category to a terminal style.
func styleFor(category textmate.TokenCategory) Style {
	switch category {
	case textmate.TokenCategoryComment:
		return StyleComment
	case textmate.TokenCategoryString:
		return StyleString
	case textmate.TokenCategoryRegexp:
		return StyleRegexp
	case textmate.TokenCategoryNumber:
		return StyleNumber
	case textmate.TokenCategoryKeyword:
		return StyleKeyword
	case textmate.TokenCategoryOperator:
		return StyleOperator
	case textmate.TokenCategoryFunction:
		return StyleFunction
	case textmate.TokenCategoryTag:
		return StyleTag
	case textmate.TokenCategoryAttribute:
		return StyleAttribute
	case textmate.TokenCategoryType:
		return StyleType
	case textmate.TokenCategoryBuiltin:
		return StyleBuiltin
	case textmate.TokenCategoryVariable:
		return StyleVariable
	case textmate.TokenCategoryHeading:
		return StyleHeading
	case textmate.TokenCategoryBold:
		return StyleBold
	case textmate.TokenCategoryItalic:
		return StyleItalic
	case textmate.TokenCategoryQuote:
		return StyleQuote
	case textmate.TokenCategoryInserted:
		return StyleInserted
	case textmate.TokenCategoryDeleted:
		return StyleDeleted
	case textmate.TokenCategoryPunctuation:
		return StylePunctuation
	case textmate.TokenCategoryInvalid:
		return StyleInvalid
	default:
		return StyleNormal
	}
}

// Span assigns Style to a line byte range [Start, start of next span).
type Span struct {
	Start int
	Style Style
}

// syntaxDoc holds the compiled grammar and the incrementally tokenized
// document for one file path.
type syntaxDoc struct {
	grammar *textmate.Grammar
	doc     *textmate.Document
	lines   []string // last lines handed to the document, to skip no-op syncs
}

// Highlighter owns the grammar registry and one document per file path.
// It is created per Renderer and is not safe for concurrent use from several
// renderers, but the editor event loop is single-threaded.
type Highlighter struct {
	registry *textmate.Registry
	docs     map[string]*syntaxDoc
}

func newHighlighter() *Highlighter {
	return &Highlighter{
		registry: textmate.NewRegistry(textmate.RegistryOptions{LoadGrammar: grammars.Load}),
		docs:     make(map[string]*syntaxDoc),
	}
}

func (h *Highlighter) close() {
	if h == nil {
		return
	}
	h.registry.Dispose()
	h.docs = nil
}

func plainSpans() []Span {
	return []Span{{Start: 0, Style: StyleNormal}}
}

// documentFor returns the document for path, or nil when no grammar covers
// the file type. Unsupported paths are cached so they are not retried.
func (h *Highlighter) documentFor(path string) *syntaxDoc {
	if d, ok := h.docs[path]; ok {
		return d
	}
	d := &syntaxDoc{}
	scope := grammars.ScopeForFilename(path)
	if scope != "" {
		if g, err := h.registry.LoadGrammar(scope); err == nil {
			d.grammar = g
			d.doc = textmate.NewDocument(g, textmate.DocumentOptions{})
		}
	}
	h.docs[path] = d
	return d
}

// spans tokenizes the requested slice of lines and returns one span list per
// line. lines is the complete buffer, so block comments and multi-line
// strings keep their state even when only a few lines are on screen.
func (h *Highlighter) spans(path string, lines []string, first, count int) [][]Span {
	out := make([][]Span, count)
	for i := range out {
		out[i] = plainSpans()
	}
	if h == nil || count == 0 {
		return out
	}
	d := h.documentFor(path)
	if d == nil || d.doc == nil {
		return out
	}
	if !slices.Equal(d.lines, lines) {
		d.doc.SetLines(lines)
		d.lines = slices.Clone(lines)
	}
	for i := 0; i < count; i++ {
		abs := first + i
		if abs < 0 || abs >= len(lines) {
			continue
		}
		result, ok := d.doc.Line(abs)
		if !ok {
			continue
		}
		out[i] = spansForLine(lines[abs], result.Tokens)
	}
	return out
}

// spansForLine converts textmate-go's rune offsets to byte offsets, which is
// what the renderer's per-rune loop uses.
func spansForLine(line string, tokens []textmate.Token) []Span {
	if len(tokens) == 0 {
		return plainSpans()
	}
	byteOf := make([]int, utf8.RuneCountInString(line)+1)
	i := 0
	for pos := range line {
		byteOf[i] = pos
		i++
	}
	byteOf[i] = len(line)
	spans := make([]Span, 0, len(tokens))
	for _, tok := range tokens {
		if tok.Start < 0 || tok.End > len(byteOf)-1 || tok.Start >= tok.End {
			continue
		}
		spans = append(spans, Span{Start: byteOf[tok.Start], Style: styleFor(tok.Category())})
	}
	if len(spans) == 0 || spans[0].Start != 0 {
		spans = append([]Span{{Start: 0, Style: StyleNormal}}, spans...)
	}
	return spans
}
