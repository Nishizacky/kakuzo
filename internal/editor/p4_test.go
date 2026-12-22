package editor

import (
	"testing"

	"kakuzo/internal/term"
)

func TestCommentToggle(t *testing.T) {
	e := NewBuffer("Comment me please")
	e.HandleKey(ctrl('c'))
	if got := e.Buffer().String(); got != "# Comment me please" {
		t.Fatalf("comment = %q", got)
	}
	e.HandleKey(ctrl('c'))
	if got := e.Buffer().String(); got != "Comment me please" {
		t.Fatalf("uncomment = %q", got)
	}

	e = NewBuffer("# a\n# b\n# c")
	typeKeys(e, "3x")
	e.HandleKey(ctrl('c'))
	if got := e.Buffer().String(); got != "a\nb\nc" {
		t.Fatalf("uncomment all = %q", got)
	}

	e = NewBuffer("# a\nb")
	typeKeys(e, "2x")
	e.HandleKey(ctrl('c'))
	if got := e.Buffer().String(); got != "# a\n# b" {
		t.Fatalf("partial comment = %q", got)
	}
}

func TestMatchModeJumpAndObjects(t *testing.T) {
	e := NewBuffer("(abc)")
	press(e, 'm')
	if e.Mode() != ModeMatch {
		t.Fatalf("mode = %v", e.Mode())
	}
	press(e, 'm')
	if got := e.Selections().Main().Head; got != 4 {
		t.Fatalf("mm head = %d, want 4", got)
	}
	press(e, 'm')
	if got := e.Selections().Main().Head; got != 0 {
		t.Fatalf("mm back head = %d, want 0", got)
	}
	esc(e)

	e = NewBuffer("say (hello) now")
	typeKeys(e, "llll") // cursor on the '(' at offset 4
	typeKeys(e, "mi(")
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "hello" {
		t.Fatalf("mi( = %q", got)
	}
	if e.Mode() != ModeNormal {
		t.Fatalf("mode after mi( = %v", e.Mode())
	}
	typeKeys(e, "ma)")
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "(hello)" {
		t.Fatalf("ma) = %q", got)
	}
}

func TestSurroundCommands(t *testing.T) {
	e := NewBuffer("abc")
	typeKeys(e, "xms(")
	if got := e.Buffer().String(); got != "(abc)" {
		t.Fatalf("ms( = %q", got)
	}
	if e.Mode() != ModeNormal {
		t.Fatalf("mode after ms( = %v", e.Mode())
	}
	typeKeys(e, "md(")
	if got := e.Buffer().String(); got != "abc" {
		t.Fatalf("md( = %q", got)
	}
	typeKeys(e, "xms(")
	typeKeys(e, "mr([")
	if got := e.Buffer().String(); got != "[abc]" {
		t.Fatalf("mr([ = %q", got)
	}
	// No surrounding pair leaves the buffer untouched.
	e = NewBuffer("abc")
	typeKeys(e, "md(")
	if e.Buffer().String() != "abc" {
		t.Fatalf("md( without pair = %q", e.Buffer().String())
	}
}

func TestMatchModeCloseKeys(t *testing.T) {
	e := NewBuffer("x")
	press(e, 'm')
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'z', Mod: term.ModNone})
	esc(e)
	if e.Mode() != ModeNormal {
		t.Fatalf("Esc did not close match mode: %v", e.Mode())
	}
}
