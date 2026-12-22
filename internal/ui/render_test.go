package ui

import (
	"strconv"
	"strings"
	"testing"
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
	if !strings.Contains(out, sgr(StylePopupSel)) {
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
