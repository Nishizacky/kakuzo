// Package selection implements Helix/Kakoune-style selections: an ordered set
// of disjoint anchor/head ranges that all motions and editing commands operate on.
package selection

import (
	"sort"

	"kakuzo/internal/buffer"
)

// Selection has an Anchor and a Head (byte offsets). Head is the cursor.
// Direction (Anchor -> Head) matters for text objects and insert-before/after.
type Selection struct {
	Anchor int
	Head   int
}

func (s Selection) Start() int {
	if s.Anchor <= s.Head {
		return s.Anchor
	}
	return s.Head
}

func (s Selection) End() int {
	if s.Anchor >= s.Head {
		return s.Anchor
	}
	return s.Head
}

func (s Selection) Empty() bool { return s.Anchor == s.Head }

// Dir returns +1 for a forward selection, -1 for backward, 0 for collapsed.
func (s Selection) Dir() int {
	switch {
	case s.Head > s.Anchor:
		return 1
	case s.Head < s.Anchor:
		return -1
	default:
		return 0
	}
}

func (s Selection) Contains(pos int) bool {
	return pos >= s.Start() && pos <= s.End()
}

// SelectionSet is a normalized (sorted, non-overlapping) set of selections.
type SelectionSet struct {
	items []Selection
	main  int
}

// New creates a single selection.
func New(anchor, head int) SelectionSet {
	return SelectionSet{items: []Selection{{Anchor: anchor, Head: head}}, main: 0}
}

// Normalize sorts and merges overlapping selections, tracking which merged
// selection contains the original main selection.
func Normalize(items []Selection, main int) ([]Selection, int) {
	return normalize(items, main, false)
}

// NormalizeKeepCollapsed is like Normalize but keeps distinct collapsed cursors
// at the same offset (needed for multi-cursor insert after deleting selections).
func NormalizeKeepCollapsed(items []Selection, main int) ([]Selection, int) {
	return normalize(items, main, true)
}

func normalize(items []Selection, main int, keepCollapsed bool) ([]Selection, int) {
	if len(items) == 0 {
		return []Selection{}, 0
	}
	type tagged struct {
		sel Selection
		tag int
	}
	taggedItems := make([]tagged, len(items))
	for i, s := range items {
		taggedItems[i] = tagged{sel: s, tag: i}
	}
	sort.SliceStable(taggedItems, func(i, j int) bool {
		a, b := taggedItems[i].sel, taggedItems[j].sel
		if a.Start() != b.Start() {
			return a.Start() < b.Start()
		}
		return a.End() < b.End()
	})

	out := []Selection{}
	tags := []map[int]bool{}
	for _, it := range taggedItems {
		s := it.sel
		tagset := map[int]bool{it.tag: true}
		if len(out) > 0 {
			last := out[len(out)-1]
			overlap := s.Start() < last.End() ||
				(!keepCollapsed && s.Start() == last.End() && s.Empty() && last.Empty())
			if overlap {
				if s.End() > last.End() {
					last.Head = s.End() // s is forward from Start
				}
				out[len(out)-1] = last
				for k := range tags[len(tags)-1] {
					tagset[k] = true
				}
				tags[len(tags)-1] = tagset
				continue
			}
		}
		// Keep the original direction if s is backward.
		if s.Dir() < 0 {
			s.Anchor, s.Head = s.End(), s.Start()
		} else {
			s.Anchor, s.Head = s.Start(), s.End()
		}
		out = append(out, s)
		tags = append(tags, tagset)
	}
	mainIdx := 0
	for i, t := range tags {
		if t[main] {
			mainIdx = i
			break
		}
	}
	return out, mainIdx
}

// FromRanges builds a normalized set from raw selections with main index main.
func FromRanges(items []Selection, main int) SelectionSet {
	if main < 0 || main >= len(items) {
		main = 0
	}
	norm, mainIdx := Normalize(items, main)
	return SelectionSet{items: norm, main: mainIdx}
}

// FromRangesKeepCollapsed preserves distinct collapsed cursors at the same offset.
func FromRangesKeepCollapsed(items []Selection, main int) SelectionSet {
	if main < 0 || main >= len(items) {
		main = 0
	}
	norm, mainIdx := NormalizeKeepCollapsed(items, main)
	return SelectionSet{items: norm, main: mainIdx}
}

func (ss SelectionSet) Len() int            { return len(ss.items) }
func (ss SelectionSet) Get(i int) Selection { return ss.items[i] }
func (ss SelectionSet) MainIndex() int      { return ss.main }
func (ss SelectionSet) Main() Selection     { return ss.items[ss.main] }

// All returns a copy of the underlying selections.
func (ss SelectionSet) All() []Selection {
	out := make([]Selection, len(ss.items))
	copy(out, ss.items)
	return out
}

func (ss *SelectionSet) SetMain(i int) {
	if i >= 0 && i < len(ss.items) {
		ss.main = i
	}
}

// Map applies fn to each selection and normalizes the result, keeping the main
// selection as close as possible to its previous position.
func (ss SelectionSet) Map(fn func(Selection) Selection) SelectionSet {
	items := make([]Selection, len(ss.items))
	for i, s := range ss.items {
		items[i] = fn(s)
	}
	return FromRanges(items, ss.main)
}

// Collapse reduces each selection to its head (cursor).
func (ss SelectionSet) Collapse() SelectionSet {
	items := make([]Selection, len(ss.items))
	for i, s := range ss.items {
		items[i] = Selection{Anchor: s.Head, Head: s.Head}
	}
	return FromRanges(items, ss.main)
}

// Flip swaps the anchor and head of each selection.
func (ss SelectionSet) Flip() SelectionSet {
	items := make([]Selection, len(ss.items))
	for i, s := range ss.items {
		items[i] = Selection{Anchor: s.Head, Head: s.Anchor}
	}
	return FromRanges(items, ss.main)
}

// Translate maps byte offsets through a buffer edit transaction. Distinct
// collapsed cursors that land on the same offset are preserved so multi-cursor
// insertion still works after a change.
func (ss SelectionSet) Translate(edits []buffer.Edit) SelectionSet {
	items := make([]Selection, len(ss.items))
	for i, s := range ss.items {
		items[i] = Selection{Anchor: mapPos(s.Anchor, edits), Head: mapPos(s.Head, edits)}
	}
	norm, mainIdx := NormalizeKeepCollapsed(items, ss.main)
	return SelectionSet{items: norm, main: mainIdx}
}

func mapPos(pos int, edits []buffer.Edit) int {
	delta := 0
	for _, ed := range edits {
		if ed.End <= pos {
			delta += len(ed.Text) - (ed.End - ed.Start)
		} else if ed.Start < pos && pos <= ed.End {
			return ed.Start + delta
		} else {
			break
		}
	}
	return pos + delta
}

// SelectAll selects the entire buffer.
func SelectAll(b *buffer.Buffer) SelectionSet {
	return New(0, b.Len())
}

// SelectLines expands each selection to cover full lines.
func (ss SelectionSet) SelectLines(b *buffer.Buffer) SelectionSet {
	n := b.Len()
	return ss.Map(func(s Selection) Selection {
		start, end := s.Start(), s.End()
		if end > start && b.Len() > 0 && end == n {
			end--
		}
		l1, _ := b.LineCol(start)
		l2, _ := b.LineCol(end)
		a := b.LineStart(l1)
		e := b.LineEnd(l2)
		if l2+1 < b.LineCount() {
			e++ // include trailing newline
		}
		return Selection{Anchor: a, Head: e}
	})
}
