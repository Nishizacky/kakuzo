package ui

import (
	"strings"
	"testing"

	textmate "github.com/eugenioenko/textmate-go"
)

func TestModeBadgeStylesDiffer(t *testing.T) {
	normal, insert, selectStyle := sgr(StyleModeNormal), sgr(StyleModeInsert), sgr(StyleModeSelect)
	if normal == insert || insert == selectStyle || normal == selectStyle {
		t.Fatalf("mode badge colors are not distinct: %q %q %q", normal, insert, selectStyle)
	}
	if modeStyle("NORMAL") != StyleModeNormal ||
		modeStyle("INSERT") != StyleModeInsert ||
		modeStyle("VISUAL") != StyleModeSelect {
		t.Fatal("modeStyle did not select the expected badge style")
	}
}

func TestCursorBarStylesAreBrightAndDistinct(t *testing.T) {
	for _, s := range []Style{StyleCursorBar, StyleCursorBarMain, StyleCursorSelect, StyleCursorSelectMain} {
		if !strings.Contains(sgr(s), "37") {
			t.Errorf("cursor bar style %d is not bright: %q", s, sgr(s))
		}
		if hasUnderline(s) {
			t.Errorf("cursor bar style %d underlines the cursor cell: %q", s, sgr(s))
		}
	}
	if sgr(StyleCursorBar) == sgr(StyleSel) {
		t.Error("bar cursor is visually identical to a plain selection underline")
	}
	for _, s := range []Style{StyleSelEOL, StyleSelMainEOL} {
		if hasUnderline(s) {
			t.Errorf("line-end selection style %d underlines empty lines: %q", s, sgr(s))
		}
	}
}

func TestStylesUseTerminalPalette(t *testing.T) {
	for s := StyleNormal; s < styleLast; s++ {
		code := sgr(s)
		if strings.Contains(code, "38;5;") || strings.Contains(code, "48;5;") ||
			strings.Contains(code, "38;2;") || strings.Contains(code, "48;2;") {
			t.Errorf("style %d uses a non-terminal color: %q", s, code)
		}
		allowed := map[string]bool{
			"0": true, "1": true, "2": true, "3": true, "4": true, "7": true,
			"30": true, "31": true, "32": true, "33": true, "34": true,
			"35": true, "36": true, "37": true,
			"40": true, "41": true, "42": true, "43": true,
			"44": true, "45": true, "46": true, "47": true,
		}
		for _, part := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(code, "\x1b["), "m"), ";") {
			if !allowed[part] {
				t.Errorf("style %d uses non-standard SGR parameter %q", s, part)
			}
		}
	}
}

func TestAllTextMateCategoriesHaveStyles(t *testing.T) {
	for category := textmate.TokenCategoryPlain; category <= textmate.TokenCategoryInvalid; category++ {
		got := styleFor(category)
		if category == textmate.TokenCategoryPlain {
			if got != StyleNormal {
				t.Errorf("plain category mapped to style %d", got)
			}
			continue
		}
		if got == StyleNormal {
			t.Errorf("category %s has no style", category)
		}
	}
}

func TestUnsupportedFileTypesStayPlain(t *testing.T) {
	line := `func f() { if true { return 42 } } // note`
	h := newHighlighter()
	defer h.close()
	for _, path := range []string{"notes.txt", "README.md", "noext", "kz help"} {
		spans := h.spans(path, []string{line}, 0, 1)
		if len(spans) != 1 || len(spans[0]) != 1 || spans[0][0].Style != StyleNormal {
			t.Errorf("%q was highlighted: %#v", path, spans)
		}
	}
}

func TestGoGrammarProducesRichSpans(t *testing.T) {
	h := newHighlighter()
	defer h.close()
	lines := []string{
		"package main",
		"",
		`func main() { x := 42 /* note */ }`,
	}
	spans := h.spans("main.go", lines, 0, len(lines))
	if len(spans) != len(lines) {
		t.Fatalf("got %d span lists, want %d", len(spans), len(lines))
	}
	seen := map[Style]bool{}
	for i, list := range spans {
		if len(list) == 0 || list[0].Start != 0 {
			t.Errorf("line %d does not start at byte 0: %#v", i, list)
		}
		for j, sp := range list {
			if j > 0 && sp.Start <= list[j-1].Start {
				t.Errorf("line %d spans not ordered at %d: %#v", i, j, list)
			}
			seen[sp.Style] = true
		}
	}
	for _, want := range []Style{StyleKeyword, StyleNumber, StyleComment, StyleFunction} {
		if !seen[want] {
			t.Errorf("Go source did not produce style %d; saw %#v", want, seen)
		}
	}
}

func TestTokenizerStateAcrossLines(t *testing.T) {
	h := newHighlighter()
	defer h.close()
	lines := []string{`/* start`, `middle`, `end */ x`}
	spans := h.spans("main.go", lines, 0, len(lines))
	for i, want := range []Style{StyleComment, StyleComment, StyleComment} {
		if got := styleAt(spans[i], 0); got != want {
			t.Errorf("line %d at 0: style = %d, want %d", i, got, want)
		}
	}
	if got := styleAt(spans[2], len("end */ ")); got == StyleComment {
		t.Errorf("text after block comment is still a comment: style = %d", got)
	}
}

func TestRendererPlainModesEmitNoSyntaxColor(t *testing.T) {
	draw := func(path, line string, noHighlight bool) string {
		t.Helper()
		var buf strings.Builder
		r := NewRenderer(&buf)
		defer r.Close()
		if err := r.Draw(View{
			Lines: []string{line}, LineOffsets: []int{0}, TotalLines: 1,
			Width: 60, Height: 6, Path: path, Mode: "NORMAL",
			NoHighlight: noHighlight, SyntaxLines: []string{line},
		}); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	keyword := sgr(StyleKeyword)
	if out := draw("main.go", "func main()", false); !strings.Contains(out, keyword) {
		t.Errorf("expected keyword color for Go source: %q", out)
	}
	if out := draw("main.go", "func main()", true); strings.Contains(out, keyword) {
		t.Errorf("highlight=false still colored keywords: %q", out)
	}
	if out := draw("notes.txt", "func main()", false); strings.Contains(out, keyword) {
		t.Errorf("plain text file was highlighted: %q", out)
	}
}
