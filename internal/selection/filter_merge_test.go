package selection

import (
	"regexp"
	"testing"

	"kakuzo/internal/buffer"
)

func TestSelectionFilterAndMerge(t *testing.T) {
	b := buffer.New("cat dog bird cow")
	ss := FromRanges([]Selection{
		{Anchor: 0, Head: 3},
		{Anchor: 4, Head: 7},
		{Anchor: 8, Head: 12},
		{Anchor: 13, Head: 16},
	}, 2)

	kept := ss.KeepMatching(b, regexp.MustCompile("(cat|cow)"))
	if kept.Len() != 2 || kept.Main().Start() != 13 {
		t.Fatalf("KeepMatching = %v, main=%v", kept.All(), kept.Main())
	}
	removed := ss.RemoveMatching(b, regexp.MustCompile("^c"))
	if removed.Len() != 2 || removed.Get(0).Start() != 4 || removed.Get(1).Start() != 8 {
		t.Fatalf("RemoveMatching = %v", removed.All())
	}

	forward := FromRanges([]Selection{{Anchor: 7, Head: 4}, {Anchor: 16, Head: 13}}, 1).EnsureForward()
	for _, s := range forward.All() {
		if s.Dir() < 0 {
			t.Fatalf("EnsureForward left backward selection %v", s)
		}
	}

	touching := FromRanges([]Selection{
		{Anchor: 0, Head: 2},
		{Anchor: 2, Head: 4},
		{Anchor: 6, Head: 8},
	}, 2).Merge()
	if touching.Len() != 2 || touching.Get(0) != (Selection{Anchor: 0, Head: 4}) {
		t.Fatalf("Merge = %v", touching.All())
	}
	if touching.MainIndex() != 1 {
		t.Fatalf("Merge main = %d, want 1", touching.MainIndex())
	}

	b2 := buffer.New("a b X c\nd")
	consec := FromRanges([]Selection{
		{Anchor: 0, Head: 1},
		{Anchor: 2, Head: 3},
		{Anchor: 6, Head: 7},
		{Anchor: 8, Head: 9},
	}, 1).MergeConsecutive(b2)
	if consec.Len() != 3 || consec.Get(0) != (Selection{Anchor: 0, Head: 3}) {
		t.Fatalf("MergeConsecutive = %v", consec.All())
	}
}
