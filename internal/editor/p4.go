package editor

import (
	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
)

// ---------- T26: Ctrl-c — comment / uncomment ----------

func (e *Editor) toggleComments() {
	lines := e.selectedLines()
	if len(lines) == 0 {
		return
	}
	allCommented := true
	for _, l := range lines {
		if !lineIsCommented(e.buf, l) {
			allCommented = false
			break
		}
	}
	var edits []buffer.Edit
	for _, l := range lines {
		start := e.buf.LineStart(l)
		end := e.buf.LineEnd(l)
		p := start
		for p < end {
			r, sz := e.buf.RuneAt(p)
			if r != ' ' && r != '\t' {
				break
			}
			p += sz
		}
		if allCommented {
			if p >= end {
				continue
			}
			r, sz := e.buf.RuneAt(p)
			if r != '#' {
				continue
			}
			q := p + sz
			if next, nsz := e.buf.RuneAt(q); next == ' ' && nsz > 0 {
				q += nsz
			}
			// Remove only the comment prefix, preserving indentation.
			edits = append(edits, buffer.Edit{Start: p, End: q})
			continue
		}
		if p < end {
			r, sz := e.buf.RuneAt(p)
			if r == '#' {
				continue // already commented: leave it alone
			}
			_ = sz
		}
		edits = append(edits, buffer.Edit{Start: p, End: p, Text: "# "})
	}
	e.applyEdits(edits, false)
}

func lineIsCommented(b *buffer.Buffer, line int) bool {
	start, end := b.LineStart(line), b.LineEnd(line)
	p := start
	for p < end {
		r, sz := b.RuneAt(p)
		if r != ' ' && r != '\t' {
			return r == '#'
		}
		p += sz
	}
	return false // blank lines are not considered commented
}

// ---------- T27: match mode jump ----------

func (e *Editor) jumpToMatch() {
	pos := e.sels.Main().Head
	a, z, o, c, ok := selection.MatchPair(e.buf, pos)
	if !ok {
		e.setError("no matching delimiter")
		return
	}
	at, _ := e.buf.RuneAt(pos)
	target := z
	if at == o {
		target = z
	} else {
		target = a
	}
	_ = c
	e.pushJump(pos)
	e.sels = selection.New(target, target)
	e.syncDesiredCol()
}

// ---------- T29: surround add / delete / replace ----------

func (e *Editor) surroundAdd(r rune) {
	open, close, ok := selection.DelimiterPair(r)
	if !ok {
		e.setError("unknown delimiter: " + string(r))
		return
	}
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		e.setError("empty selection")
		return
	}
	var edits []buffer.Edit
	for _, s := range sel {
		edits = append(edits,
			buffer.Edit{Start: s.Start(), End: s.Start(), Text: string(open)},
			buffer.Edit{Start: s.End(), End: s.End(), Text: string(close)},
		)
	}
	e.applyEdits(edits, false)
}

func (e *Editor) pairAtCursor(r rune) (int, int, rune, rune, bool) {
	open, close, ok := selection.DelimiterPair(r)
	if !ok {
		return 0, 0, 0, 0, false
	}
	a, z, found := selection.FindPair(e.buf, e.sels.Main().Head, open, close)
	if !found {
		return 0, 0, 0, 0, false
	}
	return a, z, open, close, true
}

func (e *Editor) surroundDelete(r rune) {
	a, z, _, _, ok := e.pairAtCursor(r)
	if !ok {
		e.setError("no surrounding pair")
		return
	}
	_, closeSize := e.buf.RuneAt(z)
	e.applyEdits([]buffer.Edit{
		{Start: a, End: a + 1},
		{Start: z, End: z + closeSize},
	}, false)
}

func (e *Editor) surroundReplace(oldRune, newRune rune) {
	a, z, _, _, ok := e.pairAtCursor(oldRune)
	if !ok {
		e.setError("no surrounding pair")
		return
	}
	newOpen, newClose, ok := selection.DelimiterPair(newRune)
	if !ok {
		e.setError("unknown delimiter: " + string(newRune))
		return
	}
	_, closeSize := e.buf.RuneAt(z)
	e.applyEdits([]buffer.Edit{
		{Start: a, End: a + 1, Text: string(newOpen)},
		{Start: z, End: z + closeSize, Text: string(newClose)},
	}, false)
}
