package editor

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
)

// ---------- T11: regex selection / replacement ----------

func (e *Editor) executeSelectRegex(pattern string) {
	e.mode = ModeNormal
	split := e.splitMode
	e.splitMode = false
	if pattern == "" {
		return
	}
	re, err := compileSearch(pattern)
	if err != nil {
		e.setError("invalid regex: " + err.Error())
		return
	}
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		e.setError("no selections")
		return
	}
	if split {
		e.splitSelectionsByRegex(re, sel)
		return
	}
	var items []selection.Selection
	for _, s := range sel {
		text := e.buf.Slice(s.Start(), s.End())
		for _, m := range re.FindAllStringIndex(text, -1) {
			start, end := s.Start()+m[0], s.Start()+m[1]
			if start == end {
				if end >= s.End() {
					continue
				}
				end++
			}
			items = append(items, selection.Selection{Anchor: start, Head: end})
		}
	}
	if len(items) == 0 {
		e.setError("no matches in selection")
		return
	}
	e.sels = selection.FromRanges(items, 0)
	e.syncDesiredCol()
	e.setMessage("selected " + itoaN(len(items)) + " match(es)")
}

func (e *Editor) executeReplaceRegex(replacement string) {
	e.mode = ModeNormal
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		e.setError("no selections to replace")
		return
	}
	edits := make([]buffer.Edit, len(sel))
	for i, s := range sel {
		edits[i] = buffer.Edit{Start: s.Start(), End: s.End(), Text: replacement}
	}
	e.applyEdits(edits, false)
	e.setMessage("replaced " + itoaN(len(sel)))
	e.lastEdit = func(ed *Editor) {
		next := ed.nonEmptySelections()
		more := make([]buffer.Edit, len(next))
		for i, s := range next {
			more[i] = buffer.Edit{Start: s.Start(), End: s.End(), Text: replacement}
		}
		ed.applyEdits(more, false)
	}
}

// ---------- T12: align selections ----------

func (e *Editor) alignSelections() {
	sel := e.nonEmptySelections()
	if len(sel) < 2 {
		return
	}
	type entry struct {
		sel selection.Selection
		col int
		pos int // alignment point: the start of the selection
	}
	items := make([]entry, 0, len(sel))
	target := 0
	for _, s := range sel {
		line, _ := e.buf.LineCol(s.Start())
		lineStart := e.buf.LineStart(line)
		col := utf8.RuneCountInString(e.buf.Slice(lineStart, s.Start()))
		items = append(items, entry{sel: s, col: col, pos: s.Start()})
		if col > target {
			target = col
		}
	}
	var edits []buffer.Edit
	for _, it := range items {
		if it.col == target {
			continue
		}
		if it.col < target {
			edits = append(edits, buffer.Edit{
				Start: it.pos, End: it.pos,
				Text: strings.Repeat(" ", target-it.col),
			})
			continue
		}
		need := it.col - target
		pos := it.pos
		removed := 0
		for pos > 0 && removed < need {
			r, sz := e.buf.RuneBefore(pos)
			if !unicode.IsSpace(r) || r == '\n' {
				break
			}
			pos -= sz
			removed++
		}
		if removed > 0 {
			edits = append(edits, buffer.Edit{Start: pos, End: it.pos})
		}
	}
	e.applyEdits(edits, false)
}

// ---------- T13: split selections at newlines ----------

func (e *Editor) splitSelectionsByNewline() {
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		return
	}
	var items []selection.Selection
	main := 0
	mainFound := false
	for i, s := range sel {
		first := len(items)
		for p := s.Start(); p < s.End(); {
			line, _ := e.buf.LineCol(p)
			lineStart := e.buf.LineStart(line)
			lineEnd := e.buf.LineEnd(line)
			content := max(p, lineStart)
			for content < lineEnd {
				r, sz := e.buf.RuneAt(content)
				if !unicode.IsSpace(r) {
					break
				}
				content += sz
			}
			end := minInt(s.End(), lineEnd)
			if content < end {
				items = append(items, selection.Selection{Anchor: content, Head: end})
			}
			if lineEnd+1 < s.End() {
				p = lineEnd + 1
			} else {
				p = s.End()
			}
		}
		if i == e.sels.MainIndex() && len(items) > first {
			main = first
			mainFound = true
		}
	}
	if len(items) == 0 {
		return
	}
	if !mainFound {
		main = 0
	}
	e.sels = selection.FromRanges(items, main)
	e.syncDesiredCol()
}

// ---------- T14: duplicate to a suitable line / drop main ----------

func (e *Editor) copyToSuitableLine(dir, n int) {
	if n < 1 {
		n = 1
	}
	line, col := e.buf.LineCol(e.sels.Main().Head)
	items := e.sels.All()
	main := e.sels.MainIndex()
	added := 0
	for k := 0; k < n; k++ {
		target := line + dir*(k+1)
		if target < 0 || target >= e.buf.LineCount() {
			break
		}
		lineStart := e.buf.LineStart(target)
		lineEnd := e.buf.LineEnd(target)
		if col > utf8.RuneCountInString(e.buf.Slice(lineStart, lineEnd)) {
			continue
		}
		pos := e.buf.Pos(target, col)
		items = append(items, selection.Selection{Anchor: pos, Head: pos})
		main = len(items) - 1
		added++
	}
	if added == 0 {
		e.setError("no suitable line")
		return
	}
	e.sels = selection.FromRanges(items, main)
	e.syncDesiredCol()
}

func (e *Editor) removeMainSelection() {
	if e.sels.Len() <= 1 {
		return
	}
	items := e.sels.All()
	main := e.sels.MainIndex()
	items = append(items[:main], items[main+1:]...)
	if main >= len(items) {
		main = len(items) - 1
	}
	e.sels = selection.FromRanges(items, main)
	e.syncDesiredCol()
}

// ---------- T15: repeat last find ----------

func (e *Editor) repeatLastFind() {
	if e.lastFind == nil {
		e.setError("no last find")
		return
	}
	e.sels = e.sels.Extend(e.buf, e.lastFind)
	e.syncDesiredCol()
}

// ---------- T16: rotate main selection / contents ----------

func (e *Editor) rotateMainSelection(dir int) {
	n := e.sels.Len()
	if n < 2 {
		return
	}
	e.sels.SetMain((e.sels.MainIndex() + dir + n) % n)
	e.syncDesiredCol()
}

func (e *Editor) rotateSelectionContents(dir int) {
	sel := e.nonEmptySelections()
	if len(sel) < 2 {
		return
	}
	texts := make([]string, len(sel))
	for i, s := range sel {
		texts[i] = e.buf.Slice(s.Start(), s.End())
	}
	edits := make([]buffer.Edit, len(sel))
	for i, s := range sel {
		src := (i - dir + len(sel)) % len(sel)
		edits[i] = buffer.Edit{Start: s.Start(), End: s.End(), Text: texts[src]}
	}
	e.applyEdits(edits, false)
}

// ---------- T17: case conversion ----------

func toggleRuneCase(r rune) rune {
	if unicode.IsUpper(r) {
		return unicode.ToLower(r)
	}
	if unicode.IsLower(r) {
		return unicode.ToUpper(r)
	}
	return r
}

func (e *Editor) convertSelectionCase(convert func(rune) rune) {
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		return
	}
	edits := make([]buffer.Edit, len(sel))
	for i, s := range sel {
		edits[i] = buffer.Edit{
			Start: s.Start(), End: s.End(),
			Text: strings.Map(convert, e.buf.Slice(s.Start(), s.End())),
		}
	}
	e.applyEdits(edits, false)
}

// ---------- T18: split selections at regex matches ----------

func (e *Editor) splitSelectionsByRegex(re *regexp.Regexp, sel []selection.Selection) {
	var items []selection.Selection
	addSegment := func(from, to int) {
		for from < to {
			r, sz := e.buf.RuneAt(from)
			if !unicode.IsSpace(r) || r == '\n' {
				break
			}
			from += sz
		}
		if from < to {
			items = append(items, selection.Selection{Anchor: from, Head: to})
		}
	}
	for _, s := range sel {
		text := e.buf.Slice(s.Start(), s.End())
		start := s.Start()
		for _, m := range re.FindAllStringIndex(text, -1) {
			from, to := s.Start()+m[0], s.Start()+m[1]
			if to <= from || to <= start {
				continue
			}
			if from > start {
				addSegment(start, from)
			}
			start = to
		}
		if start < s.End() {
			addSegment(start, s.End())
		}
	}
	if len(items) == 0 {
		e.setError("no split points")
		return
	}
	e.sels = selection.FromRanges(items, 0)
	e.syncDesiredCol()
}
