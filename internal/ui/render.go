// Package ui renders the editor state to an ANSI terminal using only stdlib.
package ui

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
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

// Range is a selection (or collapsed cursor) expressed in buffer byte offsets.
type Range struct {
	Start int
	End   int
	Head  int // byte offset of the cursor (anchor->head direction), 0 when unset
	Main  bool
}

// CursorStyle controls how the cursor cell is drawn. The editor picks one per
// mode: a reverse-video block in normal/command modes, a bar in insert mode,
// and a bar over the selection in visual (select) mode. The bar styles use the
// terminal's real caret, so no character glyph is ever covered by the cursor.
type CursorStyle uint8

const (
	CursorBlock CursorStyle = iota
	CursorBar
	CursorSelect
)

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
	Cursor         CursorStyle // cursor shape for the active window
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
	NoHighlight    bool       // true: disable syntax highlighting entirely (plain text)
	RelativeLines  bool       // true: gutter shows distance from the cursor line
	SyntaxLines    []string   // complete buffer lines, needed for correct tokenizer state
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
	Cursor      CursorStyle
	Active      bool
	SyntaxLines []string // complete buffer lines for this pane
	Frame       bool     // draw a window frame around this pane's rect
	Title       string   // optional label drawn on the pane's top frame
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
	out       io.Writer
	prev      [][]Cell
	w, h      int
	hl        *Highlighter
	cursorSeq string // last real-caret sequence emitted (empty when hidden)
}

func NewRenderer(out io.Writer) *Renderer {
	return &Renderer{out: out, hl: newHighlighter()}
}

// Close releases the grammar registry. Call it when the renderer is done.
func (r *Renderer) Close() {
	if r.hl != nil {
		r.hl.close()
		r.hl = nil
	}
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
		r.cursorSeq = "" // clear screen homes the caret; re-place it below
		r.w, r.h = w, h
	}
	var lineSpans [][]Span
	if !v.NoHighlight {
		lineSpans = r.hl.spans(v.Path, v.SyntaxLines, v.TopLine, len(v.Lines))
	}

	// The bar/select cursors are drawn by the terminal's own caret so they sit
	// in the gap between two characters without covering either one. Locate the
	// main selection while laying out the cells below; the caret is positioned
	// at that cell after all rows have been emitted.
	mainPos, mainCursor := mainCursorInfo(v)
	cp := cursorPos{}

	// Initialise every cell to a real space: writeRow skips zero-width cells,
	// so leaving blanks as Cell{} would collapse the gap between a pane's text
	// and its right-hand frame, pulling the next pane's gutter all the way left.
	rows := make([][]Cell, h)
	for y := range rows {
		rows[y] = make([]Cell, w)
		for x := range rows[y] {
			rows[y][x] = Cell{Rune: ' ', Width: 1}
		}
	}
	contentH := h - 2
	gw := gutterWidth(v.TotalLines)

	// Content rows (single window, or per-pane in a split layout).
	if len(v.Panes) > 0 {
		drawPanes(rows, v.Panes, w, contentH, v.Whitespace, r.hl, v.NoHighlight, v.RelativeLines, mainPos, &cp)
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
			num := "~"
			if absLine < v.TotalLines {
				num = gutterNumber(absLine, v.CurrentLine, v.RelativeLines)
			}
			// Right-align within gw-2 so even three-digit line numbers fit
			// before the separator; the trailing cell is replaced by the bar.
			putString(row, 0, alignRight(num, gw-2)+" ", gutterStyle, w)
			if absLine < v.TotalLines {
				putString(row, gw-2, "│", StyleGutter, w)
			}

			var spans []Span
			if y < len(lineSpans) {
				spans = lineSpans[y]
			}
			col := gw
			bytePos := 0
			for _, ch := range line {
				if col >= w {
					break
				}
				if base+bytePos == mainPos {
					cp.set(y, col)
				}
				baseStyle := styleAt(spans, bytePos)
				st := selectionStyle(v.Selections, base+bytePos, baseStyle, v.Cursor)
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
				col = putCursorCell(row, col, ch, rw, st, w)
				bytePos += utf8.RuneLen(ch)
			}
			// A collapsed caret at the end of a line has no glyph of its own;
			// the real caret goes in the free cell right after the last one.
			if col < w && base+len(line) == mainPos {
				cp.set(y, col)
			}
			// Draw an end-of-line marker only where a newline actually exists.
			if v.Whitespace.EOL != "" && absLine+1 < v.TotalLines && col < w {
				col = putGlyph(row, col, v.Whitespace.EOL, StyleWhitespace, w)
			}
			// Mark selections spanning the newline at the end of this line, and
			// show the block cursor when it sits at EOL. Lines past EOF ("~")
			// have no buffer content, so never decorate them. The EOL marker
			// uses a reverse band instead of an underline so blank lines stay
			// free of underlines.
			if absLine < v.TotalLines {
				nlStyle := eolMarkerStyle(selectionStyle(v.Selections, base+len(line), StyleNormal, v.Cursor))
				if nlStyle != StyleNormal && col < w {
					row[col] = Cell{Rune: ' ', Width: 1, Style: nlStyle}
				}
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

	// Split window frames overlay the cells reserved around each pane.
	drawPaneFrames(rows, v.Panes, w, contentH)

	// Status line.
	status := make([]Cell, w)
	badge := modeBadge(v.Mode)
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
	putString(status, len(badge), pos, StyleStatusInfo, w)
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

	// Position the terminal's caret for bar/select cursors. A steady thin bar
	// sits in the gap on the left edge of the cell, so the glyph in that cell
	// (and every other glyph) stays visible. Hide it in the other modes and
	// only emit changes, keeping identical frames byte-for-byte silent.
	nextSeq := ""
	if (mainCursor == CursorBar || mainCursor == CursorSelect) && cp.found {
		nextSeq = fmt.Sprintf("\x1b[%d;%dH\x1b[6 q\x1b[?25h", cp.line+1, cp.col+1)
	}
	if nextSeq != r.cursorSeq {
		if nextSeq == "" {
			buf.WriteString("\x1b[?25l")
		} else {
			buf.WriteString(nextSeq)
		}
		r.cursorSeq = nextSeq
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

// cursorPos is the screen cell (0-based row/column) of the main caret.
type cursorPos struct {
	line, col int
	found     bool
}

func (c *cursorPos) set(line, col int) {
	if c.found {
		return
	}
	c.line, c.col, c.found = line, col, true
}

// rangeHead is the caret position of a range: Head when set, otherwise Start.
func rangeHead(sel Range) int {
	if sel.Head != 0 {
		return sel.Head
	}
	return sel.Start
}

// mainCursorInfo finds the main selection and its cursor shape. In a split
// layout only the active pane's caret is real; other panes keep drawn styles.
func mainCursorInfo(v View) (pos int, style CursorStyle) {
	if len(v.Panes) > 0 {
		for _, p := range v.Panes {
			if p.Active {
				style = p.Cursor
				for _, s := range p.Selections {
					if s.Main {
						pos = rangeHead(s)
						return
					}
				}
				return
			}
		}
		return
	}
	style = v.Cursor
	for _, s := range v.Selections {
		if s.Main {
			pos = rangeHead(s)
			return
		}
	}
	return
}

// putCursorCell writes a character cell without covering its glyph. Bar and
// select carets are drawn by the terminal over this cell; only the style (an
// underline/bright attribute) marks it here. Wide runes are padded to keep
// the following columns aligned.
func putCursorCell(row []Cell, col int, ch rune, rw int, st Style, w int) int {
	if rw == 0 {
		return col
	}
	if rw > 2 {
		rw = 1
	}
	row[col] = Cell{Rune: ch, Width: uint8(rw), Style: st}
	for k := 1; k < rw && col+k < w; k++ {
		row[col+k] = Cell{Width: 0, Style: st}
	}
	return col + rw
}

// cursorStyleFor picks the style for a cursor cell in the given shape.
func cursorStyleFor(cursor CursorStyle, main bool) Style {
	switch cursor {
	case CursorBar:
		if main {
			return StyleCursorBarMain
		}
		return StyleCursorBar
	case CursorSelect:
		if main {
			return StyleCursorSelectMain
		}
		return StyleCursorSelect
	default:
		if main {
			return StyleCursorMain
		}
		return StyleCursor
	}
}

func selectionStyle(selections []Range, pos int, base Style, cursor CursorStyle) Style {
	res := base
	for _, sel := range selections {
		if sel.Start == sel.End {
			if pos == sel.Start {
				return cursorStyleFor(cursor, sel.Main)
			}
			continue
		}
		if pos >= sel.Start && pos < sel.End {
			if sel.Main {
				res = StyleSelMain
			} else if res != StyleSelMain {
				res = StyleSel
			}
		}
		// In select mode the head of a live selection keeps its cursor style
		// (the bar itself is drawn by the terminal's caret).
		if cursor == CursorSelect && pos == sel.Head && sel.Head >= sel.Start && sel.Head <= sel.End {
			return cursorStyleFor(cursor, sel.Main)
		}
	}
	return res
}

// eolMarkerStyle maps a selection style on the cell at a line's end to a
// reverse band, so a selection crossing an empty line never underlines it.
func eolMarkerStyle(st Style) Style {
	switch st {
	case StyleSelMain:
		return StyleSelMainEOL
	case StyleSel:
		return StyleSelEOL
	default:
		return st
	}
}

// gutterWidth returns the width of the line-number column, including the
// separator and the gap before the text. It grows with the file so wide line
// numbers never run into the buffer content.
func gutterWidth(totalLines int) int {
	gw := len(strconv.Itoa(totalLines+1)) + 2
	if gw < 4 {
		gw = 4
	}
	return gw
}

// gutterNumber returns the label for an absolute 0-based line. Relative mode
// shows the distance from the main cursor, except on the cursor line itself,
// which keeps its absolute number (the Helix/Kakoune convention).
func gutterNumber(absLine, currentLine int, relative bool) string {
	if relative && absLine != currentLine {
		d := absLine - currentLine
		if d < 0 {
			d = -d
		}
		return strconv.Itoa(d)
	}
	return strconv.Itoa(absLine + 1)
}

// alignRight pads a gutter label on the left so it occupies width columns.
func alignRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return strings.Repeat(" ", width-len(s)) + s
}

func drawPanes(rows [][]Cell, panes []Pane, w, contentH int, whitespace Whitespace, hl *Highlighter, noHighlight, relative bool, mainPos int, cp *cursorPos) {
	for _, p := range panes {
		r := p.Rect
		if r.W < 8 || r.H < 1 {
			continue
		}
		gw := gutterWidth(p.TotalLines)
		if gw > r.W-2 {
			gw = r.W - 2
		}
		right := min(r.X+r.W, w)
		var lineSpans [][]Span
		if !noHighlight {
			lineSpans = hl.spans(p.Path, p.SyntaxLines, p.TopLine, len(p.Lines))
		}
		for y := 0; y < r.H && r.Y+y < contentH; y++ {
			row := rows[r.Y+y]
			abs := p.TopLine + y
			num := "~"
			st := StyleGutter
			if abs < p.TotalLines {
				num = gutterNumber(abs, p.CurrentLine, relative)
			}
			if p.Active && abs == p.CurrentLine {
				st = StyleGutterCurrent
			}
			putString(row, r.X, alignRight(num, gw-2)+" ", st, right)
			if gw >= 3 && abs < p.TotalLines {
				putString(row, r.X+gw-2, "│", StyleGutter, right)
			}
			var line string
			if y < len(p.Lines) {
				line = p.Lines[y]
			}
			base := 0
			if y < len(p.LineOffsets) {
				base = p.LineOffsets[y]
			}
			var spans []Span
			if y < len(lineSpans) {
				spans = lineSpans[y]
			}
			col := r.X + gw
			bytePos := 0
			for _, ch := range line {
				if col >= right {
					break
				}
				if p.Active && base+bytePos == mainPos {
					cp.set(r.Y+y, col)
				}
				baseStyle := styleAt(spans, bytePos)
				style := selectionStyle(p.Selections, base+bytePos, baseStyle, p.Cursor)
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
				col = putCursorCell(row, col, ch, rw, style, right)
				bytePos += utf8.RuneLen(ch)
			}
			if p.Active && col < right && base+len(line) == mainPos {
				cp.set(r.Y+y, col)
			}
			if whitespace.EOL != "" && abs+1 < p.TotalLines && col < right {
				putGlyph(row, col, whitespace.EOL, StyleWhitespace, right)
			}
		}
	}
}

// drawPaneFrames draws one frame around each split pane in the cell ring just
// outside its content rect. Adjacent panes have adjacent frames (rather than a
// single shared separator), so the active window's highlighted frame is
// unambiguous even at a boundary shared by two windows.
func drawPaneFrames(rows [][]Cell, panes []Pane, w, contentH int) {
	// Inactive frames first: if two rects ever overlap, the active frame wins.
	for _, active := range []bool{false, true} {
		for _, p := range panes {
			if !p.Frame || p.Active != active {
				continue
			}
			r := p.Rect
			left, right := r.X-1, r.X+r.W
			top, bottom := r.Y-1, r.Y+r.H
			if left < 0 || right >= w || top < 0 || bottom >= contentH || right-left < 1 || bottom-top < 1 {
				continue
			}
			st := StyleWinFrame
			horiz, vert, tl, tr, bl, br := '─', '│', '┌', '┐', '└', '┘'
			if active {
				st = StyleWinFrameActive
				horiz, vert, tl, tr, bl, br = '═', '║', '╔', '╗', '╚', '╝'
			}
			for x := left + 1; x < right; x++ {
				rows[top][x] = Cell{Rune: horiz, Width: 1, Style: st}
				rows[bottom][x] = Cell{Rune: horiz, Width: 1, Style: st}
			}
			for y := top + 1; y < bottom; y++ {
				rows[y][left] = Cell{Rune: vert, Width: 1, Style: st}
				rows[y][right] = Cell{Rune: vert, Width: 1, Style: st}
			}
			rows[top][left] = Cell{Rune: tl, Width: 1, Style: st}
			rows[top][right] = Cell{Rune: tr, Width: 1, Style: st}
			rows[bottom][left] = Cell{Rune: bl, Width: 1, Style: st}
			rows[bottom][right] = Cell{Rune: br, Width: 1, Style: st}
			if p.Title != "" && right-left >= 4 {
				putString(rows[top], left+1, truncate(" "+p.Title+" ", right-left-2), st, right)
			}
		}
	}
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
	// The band must start at the first content column (gw). Starting it at
	// gw+1 leaves column gw exposed, so the buffer's own glyph there peeks
	// out in front of the band - a wide glyph, a narrow one or nothing at
	// all - making the popup look shifted differently on every row.
	boxX := gw
	boxW := w - gw
	if boxW > 60 {
		boxW = 60
	}
	if boxW < 10 {
		return
	}
	// Build the candidate box first: one rectangular band of fixed width
	// spanning every row. Its edges never depend on the text in a row.
	for i := 0; i < n; i++ {
		st := StylePopup
		if i == sel {
			st = StyleCompletionSel
		}
		row := rows[start+i]
		for x := boxX; x < boxX+boxW && x < w; x++ {
			row[x] = Cell{Rune: ' ', Width: 1, Style: st}
		}
	}
	// Then place the names inside the box at one fixed column. Text uses the
	// same non-bold style as its band, so the selected entry's glyphs take up
	// exactly the same cells as every other entry.
	textCol := boxX + 1
	for i := 0; i < n; i++ {
		st := StylePopup
		if i == sel {
			st = StyleCompletionSel
		}
		// Candidates may carry leading indentation; strip it here so every
		// name starts at the same column. The caller still completes the
		// original string.
		name := strings.TrimLeftFunc(items[i], unicode.IsSpace)
		putString(rows[start+i], textCol, truncate(name, boxW-2), st, w)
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

// modeBadgeWidth is the fixed cell width of the mode badge in the status line.
// NORMAL / INSERT / VISUAL / SEARCH are six letters, so the badge is one pad on
// each side. Keeping the width fixed stops the status info (position, LSP,
// path, ...) from shifting when a longer mode label is shown.
const modeBadgeWidth = 8

// modeBadge renders the mode name in a fixed-width padded box. A label longer
// than six letters (COMMAND) drops the leading pad instead of widening the
// box: its text shifts left one cell so the first status-info cell always
// starts at modeBadgeWidth. Shorter labels (HELP, MATCH) get trailing padding.
func modeBadge(mode string) string {
	name := strings.ToUpper(mode)
	if len(name) >= modeBadgeWidth {
		name = name[:modeBadgeWidth-1] // leave room for the trailing pad
	}
	badge := " " + name + " "
	if len(badge) > modeBadgeWidth {
		badge = name + " "
	}
	for len(badge) < modeBadgeWidth {
		badge += " "
	}
	return badge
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
