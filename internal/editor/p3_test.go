package editor

import (
	"testing"

	"kakuzo/internal/selection"
	"kakuzo/internal/term"
)

func ctrl(r rune) term.Key { return term.Key{Type: term.KeyRune, Rune: r, Mod: term.ModCtrl} }

func TestReplaceWithYank(t *testing.T) {
	e := NewBuffer("apples watermelons")
	typeKeys(e, "viwy")
	typeKeys(e, "wviw")
	press(e, 'R')
	if e.Buffer().String() != "apples apples" {
		t.Fatalf("R = %q", e.Buffer().String())
	}
}

func TestJoinLines(t *testing.T) {
	e := NewBuffer("This sentence\nis spilling\nover onto\nother lines.")
	typeKeys(e, "4xJ")
	if got := e.Buffer().String(); got != "This sentence is spilling over onto other lines." {
		t.Fatalf("J = %q", got)
	}
}

func TestIndentAndDedent(t *testing.T) {
	e := NewBuffer("a\nb")
	typeKeys(e, "%>")
	if got := e.Buffer().String(); got != "    a\n    b" {
		t.Fatalf("> = %q", got)
	}
	typeKeys(e, "%<")
	if got := e.Buffer().String(); got != "a\nb" {
		t.Fatalf("< = %q", got)
	}
}

func TestNumberIncrementAndSequence(t *testing.T) {
	e := NewBuffer("2) 6)")
	e.HandleKey(ctrl('a'))
	if got := e.Buffer().String(); got != "3) 6)" {
		t.Fatalf("Ctrl-a = %q", got)
	}
	typeKeys(e, "3l;")
	e.HandleKey(ctrl('x'))
	if got := e.Buffer().String(); got != "3) 5)" {
		t.Fatalf("Ctrl-x = %q", got)
	}

	e = NewBuffer("0\n0\n0")
	e.sels = selection.FromRangesKeepCollapsed([]selection.Selection{
		{Anchor: 0, Head: 0}, {Anchor: 2, Head: 2}, {Anchor: 4, Head: 4},
	}, 0)
	typeKeys(e, `"#`)
	e.HandleKey(ctrl('a'))
	if got := e.Buffer().String(); got != "1\n2\n3" {
		t.Fatalf(`"# Ctrl-a = %q`, got)
	}
}

func TestMacroRecordAndPlay(t *testing.T) {
	e := NewBuffer("hello\nworld")
	press(e, 'Q')
	if got := e.View(term.Size{Cols: 40, Rows: 10}).Recording; got != "RECORDING @" {
		t.Fatalf("recording label = %q", got)
	}
	typeKeys(e, "ix")
	esc(e)
	press(e, 'Q')
	if got := e.Buffer().String(); got != "xhello\nworld" {
		t.Fatalf("after recording = %q", got)
	}
	typeKeys(e, "j0;")
	press(e, 'q')
	if got := e.Buffer().String(); got != "xhello\nxworld" {
		t.Fatalf("after macro replay = %q", got)
	}
}

func TestJumplist(t *testing.T) {
	e := NewBuffer("aaa\nbbb\nccc")
	typeKeys(e, "2j;")
	e.HandleKey(ctrl('s'))
	typeKeys(e, "gg;")
	e.HandleKey(ctrl('s'))
	e.HandleKey(ctrl('o'))
	if got := e.Selections().Main().Head; got != 8 {
		t.Fatalf("Ctrl-o head = %d, want 8", got)
	}
	e.HandleKey(ctrl('i'))
	if got := e.Selections().Main().Head; got != 0 {
		t.Fatalf("Ctrl-i head = %d, want 0", got)
	}
}

func TestTwoLetterLabels(t *testing.T) {
	e := NewBuffer("hello here world")
	typeKeys(e, "gw")
	if !e.labelActive || len(e.labels) < 2 {
		t.Fatalf("labels = %v, active=%v", e.labels, e.labelActive)
	}
	typeKeys(e, "he")
	if e.labelActive {
		t.Fatal("labels were not cleared after jump")
	}
	if got := e.Selections().Main().Head; got != 0 {
		t.Fatalf("label jump head = %d, want 0", got)
	}
	// Esc also dismisses labels.
	typeKeys(e, "gw")
	if !e.labelActive {
		t.Fatal("gw did not activate labels")
	}
	esc(e)
	if e.labelActive {
		t.Fatal("Esc did not dismiss labels")
	}
}
