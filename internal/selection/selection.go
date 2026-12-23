// Package selection implements Helix/Kakoune-style selections: an ordered set
// of disjoint anchor/head ranges that all motions and editing commands operate on.
package selection

import (
	"regexp"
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

// Normalize sorts and merges overlapping selections while tracking which
// merged selection contains the original main selection.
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
	// Remember whether each merged group contains the original main selection.
	type group struct {
		sel     Selection
		hasMain bool
	}
	groups := make([]group, len(items))
	for i, s := range items {
		groups[i] = group{sel: s, hasMain: i == main}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i].sel, groups[j].sel
		if a.Start() != b.Start() {
			return a.Start() < b.Start()
		}
		return a.End() < b.End()
	})

	out := []Selection{}
	var hasMain []bool
	for _, g := range groups {
		s := g.sel
		if len(out) > 0 {
			last := out[len(out)-1]
			overlap := s.Start() < last.End() ||
				(!keepCollapsed && s.Start() == last.End() && s.Empty() && last.Empty())
			if overlap {
				if s.End() > last.End() {
					last.Head = s.End() // s is forward from Start
				}
				out[len(out)-1] = last
				hasMain[len(hasMain)-1] = hasMain[len(hasMain)-1] || g.hasMain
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
		hasMain = append(hasMain, g.hasMain)
	}
	mainIdx := 0
	for i, ok := range hasMain {
		if ok {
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

// EnsureForward makes every selection forward (Anchor <= Head).
func (ss SelectionSet) EnsureForward() SelectionSet {
	items := make([]Selection, len(ss.items))
	for i, s := range ss.items {
		if s.Dir() < 0 {
			items[i] = Selection{Anchor: s.Start(), Head: s.End()}
		} else {
			items[i] = s
		}
	}
	return FromRanges(items, ss.main)
}

// KeepMatching retains only selections whose text matches re.
func (ss SelectionSet) KeepMatching(b *buffer.Buffer, re *regexp.Regexp) SelectionSet {
	return ss.filterMatching(b, re, true)
}

// RemoveMatching drops selections whose text matches re.
func (ss SelectionSet) RemoveMatching(b *buffer.Buffer, re *regexp.Regexp) SelectionSet {
	return ss.filterMatching(b, re, false)
}

func (ss SelectionSet) filterMatching(b *buffer.Buffer, re *regexp.Regexp, keep bool) SelectionSet {
	var items []Selection
	var origIdx []int
	for i, s := range ss.items {
		if re.MatchString(b.Slice(s.Start(), s.End())) == keep {
			items = append(items, s)
			origIdx = append(origIdx, i)
		}
	}
	if len(items) == 0 {
		return FromRanges(nil, 0)
	}
	main := 0
	for j, orig := range origIdx {
		if orig >= ss.main {
			main = j
			break
		}
	}
	return FromRanges(items, main)
}

// Merge combines overlapping or touching selections into forward ranges.
func (ss SelectionSet) Merge() SelectionSet { return ss.merge(nil) }

// MergeConsecutive merges overlapping/touching selections and selections
// separated only by horizontal whitespace on the same line.
func (ss SelectionSet) MergeConsecutive(b *buffer.Buffer) SelectionSet { return ss.merge(b) }

func (ss SelectionSet) merge(b *buffer.Buffer) SelectionSet {
	items := ss.All()
	if len(items) <= 1 {
		return ss.EnsureForward()
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Start() != items[j].Start() {
			return items[i].Start() < items[j].Start()
		}
		return items[i].End() < items[j].End()
	})
	mainPos := ss.Main().Start()
	out := []Selection{{Anchor: items[0].Start(), Head: items[0].End()}}
	for _, s := range items[1:] {
		last := out[len(out)-1]
		join := s.Start() <= last.End()
		if b != nil && !join {
			l1, _ := b.LineCol(last.End())
			l2, _ := b.LineCol(s.Start())
			if l1 == l2 {
				gap := b.Slice(last.End(), s.Start())
				join = true
				for _, r := range gap {
					if r != ' ' && r != '\t' {
						join = false
						break
					}
				}
			}
		}
		if join {
			if s.End() > last.End() {
				last.Head = s.End()
			}
			out[len(out)-1] = last
			continue
		}
		out = append(out, Selection{Anchor: s.Start(), Head: s.End()})
	}
	// Keep the main selection pointing at the group containing the old main.
	main := len(out) - 1
	for i, s := range out {
		if s.Start() <= mainPos && mainPos <= s.End() {
			main = i
			break
		}
		if s.Start() > mainPos {
			main = i
			break
		}
	}
	return FromRanges(out, main)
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
