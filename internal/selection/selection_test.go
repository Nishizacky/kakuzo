package selection

import (
	"testing"

	"kakuzo/internal/buffer"
)

func TestNormalizeMergeAndMain(t *testing.T) {
	ss := FromRanges([]Selection{
		{Anchor: 0, Head: 3},
		{Anchor: 2, Head: 5},
		{Anchor: 8, Head: 9},
	}, 1)
	if ss.Len() != 2 {
		t.Fatalf("Len=%d want 2", ss.Len())
	}
	if got := ss.Get(0); got != (Selection{Anchor: 0, Head: 5}) {
		t.Fatalf("merged=%v", got)
	}
	if ss.MainIndex() != 0 {
		t.Fatalf("MainIndex=%d want 0", ss.MainIndex())
	}
	ss.SetMain(1)
	if ss.Main() != (Selection{Anchor: 8, Head: 9}) {
		t.Fatalf("Main=%v", ss.Main())
	}
}

func TestMotions(t *testing.T) {
	b := buffer.New("hello world\nfoo bar")
	ss := New(0, 0).Extend(b, CharRight).Extend(b, CharRight).Extend(b, CharRight)
	if got := ss.Main(); got != (Selection{Anchor: 0, Head: 3}) {
		t.Fatalf("3*l = %v", got)
	}
	ss = ss.Extend(b, NextWord(false))
	if got := ss.Main(); got != (Selection{Anchor: 0, Head: 6}) {
		t.Fatalf("w = %v", got)
	}
	ss = ss.Extend(b, FindChar('r', true, true))
	if got := ss.Main(); got != (Selection{Anchor: 0, Head: 9}) {
		t.Fatalf("fr = %v", got)
	}
	ss = ss.Collapse().Extend(b, LineDown(3))
	line, col := b.LineCol(ss.Main().Head)
	if line != 1 || col != 3 {
		t.Fatalf("j = line %d col %d", line, col)
	}
}

func TestMultiSelectionEdits(t *testing.T) {
	b := buffer.New("one two one two")
	ss := SelectMatches(b, "one")
	if ss.Len() != 2 {
		t.Fatalf("matches=%d", ss.Len())
	}
	var edits []buffer.Edit
	yanks := make([]string, ss.Len())
	for i, s := range ss.All() {
		yanks[i] = b.Slice(s.Start(), s.End())
		edits = append(edits, buffer.Edit{Start: s.Start(), End: s.End(), Text: "ONE"})
	}
	// Apply in descending order so offsets remain valid.
	for i := len(edits) - 1; i >= 0; i-- {
		ed := edits[i]
		b.Delete(ed.Start, ed.End)
		b.Insert(ed.Start, ed.Text)
	}
	if b.String() != "ONE two ONE two" {
		t.Fatalf("got %q", b.String())
	}
	if yanks[0] != "one" || yanks[1] != "one" {
		t.Fatalf("yanks=%v", yanks)
	}
}

func TestTextObjects(t *testing.T) {
	b := buffer.New("foo(bar)baz")
	cur := Selection{Anchor: 4, Head: 4}
	got := InnerPair('(', ')')(b, cur)
	if b.Slice(got.Start(), got.End()) != "bar" {
		t.Fatalf("inner pair = %q", b.Slice(got.Start(), got.End()))
	}
	got = AroundPair('(', ')')(b, cur)
	if b.Slice(got.Start(), got.End()) != "(bar)" {
		t.Fatalf("around pair = %q", b.Slice(got.Start(), got.End()))
	}
	got = InnerWord(b, Selection{Anchor: 1, Head: 1})
	if b.Slice(got.Start(), got.End()) != "foo" {
		t.Fatalf("inner word = %q", b.Slice(got.Start(), got.End()))
	}
}

func TestMatchAndEnclosingPair(t *testing.T) {
	b := buffer.New("(a[b]c)")
	if a, z, o, c, ok := MatchPair(b, 0); !ok || a != 0 || z != 6 || o != '(' || c != ')' {
		t.Fatalf("MatchPair(0) = %d,%d,%q,%q,%v", a, z, o, c, ok)
	}
	if a, z, o, c, ok := MatchPair(b, 6); !ok || a != 0 || z != 6 || o != '(' || c != ')' {
		t.Fatalf("MatchPair(6) = %d,%d,%q,%q,%v", a, z, o, c, ok)
	}
	if a, z, o, c, ok := MatchPair(b, 4); !ok || a != 2 || z != 4 || o != '[' || c != ']' {
		t.Fatalf("MatchPair(4) = %d,%d,%q,%q,%v", a, z, o, c, ok)
	}
	if _, _, _, _, ok := MatchPair(b, 1); ok {
		t.Fatal("MatchPair on non-delimiter unexpectedly succeeded")
	}
	if a, z, o, c, ok := EnclosingPair(b, 3); !ok || a != 2 || z != 4 || o != '[' || c != ']' {
		t.Fatalf("EnclosingPair(3) = %d,%d,%q,%q,%v", a, z, o, c, ok)
	}
	if a, z, o, c, ok := EnclosingPair(b, 1); !ok || a != 0 || z != 6 || o != '(' || c != ')' {
		t.Fatalf("EnclosingPair(1) = %d,%d,%q,%q,%v", a, z, o, c, ok)
	}
}
