// Package ui renders the editor state to an ANSI terminal using only stdlib.
package ui

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Whitespace controls how whitespace characters are drawn. The zero value
// leaves rendering untouched: tabs expand to spaces, spaces stay blank and no
// end-of-line marker is shown.
type Whitespace struct {
	Tab      string // glyph for a tab, e.g. "→"
	Space    string // glyph for a space, e.g. "·"
	EOL      string // glyph for a line break, e.g. "↵"
	Trailing bool   // only mark trailing spaces when true
}

func (w Whitespace) active() bool {
	return w.Tab != "" || w.Space != "" || w.EOL != ""
}

// Range is a selection (or collapsed cursor) expressed in buffer byte offsets.
type Range struct {
	Start int
	End   int
	Main  bool
}

// View is a snapshot of everything the renderer needs.
type View struct {
	Lines          []string
	LineOffsets    []int // byte offset in buffer for each entry in Lines
	TopLine        int
	TotalLines     int
	Width          int
	Height         int
	Selections     []Range
	Path           string
	Modified       bool
	Mode           string
	Message        string
	MsgError       bool
	Prompt         string
	Completion     []string
	CompletionSel  int
	Diagnostics    map[int]string // absolute 0-based line -> severity label
	CurrentLine    int            // absolute 0-based line of main cursor
	CurrentCol     int            // 0-based rune column of main cursor
	SelectionCount int
	MainIndex      int // 0-based index of the main selection
	Labels         []Label
	Panes          []Pane // non-empty for split windows
	PopupTitle     string
	PopupLines     []string
	Recording      string // e.g. "RECORDING @"
	LSPStatus      string
	Whitespace     Whitespace // optional whitespace glyphs; zero value = no change
}

// Rect is a pane's position and size in terminal cells.
type Rect struct {
	X, Y, W, H int
}

// Pane is one window's rendering state inside a split layout.
type Pane struct {
	Rect        Rect
	Lines       []string
	LineOffsets []int
	TopLine     int
	TotalLines  int
	Selections  []Range
	Path        string
	CurrentLine int
	CurrentCol  int
	Active      bool
}

// Label is a two-character jump tag drawn over a word (Helix `gw`).
type Label struct {
	Text string
	Line int // absolute 0-based buffer line
	Col  int // 0-based rune column of the word start
	Pos  int // byte offset of the word start
}

// Cell is one terminal grid cell. Width==0 marks a continuation of a wide rune.
type Cell struct {
	Rune  rune
	Width uint8
	Style Style
}

// Renderer diffs consecutive frames and only emits changed rows.
type Renderer struct {
	out      io.Writer
	prev     [][]Cell
	w, h     int
	hl       *Highlighter
	lastPath string
}

func NewRenderer(out io.Writer) *Renderer {
	return &Renderer{out: out}
}

func (r *Renderer) Draw(v View) error {
	w, h := v.Width, v.Height
	if w < 10 {
		w = 10
	}
	if h < 4 {
		h = 4
	}
	var buf strings.Builder
	if w != r.w || h != r.h {
		buf.WriteString("\x1b[2J\x1b[H")
		r.prev = nil
		r.w, r.h = w, h
	}
	if v.Path != r.lastPath {
		r.hl = NewHighlighter(v.Path)
		r.lastPath = v.Path
	}

	rows := make([][]Cell, h)
	for y := range rows {
		rows[y] = make([]Cell, w)
	}
	contentH := h - 2
	gw := len(strconv.Itoa(v.TotalLines+1)) + 2
	if gw < 4 {
		gw = 4
	}

	// Content rows (single window, or per-pane in a split layout).
	if len(v.Panes) > 0 {
		drawPanes(rows, v.Panes, w, contentH, v.Whitespace)
	} else {
		for y := 0; y < contentH; y++ {
			absLine := v.TopLine + y
			var line string
			if y < len(v.Lines) {
				line = v.Lines[y]
			}
			base := 0
			if y < len(v.LineOffsets) {
				base = v.LineOffsets[y]
			}
			row := rows[y]
			gutterStyle := StyleGutter
			if absLine == v.CurrentLine {
				gutterStyle = StyleGutterCurrent
			}
			num := ""
			if absLine < v.TotalLines {
				num = strconv.Itoa(absLine + 1)
			} else {
				num = "~"
			}
			putString(row, 0, strings.Repeat(" ", gw-2)+num+" ", gutterStyle, w)
			if absLine < v.TotalLines {
				putString(row, gw-2, "│", StyleGutter, w)
			}

			var spans []Span
			if r.hl != nil && absLine < v.TotalLines {
				spans = r.hl.Tokenize(line)
			}
			col := gw
			bytePos := 0
			for _, ch := range line {
				if col >= w {
					break
				}
				st := styleAt(spans, bytePos)
				st = selectionStyle(v.Selections, base+bytePos, base+len(line), absLine, v.TotalLines, st)
				if ch == '\t' {
					stop := col + (8 - col%8)
					if v.Whitespace.Tab != "" {
						col = putGlyph(row, col, v.Whitespace.Tab, StyleWhitespace, w)
						for ; col < stop && col < w; col++ {
							row[col] = Cell{Rune: ' ', Width: 1, Style: st}
						}
						bytePos += utf8.RuneLen(ch)
						continue
					}
					space := stop - col
					if col+space > w {
						space = w - col
					}
					for k := 0; k < space; k++ {
						row[col+k] = Cell{Rune: ' ', Width: 1, Style: st}
					}
					col += space
					bytePos += utf8.RuneLen(ch)
					continue
				}
				if ch == ' ' && v.Whitespace.Space != "" &&
					(!v.Whitespace.Trailing || trailingSpaces(line, bytePos+1)) {
					col = putGlyph(row, col, v.Whitespace.Space, StyleWhitespace, w)
					bytePos++
					continue
				}
				rw := RuneWidth(ch)
				if rw == 0 {
					bytePos += utf8.RuneLen(ch)
					continue
				}
				if rw > 2 {
					rw = 1
				}
				row[col] = Cell{Rune: ch, Width: uint8(rw), Style: st}
				for k := 1; k < rw && col+k < w; k++ {
					row[col+k] = Cell{Width: 0, Style: st}
				}
				col += rw
				bytePos += utf8.RuneLen(ch)
			}
			// Draw an end-of-line marker only where a newline actually exists.
			if v.Whitespace.EOL != "" && absLine+1 < v.TotalLines && col < w {
				col = putGlyph(row, col, v.Whitespace.EOL, StyleWhitespace, w)
			}
			// Mark selections spanning the newline at the end of this line.
			nlStyle := selectionStyle(v.Selections, base+len(line), base+len(line), absLine, v.TotalLines, StyleNormal)
			if nlStyle != StyleNormal && col < w {
				row[col] = Cell{Rune: ' ', Width: 1, Style: nlStyle}
			}
		}
	}

	// Jump labels overlay word starts.
	for _, label := range v.Labels {
		y := label.Line - v.TopLine
		if y < 0 || y >= contentH {
			continue
		}
		putString(rows[y], gw+label.Col, label.Text, StylePopupSel, w)
	}

	// Status line.
	status := make([]Cell, w)
	badge := " " + strings.ToUpper(v.Mode) + " "
	putString(status, 0, badge, modeStyle(v.Mode), w)
	pos := fmt.Sprintf("  %d:%d", v.CurrentLine+1, v.CurrentCol+1)
	if v.SelectionCount > 1 {
		pos += fmt.Sprintf("  (%d/%d sel)", v.MainIndex+1, v.SelectionCount)
	}
	if v.Diagnostics != nil {
		errs := 0
		for _, label := range v.Diagnostics {
			if label == "error" {
				errs++
			}
		}
		if errs > 0 {
			pos += fmt.Sprintf("  ✗%d", errs)
		}
	}
	if v.LSPStatus != "" {
		pos += "  " + v.LSPStatus
	}
	pos += "  " + v.Path
	if v.Modified {
		pos += " [+]"
	}
	if v.Recording != "" {
		pos += "  " + v.Recording
	}
	putString(status, len(badge), pos, StyleStatus, w)
	rows[contentH] = status

	// Prompt / message line.
	prompt := make([]Cell, w)
	msg := v.Prompt
	msgStyle := StyleStatus
	if msg == "" && v.Message != "" {
		msg = " " + v.Message
		if v.MsgError {
			msgStyle = StyleError
		}
	}
	if msg == "" {
		msg = "  F1 help   : command   / ? search   ^q quit"
		msgStyle = StyleGutter
	}
	putString(prompt, 0, msg, msgStyle, w)
	if v.Prompt != "" {
		pos := StringWidth(v.Prompt)
		if pos < w {
			prompt[pos] = Cell{Rune: ' ', Width: 1, Style: StyleCursorMain}
		}
	}
	rows[contentH+1] = prompt

	// Completion popup above the status line.
	if len(v.Completion) > 0 {
		drawCompletion(rows, contentH, gw, w, v.Completion, v.CompletionSel)
	}
	if len(v.PopupLines) > 0 {
		drawPopup(rows, contentH, gw, w, v.PopupTitle, v.PopupLines)
	}

	// Diff and emit rows.
	for y, row := range rows {
		if sameCells(row, r.prevRow(y)) {
			continue
		}
		fmt.Fprintf(&buf, "\x1b[%d;1H", y+1)
		writeRow(&buf, row, w)
	}
	if _, err := io.WriteString(r.out, buf.String()); err != nil {
		return err
	}
	r.prev = rows
	return nil
}

func (r *Renderer) prevRow(y int) []Cell {
	if r.prev == nil || y >= len(r.prev) {
		return nil
	}
	return r.prev[y]
}

func sameCells(a, b []Cell) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func writeRow(buf *strings.Builder, row []Cell, w int) {
	cur := StyleNormal
	buf.WriteString("\x1b[0m")
	any := false
	for _, c := range row {
		if c.Width == 0 {
			continue
		}
		if c.Style != cur {
			buf.WriteString(sgr(c.Style))
			cur = c.Style
		}
		buf.WriteRune(c.Rune)
		any = true
	}
	if !any {
		buf.WriteString(sgr(StyleNormal))
	}
	buf.WriteString("\x1b[K")
}

func putString(row []Cell, col int, s string, st Style, w int) {
	for _, ch := range s {
		if col >= w {
			break
		}
		rw := RuneWidth(ch)
		if rw == 0 {
			continue
		}
		if rw > 2 {
			rw = 1
		}
		row[col] = Cell{Rune: ch, Width: uint8(rw), Style: st}
		for k := 1; k < rw && col+k < w; k++ {
			row[col+k] = Cell{Width: 0, Style: st}
		}
		col += rw
	}
}

// putGlyph writes a (possibly multi-rune) whitespace marker and returns the
// next free column.
func putGlyph(row []Cell, col int, glyph string, st Style, limit int) int {
	for _, r := range glyph {
		if col >= limit {
			break
		}
		rw := RuneWidth(r)
		if rw == 0 {
			continue
		}
		if rw > 2 {
			rw = 1
		}
		row[col] = Cell{Rune: r, Width: uint8(rw), Style: st}
		for k := 1; k < rw && col+k < limit; k++ {
			row[col+k] = Cell{Width: 0, Style: st}
		}
		col += rw
	}
	return col
}

// trailingSpaces reports whether the rest of the line from bytePos onward is
// only spaces, so a space at bytePos is trailing whitespace.
func trailingSpaces(line string, bytePos int) bool {
	if bytePos > len(line) {
		return false
	}
	for i := bytePos; i < len(line); i++ {
		if line[i] != ' ' {
			return false
		}
	}
	return true
}

func styleAt(spans []Span, pos int) Style {
	st := StyleNormal
	for _, sp := range spans {
		if sp.Start > pos {
			break
		}
		st = sp.Style
	}
	return st
}

func selectionStyle(selections []Range, pos, lineEnd, absLine, totalLines int, base Style) Style {
	res := base
	for _, sel := range selections {
		if sel.Start == sel.End {
			if pos == sel.Start {
				if sel.Main {
					return StyleCursorMain
				}
				return StyleCursor
			}
			continue
		}
		if pos >= sel.Start && pos < sel.End {
			if sel.Main {
				res = StyleSelMain
			} else if res != StyleSelMain {
				res = StyleSel
			}
		} else if pos == lineEnd && sel.End > lineEnd && absLine+1 < totalLines {
			// Selection crosses the newline: show a marker at line end.
			if sel.Main {
				res = StyleSelMain
			} else if res != StyleSelMain {
				res = StyleSel
			}
		}
	}
	return res
}

func drawPanes(rows [][]Cell, panes []Pane, w, contentH int, whitespace Whitespace) {
	for _, p := range panes {
		r := p.Rect
		if r.W < 8 || r.H < 1 {
			continue
		}
		gw := len(strconv.Itoa(p.TotalLines+1)) + 2
		if gw < 4 {
			gw = 4
		}
		if gw > r.W-2 {
			gw = r.W - 2
		}
		right := minInt(r.X+r.W, w)
		for y := 0; y < r.H && r.Y+y < contentH; y++ {
			row := rows[r.Y+y]
			abs := p.TopLine + y
			num := "~"
			st := StyleGutter
			if abs < p.TotalLines {
				num = strconv.Itoa(abs + 1)
			}
			if p.Active && abs == p.CurrentLine {
				st = StyleGutterCurrent
			}
			putString(row, r.X, strings.Repeat(" ", gw-2)+num+" ", st, right)
			var line string
			if y < len(p.Lines) {
				line = p.Lines[y]
			}
			base := 0
			if y < len(p.LineOffsets) {
				base = p.LineOffsets[y]
			}
			col := r.X + gw
			bytePos := 0
			for _, ch := range line {
				if col >= right {
					break
				}
				style := selectionStyle(p.Selections, base+bytePos, base+len(line), abs, p.TotalLines, StyleNormal)
				if ch == '\t' {
					stop := col + (8 - (col-r.X)%8)
					if whitespace.Tab != "" {
						col = putGlyph(row, col, whitespace.Tab, StyleWhitespace, right)
						for ; col < stop && col < right; col++ {
							row[col] = Cell{Rune: ' ', Width: 1, Style: style}
						}
						bytePos += utf8.RuneLen(ch)
						continue
					}
					space := stop - col
					if col+space > right {
						space = right - col
					}
					for k := 0; k < space; k++ {
						row[col+k] = Cell{Rune: ' ', Width: 1, Style: style}
					}
					col += space
					bytePos += utf8.RuneLen(ch)
					continue
				}
				if ch == ' ' && whitespace.Space != "" &&
					(!whitespace.Trailing || trailingSpaces(line, bytePos+1)) {
					col = putGlyph(row, col, whitespace.Space, StyleWhitespace, right)
					bytePos++
					continue
				}
				rw := RuneWidth(ch)
				if rw == 0 {
					bytePos += utf8.RuneLen(ch)
					continue
				}
				if rw > 2 {
					rw = 1
				}
				row[col] = Cell{Rune: ch, Width: uint8(rw), Style: style}
				for k := 1; k < rw && col+k < right; k++ {
					row[col+k] = Cell{Width: 0, Style: style}
				}
				col += rw
				bytePos += utf8.RuneLen(ch)
			}
			if whitespace.EOL != "" && abs+1 < p.TotalLines && col < right {
				putGlyph(row, col, whitespace.EOL, StyleWhitespace, right)
			}
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func drawCompletion(rows [][]Cell, contentH, gw, w int, items []string, sel int) {
	maxRows := 8
	if contentH < maxRows {
		maxRows = contentH
	}
	if maxRows <= 0 {
		return
	}
	n := len(items)
	if n > maxRows {
		n = maxRows
	}
	// Anchor the list to the bottom: the last candidate sits directly above
	// the status line, regardless of how many entries there are.
	start := contentH - n
	boxW := w - gw - 2
	if boxW > 60 {
		boxW = 60
	}
	if boxW < 10 {
		return
	}
	col := gw + 1
	for i := 0; i < n; i++ {
		st := StylePopup
		if i == sel {
			st = StylePopupSel
		}
		row := rows[start+i]
		putString(row, col, " "+truncate(items[i], boxW-2), st, w)
	}
}

func drawPopup(rows [][]Cell, contentH, gw, w int, title string, lines []string) {
	maxRows := contentH - 1
	if maxRows > 12 {
		maxRows = 12
	}
	if maxRows <= 0 {
		return
	}
	start := contentH - maxRows
	col := gw + 1
	if title != "" {
		putString(rows[start], col, " "+title, StylePopupSel, w)
		start++
		maxRows--
	}
	for i := 0; i < maxRows && i < len(lines); i++ {
		putString(rows[start+i], col, " "+truncate(lines[i], w-col-2), StylePopup, w)
	}
}

// modeStyle gives each editor mode a distinct badge color from the terminal's
// base palette.
func modeStyle(mode string) Style {
	switch strings.ToUpper(mode) {
	case "NORMAL":
		return StyleModeNormal
	case "INSERT":
		return StyleModeInsert
	case "VISUAL", "SELECT":
		return StyleModeSelect
	case "MATCH":
		return StyleModeMatch
	case "COMMAND", "SEARCH":
		return StyleModePrompt
	default:
		return StyleMode
	}
}

func truncate(s string, maxW int) string {
	if StringWidth(s) <= maxW {
		return s
	}
	var out strings.Builder
	cols := 0
	for _, r := range s {
		rw := RuneWidth(r)
		if cols+rw > maxW-1 {
			break
		}
		out.WriteRune(r)
		cols += rw
	}
	return out.String() + "…"
}
