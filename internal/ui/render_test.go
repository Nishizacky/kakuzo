package ui

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

func TestRuneWidth(t *testing.T) {
	cases := []struct {
		r    rune
		want int
	}{
		{'a', 1}, {'中', 2}, {'😀', 2}, {'\u0301', 0}, {'\t', 0}, {'\u200d', 0},
	}
	for _, tc := range cases {
		if got := RuneWidth(tc.r); got != tc.want {
			t.Errorf("RuneWidth(%q) = %d, want %d", tc.r, got, tc.want)
		}
	}
	if got := StringWidth("a中b"); got != 4 {
		t.Fatalf("StringWidth = %d", got)
	}
}

func TestModeBadgeColorsRendered(t *testing.T) {
	for _, tc := range []struct {
		mode string
		code string
	}{
		{"NORMAL", "\x1b[7;34m"},
		{"INSERT", "\x1b[7;32m"},
		{"VISUAL", "\x1b[7;35m"},
	} {
		var buf strings.Builder
		r := NewRenderer(&buf)
		if err := r.Draw(View{
			Lines: []string{"x"}, LineOffsets: []int{0}, TopLine: 0,
			TotalLines: 1, Width: 40, Height: 6, Path: "test.txt", Mode: tc.mode,
			CurrentLine: 0, CurrentCol: 0, SelectionCount: 1,
		}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), tc.code) {
			t.Errorf("mode %s: missing badge color %q in %q", tc.mode, tc.code, buf.String())
		}
	}
}

func TestModeBadgeHasFixedWidth(t *testing.T) {
	// COMMAND is one letter longer than the other modes; its badge must stay
	// the same width so the info after it never shifts a column.
	for _, mode := range []string{"NORMAL", "INSERT", "VISUAL", "COMMAND"} {
		var buf strings.Builder
		r := NewRenderer(&buf)
		if err := r.Draw(View{
			Lines: []string{"x"}, LineOffsets: []int{0}, TopLine: 0,
			TotalLines: 1, Width: 40, Height: 6, Path: "test.txt", Mode: mode,
			CurrentLine: 0, CurrentCol: 0, SelectionCount: 1,
		}); err != nil {
			t.Fatal(err)
		}
		badge := modeBadge(mode)
		if len(badge) != modeBadgeWidth {
			t.Errorf("mode %s: badge %q width = %d, want %d", mode, badge, len(badge), modeBadgeWidth)
		}
		status := r.prev[6-2]
		for i, ch := range badge {
			if status[i].Rune != ch {
				t.Errorf("mode %s: badge cell %d = %q, want %q", mode, i, status[i].Rune, ch)
			}
			if status[i].Style == StyleStatusInfo {
				t.Errorf("mode %s: badge cell %d uses status-info style", mode, i)
			}
		}
		if got := status[modeBadgeWidth].Style; got != StyleStatusInfo {
			t.Errorf("mode %s: status info starts with style %d at cell %d, want %d", mode, got, modeBadgeWidth, StyleStatusInfo)
		}
		r.Close()
	}
}

func TestStatusLineInfoUsesFixedSubtleStyle(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	if err := r.Draw(View{
		Lines: []string{"x"}, LineOffsets: []int{0}, TopLine: 0,
		TotalLines: 1, Width: 40, Height: 6, Path: "some/file.go", Mode: "NORMAL",
		CurrentLine: 0, CurrentCol: 0, SelectionCount: 1,
		Diagnostics: map[int]string{0: "error"},
		LSPStatus:   "python3",
	}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	fixed := "\x1b[0;37;40m"
	if !strings.Contains(out, fixed) {
		t.Fatalf("status info style %q not rendered in %q", fixed, out)
	}
	// The badge keeps its mode color; everything after it (cursor position,
	// diagnostics, LSP status, path) shares the fixed, unobtrusive background.
	seg := strings.SplitN(strings.SplitN(out, fixed, 2)[1], "\x1b[K", 2)[0]
	for _, want := range []string{"1:1", "✗1", "python3", "some/file.go"} {
		if !strings.Contains(seg, want) {
			t.Errorf("status info %q missing from fixed-style segment %q", want, seg)
		}
	}
}

func TestCursorStyleByMode(t *testing.T) {
	cases := []struct {
		name   string
		cursor CursorStyle
		want   Style
		others []Style
	}{
		{"normal", CursorBlock, StyleCursorMain, []Style{StyleCursorBarMain, StyleCursorSelectMain}},
		{"insert", CursorBar, StyleCursorBarMain, []Style{StyleCursorMain, StyleCursorSelectMain}},
		{"select", CursorSelect, StyleCursorSelectMain, []Style{StyleCursorMain, StyleCursorBarMain}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf strings.Builder
			r := NewRenderer(&buf)
			defer r.Close()
			if err := r.Draw(View{
				Lines: []string{"abc"}, LineOffsets: []int{0}, TopLine: 0,
				TotalLines: 1, Width: 20, Height: 6, Path: "test.txt", Mode: tc.name,
				Cursor: tc.cursor, CurrentLine: 0, CurrentCol: 0,
				Selections: []Range{{Start: 0, End: 0, Head: 0, Main: true}},
			}); err != nil {
				t.Fatal(err)
			}
			got := r.prev[0][gutterWidth(1)]
			if got.Style != tc.want {
				t.Errorf("cursor cell style = %d, want %d", got.Style, tc.want)
			}
			// The caret is an overlay: the character under it must survive.
			if got.Rune != 'a' {
				t.Errorf("cursor cell rune = %q, want 'a' (glyph must not be hidden)", got.Rune)
			}
			for _, other := range tc.others {
				for _, row := range r.prev {
					for _, cell := range row {
						if cell.Width > 0 && cell.Style == other {
							t.Errorf("unexpected cursor style %d present in frame", other)
						}
					}
				}
			}
			out := buf.String()
			if tc.cursor != CursorBlock {
				gw := gutterWidth(1)
				seq := fmt.Sprintf("\x1b[1;%dH\x1b[6 q\x1b[?25h", gw+1)
				if !strings.Contains(out, seq) {
					t.Errorf("frame does not position the bar caret at the cursor cell: %q", out)
				}
			}
			for y, row := range r.prev {
				for x := gutterWidth(1); x < len(row); x++ {
					if row[x].Width > 0 && row[x].Rune == '│' {
						t.Errorf("cell (%d,%d) is the old bar glyph; characters must stay visible", y, x)
					}
				}
			}
			if !strings.Contains(out, sgr(tc.want)) {
				t.Errorf("frame does not emit the cursor SGR %q: %q", sgr(tc.want), out)
			}
		})
	}
}

func TestSelectCursorHeadOverSelection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		headCol   int
		bodyCol   int
		selection Range
	}{
		{"forward", 4, 1, Range{Start: 1, End: 4, Head: 4, Main: true}},
		{"backward", 1, 3, Range{Start: 1, End: 4, Head: 1, Main: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf strings.Builder
			r := NewRenderer(&buf)
			defer r.Close()
			if err := r.Draw(View{
				Lines: []string{"abcde"}, LineOffsets: []int{0}, TopLine: 0,
				TotalLines: 1, Width: 20, Height: 6, Path: "test.txt", Mode: "VISUAL",
				Cursor: CursorSelect, CurrentLine: 0, CurrentCol: tc.headCol,
				Selections: []Range{tc.selection},
			}); err != nil {
				t.Fatal(err)
			}
			gw := gutterWidth(1)
			head := r.prev[0][gw+tc.headCol]
			if head.Style != StyleCursorSelectMain {
				t.Errorf("head style = %d, want StyleCursorSelectMain", head.Style)
			}
			if want := rune("abcde"[tc.headCol]); head.Rune != want {
				t.Errorf("head rune = %q, want %q (selection head glyph must stay visible)", head.Rune, want)
			}
			if got := r.prev[0][gw+tc.bodyCol].Style; got != StyleSelMain {
				t.Errorf("selection body style = %d, want StyleSelMain", got)
			}
			if got := r.prev[0][gw].Style; got != StyleNormal {
				t.Errorf("outside selection style = %d, want StyleNormal", got)
			}
		})
	}
}

// TestBarCursorOverlaysGlyphs checks that insert/select carets never replace a
// character: the caret is the terminal's own thin bar, positioned on the cell
// boundary, while every glyph remains in the frame.
func TestBarCursorOverlaysGlyphs(t *testing.T) {
	cases := []struct {
		name   string
		cursor CursorStyle
		line   string
		head   int
		col    int // expected 1-based caret column
	}{
		{"insert middle", CursorBar, "abc", 1, 6},
		{"insert end of line", CursorBar, "abc", 3, 8},
		{"select head", CursorSelect, "abcde", 2, 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf strings.Builder
			r := NewRenderer(&buf)
			defer r.Close()
			if err := r.Draw(View{
				Lines: []string{tc.line}, LineOffsets: []int{0}, TopLine: 0,
				TotalLines: 1, Width: 30, Height: 6, Path: "test.txt",
				Cursor:     tc.cursor,
				Selections: []Range{{Start: tc.head, End: tc.head, Head: tc.head, Main: true}},
			}); err != nil {
				t.Fatal(err)
			}
			gw := gutterWidth(1)
			for i, ch := range tc.line {
				if got := r.prev[0][gw+i].Rune; got != ch {
					t.Errorf("cell %d rune = %q, want %q (glyph hidden by caret)", i, got, ch)
				}
			}
			seq := fmt.Sprintf("\x1b[1;%dH\x1b[6 q\x1b[?25h", tc.col)
			if !strings.Contains(buf.String(), seq) {
				t.Errorf("caret not placed at column %d: %q", tc.col, buf.String())
			}
		})
	}

	// Whitespace glyphs are drawn with the same overlay rule: the marker in
	// the cursor cell stays visible, and the caret sits on its left boundary.
	t.Run("whitespace glyphs", func(t *testing.T) {
		var buf strings.Builder
		r := NewRenderer(&buf)
		defer r.Close()
		if err := r.Draw(View{
			Lines: []string{"a\tb c"}, LineOffsets: []int{0}, TopLine: 0,
			TotalLines: 1, Width: 30, Height: 6, Path: "test.txt",
			Cursor: CursorBar, Whitespace: Whitespace{Tab: "→", Space: "·"},
			Selections: []Range{{Start: 1, End: 1, Head: 1, Main: true}},
		}); err != nil {
			t.Fatal(err)
		}
		gw := gutterWidth(1)
		row := r.prev[0]
		for x := gw; x < len(row); x++ {
			if row[x].Width > 0 && row[x].Rune == '│' {
				t.Fatalf("cell %d still uses the old bar glyph", x)
			}
		}
		got := renderedCells(r, 0, gw+7)
		if want := alignRight("1", gw-2) + "│ a→  b·c"; got != want {
			t.Errorf("row = %q, want %q", got, want)
		}
		seq := fmt.Sprintf("\x1b[1;%dH\x1b[6 q\x1b[?25h", gw+2)
		if !strings.Contains(buf.String(), seq) {
			t.Errorf("caret not placed on the tab glyph: %q", buf.String())
		}
	})
}

func TestWhitespaceGlyphsRendered(t *testing.T) {
	draw := func(ws Whitespace) string {
		var buf strings.Builder
		r := NewRenderer(&buf)
		if err := r.Draw(View{
			Lines: []string{"a\tb c ", "x"}, LineOffsets: []int{0, 6},
			TotalLines: 2, Width: 40, Height: 6, Path: "test.txt", Mode: "NORMAL",
			Whitespace: ws,
		}); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}

	shown := draw(Whitespace{Tab: "→", Space: "·", EOL: "↵"})
	for _, glyph := range []string{"→", "·", "↵"} {
		if !strings.Contains(shown, glyph) {
			t.Errorf("whitespace glyph %q not rendered in %q", glyph, shown)
		}
	}
	if got := strings.Count(shown, "↵"); got != 1 {
		t.Errorf("EOL glyph count = %d, want 1 (last line has no newline): %q", got, shown)
	}

	// Zero value: nothing changes.
	plain := draw(Whitespace{})
	for _, glyph := range []string{"→", "·", "↵"} {
		if strings.Contains(plain, glyph) {
			t.Errorf("default rendering unexpectedly shows %q in %q", glyph, plain)
		}
	}

	// Trailing: only the final space of "a\tb c " is marked.
	trailing := draw(Whitespace{Space: "·", Trailing: true})
	if got := strings.Count(trailing, "·"); got != 1 {
		t.Errorf("trailing space markers = %d, want 1: %q", got, trailing)
	}
}

func TestCompletionMenuRendered(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	if err := r.Draw(View{
		Lines: []string{"x"}, LineOffsets: []int{0}, TotalLines: 1,
		Width: 40, Height: 10, Path: "test.txt", Mode: "COMMAND",
		Prompt: ":w", Completion: []string{"w", "write", "wq", "write-quit"},
		CompletionSel: 2, CurrentLine: 0, CurrentCol: 0, SelectionCount: 1,
	}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"w", "write", "wq", "write-quit"} {
		if !strings.Contains(out, want) {
			t.Errorf("completion menu missing %q in %q", want, out)
		}
	}
	if !strings.Contains(out, sgr(StyleCompletionSel)) {
		t.Error("selected completion entry is not highlighted")
	}
}

// rowOfText returns the 1-based terminal row on which text was emitted.
func rowOfText(t *testing.T, out, text string) int {
	t.Helper()
	i := strings.Index(out, text)
	if i < 0 {
		t.Fatalf("text %q not found in %q", text, out)
	}
	prefix := out[:i]
	k := strings.LastIndex(prefix, ";1H")
	if k < 0 {
		t.Fatalf("no row prefix before %q in %q", text, out)
	}
	j := strings.LastIndex(prefix[:k], "\x1b[")
	if j < 0 {
		t.Fatalf("bad row prefix before %q in %q", text, out)
	}
	row, err := strconv.Atoi(prefix[j+2 : k])
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func TestCompletionMenuBottomAligned(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	items := []string{"w", "write", "wq", "write-quit"}
	if err := r.Draw(View{
		Lines: []string{"x"}, LineOffsets: []int{0}, TotalLines: 1,
		Width: 40, Height: 10, Path: "test.txt", Mode: "COMMAND",
		Prompt: ":w", Completion: items, CompletionSel: 3,
	}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	// Height 10 => contentH 8, status on row 9. Four candidates occupy rows
	// 5..8, with the last one immediately above the status line.
	if got := rowOfText(t, out, "write-quit"); got != 8 {
		t.Errorf("last candidate row = %d, want 8", got)
	}
	if got := rowOfText(t, out, "write"); got != 6 {
		t.Errorf("second candidate row = %d, want 6", got)
	}
	if got := rowOfText(t, out, "wq"); got != 7 {
		t.Errorf("third candidate row = %d, want 7", got)
	}
}

func TestCompletionSelectionStyleDoesNotBoldText(t *testing.T) {
	code := sgr(StyleCompletionSel)
	if !strings.Contains(code, "7") {
		t.Fatalf("selected completion band is not reversed: %q", code)
	}
	for _, part := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(code, "\x1b["), "m"), ";") {
		if part == "1" {
			t.Fatalf("selected completion style is bold, so its glyphs shift: %q", code)
		}
	}
	if code == sgr(StylePopup) {
		t.Fatal("selected completion band is not distinguishable from the others")
	}
}

func TestCompletionMenuUniformWidth(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	// Some candidates carry leading indentation; none of it should shift the
	// command name away from the common start column.
	items := []string{"  w", "\twrite", "wq", "　write-quit"}
	v := View{
		Lines: []string{"x"}, LineOffsets: []int{0}, TotalLines: 1,
		Width: 40, Height: 10, Path: "test.txt", Mode: "COMMAND",
		Prompt: ":w", Completion: items, CompletionSel: 2,
	}
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	gw := gutterWidth(v.TotalLines)
	boxW := v.Width - gw
	if boxW > 60 {
		boxW = 60
	}
	col := gw // the band starts at the first content column
	start := v.Height - 2 - len(items)
	for i, item := range items {
		row := r.prev[start+i]
		styl := StylePopup
		if i == 2 {
			styl = StyleCompletionSel
		}
		name := strings.TrimLeftFunc(item, unicode.IsSpace)
		if row[col].Rune != ' ' || row[col+1].Rune != rune(name[0]) {
			t.Errorf("candidate %q: name does not start at column %d", item, col+1)
		}
		for x := col; x < col+boxW && x < v.Width; x++ {
			if row[x].Style != styl {
				t.Fatalf("candidate %q: cell at column %d has style %v, want %v", item, x, row[x].Style, styl)
			}
		}
		for x := col + StringWidth(" "+name); x < col+boxW && x < v.Width; x++ {
			if row[x].Rune != ' ' {
				t.Errorf("candidate %q: padding cell at column %d = %q, want space", item, x, row[x].Rune)
			}
		}
	}
}

// The popup covers the buffer's first content column. Otherwise a narrow
// glyph, a wide glyph or no glyph at all in that column shows in front of the
// band, so the menu appears to start at a different x on each row.
func TestCompletionMenuHidesBufferColumn(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	// Four candidates, four rows; give each a different first buffer glyph.
	v := View{
		Lines: []string{
			"filler", "filler", "filler", "filler",
			"ascii start", "漢字 start", "", "z start",
		},
		LineOffsets: []int{0, 7, 14, 21, 28, 40, 45, 46}, TotalLines: 8,
		Width: 80, Height: 10, Path: "test.txt", Mode: "COMMAND",
		Prompt: ":w", Completion: []string{"w", "write", "wq", "write-quit"},
		CompletionSel: 1,
	}
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	gw := gutterWidth(v.TotalLines)
	items := []string{"w", "write", "wq", "write-quit"}
	start := v.Height - 2 - len(items)
	for i := range items {
		row := r.prev[start+i]
		styl := StylePopup
		if i == 1 {
			styl = StyleCompletionSel
		}
		if row[gw].Rune != ' ' || row[gw].Style != styl {
			t.Errorf("row %d: first content column = %q/%v, want a %v band space",
				i, row[gw].Rune, row[gw].Style, styl)
		}
		if row[gw+1].Rune != rune(items[i][0]) {
			t.Errorf("row %d: candidate starts at column %d, got %q", i, gw+2, row[gw+1].Rune)
		}
	}
}

// hasUnderline reports whether a style emits the SGR 4 underline attribute.
func hasUnderline(s Style) bool {
	code := strings.TrimSuffix(strings.TrimPrefix(sgr(s), "\x1b["), "m")
	for _, part := range strings.Split(code, ";") {
		if part == "4" {
			return true
		}
	}
	return false
}

func assertNoUnderlinedCells(t *testing.T, row []Cell, fromCol int) {
	t.Helper()
	for x := fromCol; x < len(row); x++ {
		if row[x].Width > 0 && hasUnderline(row[x].Style) {
			t.Errorf("cell %d rune %q has underlined style %q", x, row[x].Rune, sgr(row[x].Style))
		}
	}
}

// Empty buffer lines (including the "~" rows past EOF) and the cursor cell
// must not draw an underline in any mode.
func TestEmptyLinesAndCursorHaveNoUnderline(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cursor CursorStyle
		sels   []Range
	}{
		{"insert", CursorBar, []Range{{Start: 0, End: 0, Head: 0, Main: true}}},
		{"visual", CursorSelect, []Range{{Start: 0, End: 0, Head: 0, Main: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf strings.Builder
			r := NewRenderer(&buf)
			defer r.Close()
			v := View{
				Lines:       []string{"ab", "", "cd"},
				LineOffsets: []int{0, 3, 4},
				TotalLines:  3,
				Width:       30, Height: 7, Path: "test.txt",
				Cursor:     tc.cursor,
				Selections: tc.sels,
			}
			gw := gutterWidth(v.TotalLines)
			if err := r.Draw(v); err != nil {
				t.Fatal(err)
			}
			for y, row := range r.prev[:v.Height-2] {
				assertNoUnderlinedCells(t, row, gw)
				if hasUnderline(row[0].Style) {
					t.Errorf("gutter row %d is underlined", y)
				}
			}
		})
	}

	// A selection crossing blank lines keeps underlining the selected text,
	// but its end-of-line markers and cursor head stay free of underlines.
	t.Run("selection crossing empty line", func(t *testing.T) {
		var buf strings.Builder
		r := NewRenderer(&buf)
		defer r.Close()
		v := View{
			Lines:       []string{"ab", "", "cd"},
			LineOffsets: []int{0, 3, 4},
			TotalLines:  3,
			Width:       30, Height: 7, Path: "test.txt",
			Cursor:     CursorSelect,
			Selections: []Range{{Start: 1, End: 6, Head: 6, Main: true}},
		}
		gw := gutterWidth(v.TotalLines)
		if err := r.Draw(v); err != nil {
			t.Fatal(err)
		}
		if got := r.prev[0][gw+1].Style; got != StyleSelMain {
			t.Errorf("selected text style = %d, want StyleSelMain", got)
		}
		if got := r.prev[1][gw].Style; got != StyleSelMainEOL {
			t.Errorf("empty line EOL marker = %d, want StyleSelMainEOL", got)
		}
		assertNoUnderlinedCells(t, r.prev[1], gw)
		if got := r.prev[2][gw+2].Style; got != StyleCursorSelectMain {
			t.Errorf("selection head style = %d, want StyleCursorSelectMain", got)
		}
	})
}

// renderedCells returns the first n cells of a row as text. Untouched cells
// (the gap between the gutter and the text) become spaces.
func renderedCells(r *Renderer, y, n int) string {
	var b strings.Builder
	for x := 0; x < n && x < len(r.prev[y]); x++ {
		c := r.prev[y][x]
		if c.Width == 0 {
			b.WriteByte(' ')
		} else {
			b.WriteRune(c.Rune)
		}
	}
	return b.String()
}

func TestGutterWideLineNumbersDoNotOverlapText(t *testing.T) {
	const text = "ABCDEFGHIJ"
	lines := make([]string, 6)
	offsets := make([]int, 6)
	for i := range lines {
		lines[i] = text
		offsets[i] = i * (len(text) + 1)
	}
	var buf strings.Builder
	r := NewRenderer(&buf)
	v := View{
		Lines: lines, LineOffsets: offsets, TopLine: 99, TotalLines: 1000,
		Width: 40, Height: 8, Path: "test.go", Mode: "NORMAL",
		CurrentLine: 99, SelectionCount: 1,
		Selections: []Range{{Start: 0, End: 0, Main: true}},
	}
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	gw := gutterWidth(v.TotalLines)
	if gw <= 5 {
		t.Fatalf("gutter width %d is too narrow for three-digit numbers", gw)
	}
	// Row 0 is line 100: the number must sit entirely inside the gutter and
	// the file text must begin at the first content column.
	row := renderedCells(r, 0, gw+len(text))
	if want := alignRight("100", gw-2) + "│ " + text; row != want {
		t.Fatalf("row = %q, want %q (number overlaps the text)", row, want)
	}
}

func TestRelativeLineNumbers(t *testing.T) {
	draw := func(relative bool) []string {
		lines := []string{"a", "b", "c", "d", "e", "f"}
		offsets := []int{0, 2, 4, 6, 8, 10}
		var buf strings.Builder
		r := NewRenderer(&buf)
		v := View{
			Lines: lines, LineOffsets: offsets, TopLine: 0, TotalLines: len(lines),
			Width: 40, Height: 9, Path: "test.go", Mode: "NORMAL",
			CurrentLine: 2, RelativeLines: relative, SelectionCount: 1,
			Selections: []Range{{Start: 4, End: 4, Main: true}},
		}
		if err := r.Draw(v); err != nil {
			t.Fatal(err)
		}
		gw := gutterWidth(v.TotalLines)
		out := make([]string, len(lines))
		for i := range out {
			out[i] = renderedCells(r, i, gw-1)
		}
		return out
	}

	wantAbsolute := []string{" 1│", " 2│", " 3│", " 4│", " 5│", " 6│"}
	if got := draw(false); !reflect.DeepEqual(got, wantAbsolute) {
		t.Fatalf("absolute gutter = %q, want %q", got, wantAbsolute)
	}
	// Distances from line 3; the cursor line keeps its absolute number.
	wantRelative := []string{" 2│", " 1│", " 3│", " 1│", " 2│", " 3│"}
	if got := draw(true); !reflect.DeepEqual(got, wantRelative) {
		t.Fatalf("relative gutter = %q, want %q", got, wantRelative)
	}
}

func TestRenderAndDiff(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	v := View{
		Lines:          []string{"hello 世界", "second"},
		LineOffsets:    []int{0, 13},
		TopLine:        0,
		TotalLines:     2,
		Width:          40,
		Height:         6,
		Selections:     []Range{{Start: 0, End: 5, Main: true}},
		Path:           "test.go",
		Mode:           "NORMAL",
		CurrentLine:    0,
		CurrentCol:     0,
		SelectionCount: 1,
	}
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	first := buf.String()
	if !strings.Contains(first, "hello") || !strings.Contains(first, "NORMAL") {
		t.Fatalf("missing content in frame: %q", first)
	}
	buf.Reset()
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Fatalf("unchanged frame emitted %d bytes", buf.Len())
	}
	v.Lines[1] = "changed"
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "changed") || strings.Contains(buf.String(), "hello") {
		t.Fatalf("diff emitted unexpected content: %q", buf.String())
	}
}

// Split panes draw their own frames in the cell ring outside their content
// rects. The active pane uses a bold double-line frame and a title so it is
// distinguishable from its neighbour even at a shared boundary.
func TestPaneFramesDrawBoundaryAndHighlightActive(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	v := View{
		Width: 40, Height: 12, Path: "left.txt", Mode: "NORMAL",
		Panes: []Pane{
			{
				Rect: Rect{X: 1, Y: 1, W: 18, H: 8}, Active: false,
				Frame: true, Title: "1 left.txt",
				Lines: []string{"left"}, LineOffsets: []int{0}, TotalLines: 1,
			},
			{
				Rect: Rect{X: 21, Y: 1, W: 18, H: 8}, Active: true,
				Frame: true, Title: "2 right.txt",
				Lines: []string{"right"}, LineOffsets: []int{0}, TotalLines: 1,
				Selections: []Range{{Start: 0, End: 0, Main: true}},
			},
		},
	}
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	check := func(y, x int, want rune, st Style) {
		t.Helper()
		got := r.prev[y][x]
		if got.Rune != want || got.Style != st {
			t.Errorf("cell (%d,%d) = %q/%d, want %q/%d", y, x, got.Rune, got.Style, want, st)
		}
	}
	// Inactive left pane: single faint frame.
	check(0, 0, '┌', StyleWinFrame)
	check(4, 0, '│', StyleWinFrame)
	check(0, 19, '┐', StyleWinFrame)
	check(4, 19, '│', StyleWinFrame)
	check(9, 0, '└', StyleWinFrame)
	check(9, 19, '┘', StyleWinFrame)
	// Active right pane: double bold frame on the adjacent boundary and edges.
	check(0, 20, '╔', StyleWinFrameActive)
	check(4, 20, '║', StyleWinFrameActive)
	check(0, 39, '╗', StyleWinFrameActive)
	check(4, 39, '║', StyleWinFrameActive)
	check(9, 20, '╚', StyleWinFrameActive)
	check(9, 39, '╝', StyleWinFrameActive)
	if sgr(StyleWinFrame) == sgr(StyleWinFrameActive) {
		t.Fatal("active and inactive frame styles are identical")
	}
	if !strings.Contains(renderedCells(r, 0, 40), "2 right.txt") {
		t.Errorf("active frame title missing from top row: %q", renderedCells(r, 0, 40))
	}
	if !strings.Contains(renderedCells(r, 1, 40), "left") ||
		!strings.Contains(renderedCells(r, 1, 40), "right") {
		t.Errorf("pane content hidden by frames: %q", renderedCells(r, 1, 40))
	}
	// Redraw after switching the active pane: highlight must move with it.
	v.Panes[0].Active, v.Panes[1].Active = true, false
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	check(4, 19, '║', StyleWinFrameActive)
	check(4, 20, '│', StyleWinFrame)
	check(0, 0, '╔', StyleWinFrameActive)
	check(0, 39, '┐', StyleWinFrame)
}

// Empty cells in a split layout must be real spaces so writeRow emits every
// column; otherwise blank cells are skipped and the right pane's gutter is
// pulled left next to the left pane's gutter.
func TestVerticalSplitPanesKeepColumnPositions(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	v := View{
		Width: 60, Height: 12, Path: "left.txt", Mode: "NORMAL",
		Panes: []Pane{
			{
				Rect: Rect{X: 1, Y: 1, W: 28, H: 8}, Active: false,
				Frame: true, Title: "1 left.txt",
				Lines: []string{"alpha"}, LineOffsets: []int{0}, TotalLines: 1,
			},
			{
				Rect: Rect{X: 31, Y: 1, W: 28, H: 8}, Active: true,
				Frame: true, Title: "2 right.txt",
				Lines: []string{"beta"}, LineOffsets: []int{0}, TotalLines: 1,
				Selections: []Range{{Start: 0, End: 0, Main: true}},
			},
		},
	}
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	gw := gutterWidth(1)
	row := r.prev[1]
	check := func(x int, want rune, st Style) {
		t.Helper()
		if got := row[x]; got.Rune != want || got.Style != st {
			t.Errorf("cell %d = %q/%d, want %q/%d", x, got.Rune, got.Style, want, st)
		}
	}
	leftX, rightX := v.Panes[0].Rect.X, v.Panes[1].Rect.X
	check(leftX-1, '│', StyleWinFrame)          // left pane left frame
	check(leftX+gw-2, '│', StyleGutter)         // left gutter separator
	check(leftX+gw, 'a', StyleNormal)           // left text
	check(leftX+28, '│', StyleWinFrame)         // left pane right frame
	check(rightX-1, '║', StyleWinFrameActive)   // right pane left frame
	check(rightX+gw-2, '│', StyleGutter)       // right gutter separator
	if got := row[rightX+gw]; got.Rune != 'b' {
		t.Errorf("right text cell %d = %q, want 'b'", rightX+gw, got.Rune)
	}
	check(rightX+28, '║', StyleWinFrameActive) // right pane right frame
	for x := leftX + gw + len("alpha"); x < leftX+28; x++ {
		if row[x].Rune != ' ' {
			t.Errorf("left pane gap cell %d = %q, want space", x, row[x].Rune)
		}
	}
	if rightX+gw-2 <= leftX+28 {
		t.Fatal("right pane gutter is not to the right of the left pane")
	}

	// The emitted ANSI row must carry all 60 columns, not collapse blanks.
	out := buf.String()
	start := strings.Index(out, "\x1b[2;1H")
	if start < 0 {
		t.Fatal("row 2 not emitted")
	}
	seg := out[start+6:]
	if end := strings.Index(seg, "\x1b[K"); end >= 0 {
		seg = seg[:end]
	}
	var plain strings.Builder
	for i := 0; i < len(seg); {
		if seg[i] == '\x1b' && i+1 < len(seg) && seg[i+1] == '[' {
			j := i + 2
			for j < len(seg) && !((seg[j] >= 'A' && seg[j] <= 'Z') || (seg[j] >= 'a' && seg[j] <= 'z')) {
				j++
			}
			if j < len(seg) {
				j++
			}
			i = j
			continue
		}
		plain.WriteByte(seg[i])
		i++
	}
	if got := StringWidth(plain.String()); got != v.Width {
		t.Errorf("emitted row width = %d, want %d: %q", got, v.Width, plain.String())
	}
}

func TestPaneFramesHorizontalSplitAndUnframedPanes(t *testing.T) {
	var buf strings.Builder
	r := NewRenderer(&buf)
	v := View{
		Width: 30, Height: 12, Path: "top.txt", Mode: "NORMAL",
		Panes: []Pane{
			{
				Rect: Rect{X: 1, Y: 1, W: 28, H: 3}, Active: true,
				Frame: true, Title: "1 top.txt",
				Lines: []string{"top"}, LineOffsets: []int{0}, TotalLines: 1,
			},
			{
				Rect: Rect{X: 1, Y: 6, W: 28, H: 3}, Active: false,
				Frame: true, Title: "2 bottom.txt",
				Lines: []string{"bottom"}, LineOffsets: []int{0}, TotalLines: 1,
			},
		},
	}
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	if got := r.prev[4][24]; got.Rune != '═' || got.Style != StyleWinFrameActive {
		t.Errorf("active bottom edge = %q/%d, want ═/active", got.Rune, got.Style)
	}
	if got := r.prev[5][24]; got.Rune != '─' || got.Style != StyleWinFrame {
		t.Errorf("inactive top edge = %q/%d, want ─/inactive", got.Rune, got.Style)
	}
	// Panes without Frame (e.g. IME preview) keep the unframed rendering.
	buf.Reset()
	r = NewRenderer(&buf)
	v.Panes[0].Frame, v.Panes[1].Frame = false, false
	if err := r.Draw(v); err != nil {
		t.Fatal(err)
	}
	for _, row := range r.prev[:10] {
		for _, c := range row {
			if c.Style == StyleWinFrame || c.Style == StyleWinFrameActive {
				t.Fatal("unframed pane drew a window frame")
			}
		}
	}
}
