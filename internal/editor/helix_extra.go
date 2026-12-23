package editor

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
)

// ---------- View alignment ----------

func (e *Editor) alignViewCenter() { e.alignViewTo(2) }
func (e *Editor) alignViewTop()    { e.alignViewTo(0) }
func (e *Editor) alignViewBottom() { e.alignViewTo(1) }

func (e *Editor) alignViewTo(mode int) {
	line, _ := e.buf.LineCol(e.sels.Main().Head)
	h := visibleHeight(e.size)
	switch mode {
	case 0:
		e.scroll = line
	case 1:
		e.scroll = line - h + 1
	default:
		e.scroll = line - h/2
	}
	if e.scroll < 0 {
		e.scroll = 0
	}
}

func (e *Editor) alignViewMiddle() {}

func (e *Editor) pageUp() {
	e.applyMotion(selection.LineUp(e.desiredCol), visibleHeight(e.size), false)
}

func (e *Editor) pageDown() {
	e.applyMotion(selection.LineDown(e.desiredCol), visibleHeight(e.size), false)
}

// ---------- Goto helpers ----------

// gotoLine uses the numeric prefix (if any) as a 1-based target line; without
// a count it behaves like goto_file_end, preserving kz's existing G behavior.
func (e *Editor) gotoLine() {
	n := e.lastCount
	if n <= 0 {
		e.gotoFileEnd()
		return
	}
	if n > e.buf.LineCount() {
		n = e.buf.LineCount()
	}
	line := n - 1
	if line < 0 {
		line = 0
	}
	e.pushJump(e.sels.Main().Head)
	e.sels = selection.New(e.buf.LineStart(line), e.buf.LineStart(line))
	e.syncDesiredCol()
}

func (e *Editor) gotoColumn() {
	line, _ := e.buf.LineCol(e.sels.Main().Head)
	col := e.lastCount
	if col <= 0 {
		e.setError("goto_column needs a count (e.g. 5g|)")
		return
	}
	e.pushJump(e.sels.Main().Head)
	pos := e.buf.Pos(line, col-1)
	e.sels = selection.New(pos, pos)
	e.syncDesiredCol()
}

func (e *Editor) gotoFirstNonWhitespace() {
	e.pushJump(e.sels.Main().Head)
	e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
		line, _ := e.buf.LineCol(s.Head)
		pos := lineIndentEnd(e.buf, line)
		return selection.Selection{Anchor: pos, Head: pos}
	})
	e.syncDesiredCol()
}

func (e *Editor) gotoLastLine() { e.gotoFileEnd() }

// ---------- Selection operations ----------

func (e *Editor) keepPrimarySelection() {
	main := e.sels.Main()
	e.sels = selection.FromRanges([]selection.Selection{main}, 0)
	e.syncDesiredCol()
}

func (e *Editor) trimSelections() {
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		if s.Empty() {
			continue
		}
		start, end := s.Start(), min(s.End(), e.buf.Len())
		p := start
		for p < end {
			r, sz := e.buf.RuneAt(p)
			if !unicode.IsSpace(r) {
				break
			}
			p += sz
		}
		q := end
		for q > p {
			r, sz := e.buf.RuneBefore(q)
			if !unicode.IsSpace(r) {
				break
			}
			q -= sz
		}
		if p > start {
			edits = append(edits, buffer.Edit{Start: start, End: p})
		}
		if q < end {
			edits = append(edits, buffer.Edit{Start: q, End: end})
		}
	}
	if len(edits) == 0 {
		return
	}
	// Drop overlapping deletions (selections are disjoint, but all-whitespace
	// selections can produce two identical edits).
	var clean []buffer.Edit
	for _, ed := range edits {
		if len(clean) > 0 && ed.Start < clean[len(clean)-1].End {
			continue
		}
		clean = append(clean, ed)
	}
	e.applyEdits(clean, false)
}

func (e *Editor) extendLineBounds() {
	e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
		start, end := s.Start(), s.End()
		if start == end {
			line, _ := e.buf.LineCol(s.Head)
			a, z := e.buf.LineStart(line), e.buf.LineEnd(line)
			if line+1 < e.buf.LineCount() {
				z++
			}
			return selection.Selection{Anchor: a, Head: z}
		}
		l1, _ := e.buf.LineCol(start)
		l2, _ := e.buf.LineCol(min(end, e.buf.Len()))
		a, z := e.buf.LineStart(l1), e.buf.LineEnd(l2)
		if l2+1 < e.buf.LineCount() {
			z++
		}
		return selection.Selection{Anchor: a, Head: z}
	})
	e.syncDesiredCol()
}

func (e *Editor) shrinkLineBounds() {
	e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
		start, end := s.Start(), s.End()
		l1, _ := e.buf.LineCol(start)
		l2, _ := e.buf.LineCol(min(end, e.buf.Len()))
		a, z := e.buf.LineStart(l1), e.buf.LineEnd(l2)
		if z < a {
			z = a
		}
		return selection.Selection{Anchor: a, Head: z}
	})
	e.syncDesiredCol()
}

func (e *Editor) joinSelectionsSpace() {
	lines := e.selectedLines()
	if len(lines) < 2 {
		e.setError("select multiple lines to join")
		return
	}
	lo, hi := lines[0], lines[len(lines)-1]
	parts := make([]string, 0, hi-lo+1)
	for l := lo; l <= hi; l++ {
		parts = append(parts, strings.TrimRight(e.buf.LineContent(l), " \t"))
	}
	base := e.buf.LineStart(lo)
	text := strings.Join(parts, " ")
	e.applyEdits([]buffer.Edit{{Start: base, End: e.buf.LineEnd(hi), Text: text}}, false)
	// Select each inserted space between the joined parts.
	var items []selection.Selection
	bytePos := 0
	for i, part := range parts {
		bytePos += len(part)
		if i < len(parts)-1 {
			items = append(items, selection.Selection{Anchor: base + bytePos, Head: base + bytePos + 1})
			bytePos++
		}
	}
	if len(items) > 0 {
		e.sels = selection.FromRanges(items, 0)
		e.syncDesiredCol()
	}
}

// selectSearchWord wraps the selection/word under cursor in word boundaries
// and selects every match (Helix search_selection_detect_word_boundaries).
func (e *Editor) selectSearchWord() {
	main := e.sels.Main()
	needle := e.buf.Slice(main.Start(), main.End())
	if needle == "" {
		start, end := e.buf.WordBounds(main.Head, false)
		needle = e.buf.Slice(start, end)
	}
	if needle == "" {
		e.setError("nothing to select")
		return
	}
	pattern := `\b` + regexp.QuoteMeta(needle) + `\b`
	e.search = pattern
	e.searchDir = 1
	matches := e.findMatches(pattern)
	if len(matches) == 0 {
		e.setError("no matches")
		return
	}
	items := make([]selection.Selection, 0, len(matches))
	for _, m := range matches {
		items = append(items, selection.Selection{Anchor: m[0], Head: m[1]})
	}
	e.sels = selection.FromRanges(items, 0)
	e.syncDesiredCol()
}

// ---------- Shell keep pipe ----------

func (e *Editor) shellKeepPipePrompt() { e.startPrompt('K') }

func (e *Editor) keepShellSelections(command string) {
	if strings.TrimSpace(command) == "" {
		return
	}
	var items []selection.Selection
	for _, s := range e.nonEmptySelections() {
		input := e.buf.Slice(s.Start(), s.End())
		if _, err := runShellCommand(command, input); err == nil {
			items = append(items, s)
		}
	}
	if len(items) == 0 {
		e.setMessage("no selections kept")
		e.sels = selection.FromRanges(nil, 0)
		return
	}
	e.sels = selection.FromRanges(items, 0)
	e.syncDesiredCol()
	e.setMessage("kept " + strconv.Itoa(len(items)) + " selection(s)")
}

func (e *Editor) shellPipeToPrompt() { e.startPrompt('T') }

// ---------- Prompt editing / history ----------

func (e *Editor) deleteWordBefore() string {
	s := e.cmdline
	i := len(s)
	for i > 0 {
		r, sz := utf8.DecodeLastRuneInString(s[:i])
		if !unicode.IsSpace(r) {
			break
		}
		i -= sz
	}
	for i > 0 {
		r, sz := utf8.DecodeLastRuneInString(s[:i])
		if unicode.IsSpace(r) {
			break
		}
		i -= sz
	}
	return s[:i]
}

func (e *Editor) deleteWordAfter(s string) string {
	i := 0
	for i < len(s) {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsSpace(r) {
			break
		}
		i += sz
	}
	for i < len(s) {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if unicode.IsSpace(r) {
			break
		}
		i += sz
	}
	return s[i:]
}

func (e *Editor) trimAfterLastSpace(s string) string {
	if i := strings.LastIndexByte(strings.TrimRight(s, " "), ' '); i >= 0 {
		return s[:i+1]
	}
	return ""
}

func (e *Editor) trimAtFirstSpace(s string) string {
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i+1]
	}
	return s
}

func (e *Editor) pushHistory(kind byte, line string) {
	if e.promptHist == nil {
		e.promptHist = map[byte][]string{}
	}
	h := e.promptHist[kind]
	if len(h) > 0 && h[len(h)-1] == line {
		e.promptHistIdx = len(h) - 1
		return
	}
	h = append(h, line)
	if len(h) > 100 {
		h = h[len(h)-100:]
	}
	e.promptHist[kind] = h
	e.promptHistIdx = len(h) - 1
}

func (e *Editor) historyPrev() {
	h := e.promptHist[e.cmdKind]
	if len(h) == 0 {
		return
	}
	if e.promptHistIdx < 0 {
		e.promptHistIdx = len(h)
	}
	if e.promptHistIdx > 0 {
		e.promptHistIdx--
	}
	e.cmdline = h[e.promptHistIdx]
	e.updateCommandCandidates()
}

func (e *Editor) historyNext() {
	h := e.promptHist[e.cmdKind]
	if len(h) == 0 || e.promptHistIdx < 0 {
		return
	}
	e.promptHistIdx++
	if e.promptHistIdx >= len(h) {
		e.promptHistIdx = -1
		e.cmdline = ""
	} else {
		e.cmdline = h[e.promptHistIdx]
	}
	e.updateCommandCandidates()
}

// ---------- Insert-mode word / line kills ----------

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func (e *Editor) deleteWordBackward() {
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		p := s.Head
		for p > 0 {
			r, sz := e.buf.RuneBefore(p)
			if !unicode.IsSpace(r) {
				break
			}
			p -= sz
		}
		for p > 0 {
			r, sz := e.buf.RuneBefore(p)
			if !isWordRune(r) && !unicode.IsSpace(r) {
				p -= sz
				break
			}
			if unicode.IsSpace(r) {
				break
			}
			p -= sz
		}
		if p < s.Head {
			edits = append(edits, buffer.Edit{Start: p, End: s.Head})
		}
	}
	e.applyEdits(edits, false)
	e.syncDesiredCol()
}

func (e *Editor) deleteWordForward() {
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		p := s.Head
		for p < e.buf.Len() {
			r, sz := e.buf.RuneAt(p)
			if !unicode.IsSpace(r) {
				break
			}
			p += sz
		}
		for p < e.buf.Len() {
			r, sz := e.buf.RuneAt(p)
			if unicode.IsSpace(r) {
				break
			}
			if !isWordRune(r) {
				p += sz
				break
			}
			p += sz
		}
		if p > s.Head {
			edits = append(edits, buffer.Edit{Start: s.Head, End: p})
		}
	}
	e.applyEdits(edits, false)
	e.syncDesiredCol()
}

func (e *Editor) killToLineStart() {
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		line, _ := e.buf.LineCol(s.Head)
		start := e.buf.LineStart(line)
		if start < s.Head {
			edits = append(edits, buffer.Edit{Start: start, End: s.Head})
		}
	}
	e.applyEdits(edits, false)
	e.syncDesiredCol()
}

func (e *Editor) killToLineEnd() {
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		line, _ := e.buf.LineCol(s.Head)
		end := e.buf.LineEnd(line)
		if end > s.Head {
			edits = append(edits, buffer.Edit{Start: s.Head, End: end})
		}
	}
	e.applyEdits(edits, false)
	e.syncDesiredCol()
}

func (e *Editor) commitUndoCheckpoint() { e.buf.BreakUndo() }

// ---------- Text object / surround prompt commands ----------

func (e *Editor) textObjectPrompt(around bool) {
	if around {
		e.startCommandWith("select-textobject-around ")
	} else {
		e.startCommandWith("select-textobject-inner ")
	}
}

func (e *Editor) surroundPrompt(kind string) {
	switch kind {
	case "add":
		e.startCommandWith("surround-add ")
	case "delete":
		e.startCommandWith("surround-delete ")
	case "replace":
		e.startCommandWith("surround-replace ")
	}
}
