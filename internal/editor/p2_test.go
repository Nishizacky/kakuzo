package editor

import (
	"strings"
	"testing"

	"kakuzo/internal/selection"
	"kakuzo/internal/term"
)

func TestRegexSelectAndReplace(t *testing.T) {
	e := NewBuffer("apples and apples")
	typeKeys(e, "x")
	typeKeys(e, "sapples")
	enter(e)
	if e.Selections().Len() != 2 {
		t.Fatalf("s selections = %d, want 2", e.Selections().Len())
	}
	for _, s := range e.Selections().All() {
		if got := e.Buffer().Slice(s.Start(), s.End()); got != "apples" {
			t.Fatalf("regex selection = %q", got)
		}
	}
	typeKeys(e, "cpears")
	esc(e)
	if e.Buffer().String() != "pears and pears" {
		t.Fatalf("change after s = %q", e.Buffer().String())
	}

	e = NewBuffer("a  b   c")
	typeKeys(e, "%s  +")
	enter(e)
	if e.Selections().Len() != 2 {
		t.Fatalf("regex matches = %d, want 2", e.Selections().Len())
	}
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'r', Mod: term.ModAlt})
	typeKeys(e, " ")
	enter(e)
	if e.Buffer().String() != "a b c" {
		t.Fatalf("Alt-r replace = %q", e.Buffer().String())
	}
	press(e, 'u')
	if e.Buffer().String() != "a  b   c" {
		t.Fatalf("undo of Alt-r = %q", e.Buffer().String())
	}
}

func TestAlignSelections(t *testing.T) {
	e := NewBuffer("a x\nb  y\nc   z\n")
	e.sels = selection.FromRanges([]selection.Selection{
		{Anchor: 2, Head: 3},   // x at col 2
		{Anchor: 7, Head: 8},   // y at col 3
		{Anchor: 13, Head: 14}, // z at col 4
	}, 0)
	press(e, '&')
	if got := e.Buffer().String(); got != "a   x\nb   y\nc   z\n" {
		t.Fatalf("aligned = %q", got)
	}
}

func TestSplitSelectionsByNewline(t *testing.T) {
	e := NewBuffer("  a\n  b\n")
	typeKeys(e, "2x")
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 's', Mod: term.ModAlt})
	if e.Selections().Len() != 2 {
		t.Fatalf("Alt-s selections = %d, want 2", e.Selections().Len())
	}
	var got []string
	for _, s := range e.Selections().All() {
		got = append(got, e.Buffer().Slice(s.Start(), s.End()))
	}
	if strings.Join(got, "|") != "a|b" {
		t.Fatalf("Alt-s contents = %v", got)
	}
}

func TestCopyToSuitableLineAndDropMain(t *testing.T) {
	e := NewBuffer("abc\nxbc\n")
	press(e, ';')
	press(e, 'C')
	if e.Selections().Len() != 2 {
		t.Fatalf("C selections = %d, want 2", e.Selections().Len())
	}
	press(e, ',')
	if e.Selections().Len() != 1 {
		t.Fatalf(", selections = %d, want 1", e.Selections().Len())
	}

	e = NewBuffer("abc\nxbc\n")
	typeKeys(e, "j;")
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'C', Mod: term.ModAlt})
	if e.Selections().Len() != 2 {
		t.Fatalf("Alt-C selections = %d, want 2", e.Selections().Len())
	}
}

func TestRepeatInsertAndFind(t *testing.T) {
	e := NewBuffer("foo bar")
	typeKeys(e, "viwc")
	typeKeys(e, "cat")
	esc(e)
	if e.Buffer().String() != "cat bar" {
		t.Fatalf("change = %q", e.Buffer().String())
	}
	typeKeys(e, "w;")
	press(e, '.')
	if !strings.Contains(e.Buffer().String(), "cat cat") {
		t.Fatalf(". did not repeat insert: %q", e.Buffer().String())
	}
	// Deletes are not recorded as inserts.
	e = NewBuffer("abc")
	typeKeys(e, "l;d")
	press(e, '.')
	if e.Buffer().String() != "ac" {
		t.Fatalf(". repeated a delete: %q", e.Buffer().String())
	}
	// Alt-. re-applies the last find to all selections.
	e = NewBuffer("a[b]c[d]")
	typeKeys(e, "f[;")
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: '.', Mod: term.ModAlt})
	if got := e.Selections().Main().Head; got != 6 {
		t.Fatalf("Alt-. head = %d, want 6", got)
	}
}

func TestMainAndContentRotation(t *testing.T) {
	e := NewBuffer("a a a")
	typeKeys(e, "%sa")
	enter(e)
	if e.Selections().Len() != 3 || e.Selections().MainIndex() != 0 {
		t.Fatalf("setup: len=%d main=%d", e.Selections().Len(), e.Selections().MainIndex())
	}
	press(e, ')')
	if e.Selections().MainIndex() != 1 {
		t.Fatalf(") main = %d, want 1", e.Selections().MainIndex())
	}
	press(e, '(')
	if e.Selections().MainIndex() != 0 {
		t.Fatalf("( main = %d, want 0", e.Selections().MainIndex())
	}

	e = NewBuffer("cat,dog,cow")
	typeKeys(e, `%s\w+`)
	enter(e)
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: ')', Mod: term.ModAlt})
	if e.Buffer().String() != "cow,cat,dog" {
		t.Fatalf("Alt-) = %q", e.Buffer().String())
	}
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: '(', Mod: term.ModAlt})
	if e.Buffer().String() != "cat,dog,cow" {
		t.Fatalf("Alt-( = %q", e.Buffer().String())
	}
}

func TestCaseConversion(t *testing.T) {
	e := NewBuffer("abc")
	press(e, 'x')
	press(e, '~')
	if e.Buffer().String() != "ABC" {
		t.Fatalf("~ = %q", e.Buffer().String())
	}
	press(e, '`')
	if e.Buffer().String() != "abc" {
		t.Fatalf("` = %q", e.Buffer().String())
	}
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: '`', Mod: term.ModAlt})
	if e.Buffer().String() != "ABC" {
		t.Fatalf("Alt-` = %q", e.Buffer().String())
	}
	press(e, 'u')
	if e.Buffer().String() != "abc" {
		t.Fatalf("undo case = %q", e.Buffer().String())
	}
}

func TestRegexSplitSelections(t *testing.T) {
	e := NewBuffer("one. two! three")
	typeKeys(e, "x")
	typeKeys(e, `S\. |!`)
	enter(e)
	if e.Selections().Len() != 3 {
		t.Fatalf("S selections = %d, want 3", e.Selections().Len())
	}
	var got []string
	for _, s := range e.Selections().All() {
		got = append(got, e.Buffer().Slice(s.Start(), s.End()))
	}
	if strings.Join(got, "|") != "one|two|three" {
		t.Fatalf("S contents = %v", got)
	}
}
