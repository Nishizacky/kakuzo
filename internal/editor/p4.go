package editor

import (
	"unicode"

	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
)

// ---------- T26: Ctrl-c — comment / uncomment ----------

// lineIndentEnd returns the byte offset of the first non-whitespace rune on
// line, or the line end for blank lines.
func lineIndentEnd(b *buffer.Buffer, line int) int {
	pos, end := b.LineStart(line), b.LineEnd(line)
	for pos < end {
		r, sz := b.RuneAt(pos)
		if !unicode.IsSpace(r) {
			break
		}
		pos += sz
	}
	return pos
}

// ---------- T27: match mode jump ----------

func (e *Editor) jumpToMatch() {
	pos := e.sels.Main().Head
	a, z, o, _, ok := selection.MatchPair(e.buf, pos)
	if !ok {
		e.setError("no matching delimiter")
		return
	}
	at, _ := e.buf.RuneAt(pos)
	target := a
	if at == o {
		target = z
	}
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

// pairAtCursor finds the delimiter pair surrounding the main cursor.
func (e *Editor) pairAtCursor(r rune) (int, int, bool) {
	open, close, ok := selection.DelimiterPair(r)
	if !ok {
		return 0, 0, false
	}
	return selection.FindPair(e.buf, e.sels.Main().Head, open, close)
}

func (e *Editor) surroundDelete(r rune) {
	a, z, ok := e.pairAtCursor(r)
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
	a, z, ok := e.pairAtCursor(oldRune)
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
