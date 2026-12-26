package editor

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"kz/internal/buffer"
	"kz/internal/selection"
)

func (e *Editor) nonEmptySelections() []selection.Selection {
	out := make([]selection.Selection, 0, e.sels.Len())
	for _, s := range e.sels.All() {
		if !s.Empty() {
			out = append(out, s)
		}
	}
	return out
}

// editableSelections expands collapsed cursors to the single rune under the
// head, so `d` on an empty selection deletes the character under the cursor.
func (e *Editor) editableSelections() []selection.Selection {
	out := make([]selection.Selection, 0, e.sels.Len())
	for _, s := range e.sels.All() {
		if !s.Empty() {
			out = append(out, s)
			continue
		}
		if s.Head < 0 || s.Head >= e.buf.Len() {
			continue // EOF: nothing to delete
		}
		_, sz := e.buf.RuneAt(s.Head)
		if sz == 0 {
			continue
		}
		out = append(out, selection.Selection{Anchor: s.Head, Head: s.Head + sz})
	}
	return out
}

func (e *Editor) deleteSelections() bool { return e.deleteSelectionsYank(true) }

func (e *Editor) deleteSelectionsYank(yank bool) bool {
	sel := e.editableSelections()
	if len(sel) == 0 {
		return false
	}
	edits := make([]buffer.Edit, len(sel))
	texts := make([]string, len(sel))
	for i, s := range sel {
		edits[i] = buffer.Edit{Start: s.Start(), End: s.End()}
		texts[i] = e.buf.Slice(s.Start(), s.End())
	}
	if yank {
		e.setRegisterValues(e.takeRegister(), texts)
	} else {
		e.clearRegister()
	}
	e.applyEdits(edits, false)
	return true
}

func (e *Editor) yankSelections() {
	sel := e.sels.All()
	yanks := make([]string, len(sel))
	for i, s := range sel {
		yanks[i] = e.buf.Slice(s.Start(), s.End())
	}
	e.mutated = true
	reg := e.takeRegister()
	e.setRegisterValues(reg, yanks)
	e.sels = e.sels.Collapse()
	e.setMessage("yanked " + strconv.Itoa(len(sel)) + " selection(s) into " + string(reg))
}

func (e *Editor) changeSelections() { e.changeSelectionsYank(true) }

func (e *Editor) changeSelectionsYank(yank bool) {
	if !e.deleteSelectionsYank(yank) {
		return
	}
	e.mode = ModeInsert
	e.completions = nil
}

// insertAtSelections enters insert mode with one cursor at each selection's
// start (Helix `i`) or end (`a`).
func (e *Editor) insertAtSelections(atEnd bool) {
	items := make([]selection.Selection, 0, e.sels.Len())
	for _, s := range e.sels.All() {
		pos := s.Start()
		if atEnd {
			pos = s.End()
		}
		items = append(items, selection.Selection{Anchor: pos, Head: pos})
	}
	e.sels = selection.FromRangesKeepCollapsed(items, e.sels.MainIndex())
	e.syncDesiredCol()
	e.mode = ModeInsert
	e.completions = nil
}

func (e *Editor) pasteSelections(after bool) {
	reg := e.takeRegister()
	yanks := e.registerValues(reg)
	if len(yanks) == 0 {
		e.setError("nothing yanked")
		return
	}
	sel := e.sels.All()
	edits := make([]buffer.Edit, len(sel))
	for i, s := range sel {
		pos := s.Start()
		if after {
			pos = s.End()
		}
		edits[i] = buffer.Edit{Start: pos, End: pos, Text: yanks[i%len(yanks)]}
	}
	e.applyEdits(edits, false)
	e.setMessage("pasted")
	e.lastEdit = func(ed *Editor) {
		ed.register = reg
		ed.pasteSelections(after)
	}
}

func (e *Editor) copyYanksToClipboard() {
	reg := e.takeRegister()
	yanks := e.registerValues(reg)
	if len(yanks) == 0 {
		e.setError("nothing yanked")
		return
	}
	if err := clipboardCopy(strings.Join(yanks, "\n")); err != nil {
		e.setError("clipboard: " + err.Error())
		return
	}
	e.setMessage("copied to clipboard")
}

func (e *Editor) pasteFromClipboard() {
	text, err := clipboardPaste()
	if err != nil {
		e.setError("clipboard: " + err.Error())
		return
	}
	if text == "" {
		e.setError("clipboard empty")
		return
	}
	edits := make([]buffer.Edit, 0, e.sels.Len())
	for _, s := range e.sels.All() {
		edits = append(edits, buffer.Edit{Start: s.Head, End: s.Head, Text: text})
	}
	e.applyEdits(edits, false)
	e.setMessage("pasted from clipboard")
}

func (e *Editor) replaceSelections(r rune) {
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		return
	}
	edits := make([]buffer.Edit, len(sel))
	for i, s := range sel {
		edits[i] = buffer.Edit{Start: s.Start(), End: s.End(), Text: string(r)}
	}
	e.applyEdits(edits, false)
	e.setMessage("replaced " + strconv.Itoa(len(sel)))
}

// splitSelections splits every non-empty selection into per-character selections.
func (e *Editor) splitSelections() {
	var items []selection.Selection
	main := 0
	mainFound := false
	for i, s := range e.sels.All() {
		if s.Empty() {
			if i == e.sels.MainIndex() {
				main = len(items)
				mainFound = true
			}
			items = append(items, s)
			continue
		}
		if i == e.sels.MainIndex() {
			main = len(items)
			mainFound = true
		}
		for p := s.Start(); p < s.End(); {
			_, sz := e.buf.RuneAt(p)
			if sz == 0 {
				break
			}
			items = append(items, selection.Selection{Anchor: p, Head: p + sz})
			p += sz
		}
	}
	if !mainFound {
		main = 0
	}
	e.sels = selection.FromRanges(items, main)
}

// copyToNextMatch adds a selection for the next occurrence of the main selection.
func (e *Editor) copyToNextMatch() {
	main := e.sels.Main()
	needle := e.buf.Slice(main.Start(), main.End())
	if needle == "" {
		start, end := e.buf.WordBounds(main.Head, false)
		needle = e.buf.Slice(start, end)
		if needle == "" {
			return
		}
	}
	data := e.buf.String()
	from := main.End()
	idx := strings.Index(data[min(from, len(data)):], needle)
	if idx < 0 {
		idx = strings.Index(data, needle)
	}
	if idx < 0 {
		e.setError("no next match")
		return
	}
	if idx < main.End() {
		idx += main.End()
	}
	items := append(e.sels.All(), selection.Selection{Anchor: idx, Head: idx + len(needle)})
	e.sels = selection.FromRanges(items, len(items)-1)
	e.syncDesiredCol()
}

// fullLineSelected reports whether s covers exactly one or more whole lines.
func (e *Editor) fullLineSelected(s selection.Selection) bool {
	if s.Empty() {
		return false
	}
	l1, _ := e.buf.LineCol(s.Start())
	l2, _ := e.buf.LineCol(min(s.End(), e.buf.Len()))
	start := e.buf.LineStart(l1)
	end := e.buf.LineEnd(l2)
	if l2+1 < e.buf.LineCount() {
		end++
	}
	return s.Start() == start && s.End() == end
}

// selectLines implements x/X: x extends an existing whole-line selection to
// the next line (n lines with a count); X keeps only the current line.
func (e *Editor) selectLines(onlyCurrent bool, n int) {
	if n < 1 {
		n = 1
	}
	items := make([]selection.Selection, 0, e.sels.Len())
	for _, s := range e.sels.All() {
		l1, _ := e.buf.LineCol(s.Start())
		if onlyCurrent && e.buf.LineContent(l1) == "" {
			items = append(items, s) // empty line: X does nothing
			continue
		}
		l2 := l1
		if !onlyCurrent {
			if e.fullLineSelected(s) {
				l2 = l1 + n
			} else {
				l2 = l1 + n - 1
			}
		}
		if l2 >= e.buf.LineCount() {
			l2 = e.buf.LineCount() - 1
		}
		start := e.buf.LineStart(l1)
		end := e.buf.LineEnd(l2)
		if l2+1 < e.buf.LineCount() {
			end++
		}
		items = append(items, selection.Selection{Anchor: start, Head: end})
	}
	e.sels = selection.FromRanges(items, e.sels.MainIndex())
	e.syncDesiredCol()
}

// selectMatchesAndSearch copies the main selection into the search register
// and selects all literal matches (Helix `*`).
func (e *Editor) selectMatchesAndSearch() {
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
	e.search = needle
	e.searchDir = 1
	e.selectAllMatches(needle)
}

func (e *Editor) selectAllMatches(needle string) {
	if needle == "" {
		return
	}
	e.sels = selection.SelectMatches(e.buf, needle)
	if e.sels.Len() == 1 && e.sels.Main().Empty() {
		e.setError("no matches")
	}
}

// compileSearch compiles pattern as a regular expression, falling back to a
// literal search when the pattern is not valid regexp.
func compileSearch(pattern string) *regexp.Regexp {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return regexp.MustCompile(regexp.QuoteMeta(pattern))
	}
	return re
}

func (e *Editor) findMatches(pattern string) [][2]int {
	re := compileSearch(pattern)
	data := e.buf.String()
	locs := re.FindAllStringIndex(data, -1)
	out := make([][2]int, 0, len(locs))
	for _, m := range locs {
		if m[0] == m[1] {
			// Avoid zero-length matches producing empty selections.
			if m[0] < len(data) {
				out = append(out, [2]int{m[0], m[0] + 1})
			}
			continue
		}
		out = append(out, [2]int{m[0], m[1]})
	}
	return out
}

func (e *Editor) executeSearch(pattern string) {
	e.mode = ModeNormal
	if pattern == "" {
		return
	}
	e.search = pattern
	matches := e.findMatches(pattern)
	if len(matches) == 0 {
		e.setError("no matches for " + pattern)
		return
	}
	head := e.sels.Main().Head
	if e.searchDir < 0 {
		for i := len(matches) - 1; i >= 0; i-- {
			if matches[i][0] < head {
				e.setSearchSelection(matches[i])
				return
			}
		}
		e.setSearchSelection(matches[len(matches)-1])
		return
	}
	for _, m := range matches {
		if m[0] > head {
			e.setSearchSelection(m)
			return
		}
	}
	e.setSearchSelection(matches[0])
}

func (e *Editor) setSearchSelection(m [2]int) {
	e.pushJump(e.sels.Main().Head)
	e.sels = selection.New(m[0], m[1])
	e.syncDesiredCol()
}

// nextMatch uses the search register (falling back to the main selection) and
// returns the next match in the given direction.
func (e *Editor) nextMatch(dir int) ([2]int, bool) {
	pattern := e.search
	if pattern == "" {
		main := e.sels.Main()
		needle := e.buf.Slice(main.Start(), main.End())
		if needle == "" {
			start, end := e.buf.WordBounds(main.Head, false)
			needle = e.buf.Slice(start, end)
		}
		if needle == "" {
			e.setError("nothing to search")
			return [2]int{}, false
		}
		pattern = needle
		e.search = pattern
	}
	matches := e.findMatches(pattern)
	if len(matches) == 0 {
		e.setError("no matches")
		return [2]int{}, false
	}
	main := e.sels.Main()
	if dir > 0 {
		from := main.End()
		for _, m := range matches {
			if m[0] > from {
				return m, true
			}
		}
		return matches[0], true
	}
	from := main.Start()
	for i := len(matches) - 1; i >= 0; i-- {
		if matches[i][0] < from {
			return matches[i], true
		}
	}
	return matches[len(matches)-1], true
}

func (e *Editor) findNext(dir int) {
	if m, ok := e.nextMatch(dir); ok {
		e.setSearchSelection(m)
	}
}

// findNextAdd keeps the current selections and adds the next match (visual
// mode `n`/`N` accumulates matches).
func (e *Editor) findNextAdd(dir int) {
	m, ok := e.nextMatch(dir)
	if !ok {
		return
	}
	items := append(e.sels.All(), selection.Selection{Anchor: m[0], Head: m[1]})
	e.sels = selection.FromRanges(items, e.sels.MainIndex())
	e.syncDesiredCol()
}

func (e *Editor) insertText(text string) {
	if text == "" {
		return
	}
	heads := make([]int, 0, e.sels.Len())
	for _, s := range e.sels.All() {
		heads = append(heads, s.Head)
	}
	edits := make([]buffer.Edit, len(heads))
	for i, h := range heads {
		edits[i] = buffer.Edit{Start: h, End: h, Text: text}
	}
	e.applyEdits(edits, true)
	e.syncDesiredCol()
	e.lastEdit = func(ed *Editor) { ed.insertText(text) }
}

func (e *Editor) insertRune(r rune) { e.insertText(string(r)) }

func (e *Editor) backspace() {
	sel := e.nonEmptySelections()
	if len(sel) > 0 {
		edits := make([]buffer.Edit, len(sel))
		for i, s := range sel {
			edits[i] = buffer.Edit{Start: s.Start(), End: s.End()}
		}
		e.applyEdits(edits, false)
		return
	}
	heads := make([]int, 0, e.sels.Len())
	for _, s := range e.sels.All() {
		heads = append(heads, s.Head)
	}
	edits := make([]buffer.Edit, 0, len(heads))
	for _, h := range heads {
		if h > 0 {
			_, sz := e.buf.RuneBefore(h)
			edits = append(edits, buffer.Edit{Start: h - sz, End: h})
		}
	}
	e.applyEdits(edits, false)
	e.syncDesiredCol()
}

func (e *Editor) deleteCharForward() {
	sel := e.nonEmptySelections()
	if len(sel) > 0 {
		edits := make([]buffer.Edit, len(sel))
		for i, s := range sel {
			edits[i] = buffer.Edit{Start: s.Start(), End: s.End()}
		}
		e.applyEdits(edits, false)
		return
	}
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		if s.Head < e.buf.Len() {
			_, sz := e.buf.RuneAt(s.Head)
			edits = append(edits, buffer.Edit{Start: s.Head, End: s.Head + sz})
		}
	}
	e.applyEdits(edits, false)
}

func (e *Editor) openLine(below bool) {
	var edits []buffer.Edit
	var heads []int
	for _, s := range e.sels.All() {
		line, _ := e.buf.LineCol(s.Head)
		if below {
			pos := e.buf.LineEnd(line)
			if line+1 < e.buf.LineCount() {
				pos++
			}
			edits = append(edits, buffer.Edit{Start: pos, End: pos, Text: "\n"})
			heads = append(heads, pos+1)
		} else {
			pos := e.buf.LineStart(line)
			edits = append(edits, buffer.Edit{Start: pos, End: pos, Text: "\n"})
			heads = append(heads, pos)
		}
	}
	if len(edits) == 0 {
		return
	}
	// Edits are already in ascending order of original offset.
	delta := 0
	transformed := make([]selection.Selection, len(heads))
	for i, h := range heads {
		transformed[i] = selection.Selection{Anchor: h + delta, Head: h + delta}
		delta++
	}
	e.applyEdits(edits, false)
	e.sels = selection.FromRanges(transformed, e.sels.MainIndex())
	e.syncDesiredCol()
	e.mode = ModeInsert
	e.lastEdit = func(ed *Editor) { ed.openLine(below) }
}

func (e *Editor) undo() {
	e.mutated = true
	meta, ok := e.buf.Undo()
	if !ok {
		e.setMessage("nothing to undo")
		return
	}
	if m, ok := meta.(undoMeta); ok {
		e.sels = m.before
	}
	e.syncDesiredCol()
}

func (e *Editor) redo() {
	e.mutated = true
	meta, ok := e.buf.Redo()
	if !ok {
		e.setMessage("nothing to redo")
		return
	}
	if m, ok := meta.(undoMeta); ok {
		e.sels = m.after
	}
	e.syncDesiredCol()
}

func (e *Editor) repeatLastEdit() {
	if e.lastEdit == nil {
		e.setError("no last edit")
		return
	}
	e.lastEdit(e)
}

// commandNames lists every built-in :command. Keep it in sync with the switch
// in executeCommand; the ':' prompt uses it for its candidate menu alongside
// the static command registry.
var commandNames = []string{
	"q", "quit", "w", "write", "wq", "x", "write-quit",
	"format", "rename", "lsp", "o", "open", "vs", "vsplit",
	"hs", "hsplit", "sh", "insert-output", "append-output",
	"pipe", "pipe-to", "help", "h",
	"global-search", "keep-selections", "remove-selections",
	"merge-selections", "merge-consecutive-selections",
	"bn", "bp", "buffers", "workspace-symbol", "command-palette",
	"select-textobject-inner", "select-textobject-around",
	"surround-add", "surround-delete", "surround-replace",
}

func (e *Editor) executeCommand(line string) {
	if e.imeActive && strings.TrimSpace(line) == "ime" {
		e.imeQuit()
		return
	}
	e.mode = ModeNormal
	e.imeDeactivate()
	e.cmdCandidates = nil
	e.cmdCandSel = 0
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	cmd, arg, _ := strings.Cut(line, " ")
	force := strings.HasSuffix(cmd, "!")
	base := strings.TrimSuffix(cmd, "!")
	switch base {
	case "q", "quit":
		if e.buf.Dirty() && !force {
			e.setError("no write since last change (use :q!)")
			return
		}
		e.quit = true
	case "w", "write":
		path := strings.TrimSpace(arg)
		if path == "" {
			path = e.buf.Path()
		}
		if path == "" {
			e.setError("no file name (use :w <path>)")
			return
		}
		if err := e.buf.Save(path); err != nil {
			e.setError("write: " + err.Error())
			return
		}
		e.setMessage("wrote " + strconv.Itoa(len(e.buf.Bytes())) + " bytes")
	case "wq", "x", "write-quit":
		path := strings.TrimSpace(arg)
		if path != "" {
			if err := e.buf.Save(path); err != nil {
				e.setError("write: " + err.Error())
				return
			}
		} else if e.buf.Path() == "" {
			e.setError("no file name")
			return
		} else if err := e.buf.Save(""); err != nil {
			e.setError("write: " + err.Error())
			return
		}
		e.quit = true
	case "format":
		e.requestFormat(false)
	case "workspace-symbol":
		e.requestWorkspaceSymbol(strings.TrimSpace(arg))
	case "rename":
		e.renameCommand(arg)
	case "lsp":
		c := e.client()
		if c == nil {
			e.setMessage("lsp: no server")
		} else {
			e.setMessage("lsp: " + c.Name())
		}
	case "o", "open":
		e.openCommand(strings.TrimSpace(arg), force)
	case "vs", "vsplit":
		e.splitOpen(arg, force, 'v')
	case "hs", "hsplit":
		e.splitOpen(arg, force, 'h')
	case "sh":
		e.showShellPopup(strings.TrimSpace(arg))
	case "insert-output":
		e.insertCommandOutput(strings.TrimSpace(arg), true)
	case "append-output":
		e.insertCommandOutput(strings.TrimSpace(arg), false)
	case "pipe":
		e.filterSelections(strings.TrimSpace(arg), false)
	case "pipe-to":
		e.filterSelections(strings.TrimSpace(arg), true)
	case "help", "h":
		e.openHelp()
	case "global-search":
		e.globalSearch(strings.TrimSpace(arg))
	case "keep-selections":
		e.keepSelections(strings.TrimSpace(arg))
	case "remove-selections":
		e.removeSelections(strings.TrimSpace(arg))
	case "merge-selections":
		e.mergeSelections()
	case "merge-consecutive-selections":
		e.mergeConsecutiveSelections()
	case "bn":
		e.switchBuffer(1)
	case "bp":
		e.switchBuffer(-1)
	case "buffers":
		e.startBufferPicker()
	case "select-textobject-inner", "select-textobject-around":
		arg = strings.TrimSpace(arg)
		if arg == "" {
			e.setError("usage: " + base + " <object>")
			return
		}
		e.applyTextObject(base == "select-textobject-around", rune(arg[0]))
	case "surround-add", "surround-delete":
		arg = strings.TrimSpace(arg)
		if arg == "" {
			e.setError("usage: " + base + " <char>")
			return
		}
		if base == "surround-add" {
			e.surroundAdd(rune(arg[0]))
		} else {
			e.surroundDelete(rune(arg[0]))
		}
	case "surround-replace":
		arg = strings.TrimSpace(arg)
		if len(arg) < 2 {
			e.setError("usage: surround-replace <from><to>")
			return
		}
		e.surroundReplace(rune(arg[0]), rune(arg[1]))
	default:
		if action, ok := lookupAction(cmd); ok {
			action.fn(e)
			return
		}
		e.setError("unknown command: " + cmd)
	}
}

// expandTilde resolves a leading "~" or "~/" against the user's home.
func expandTilde(path string) string {
	switch {
	case path == "~":
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
	case strings.HasPrefix(path, "~/"):
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// openCommand loads path into the current buffer, discarding the old buffer.
// :o! skips the dirty-buffer check.
func (e *Editor) openCommand(path string, force bool) {
	if path == "" {
		e.setError("usage: :o <path>")
		return
	}
	path = expandTilde(path)
	if e.buf.Dirty() && !force {
		e.setError("no write since last change (use :o!)")
		return
	}
	b, err := buffer.Load(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			e.setError("open: " + err.Error())
			return
		}
		b = buffer.New("")
		b.SetPath(path)
	}
	e.setActiveBuffer(b)
	e.registers = nil
	e.register = 0
	e.lastEdit = nil
	e.cmdline = ""
	e.message = ""
	e.search = ""
	e.setMessage("opened " + displayPath(path))
}

func (e *Editor) renameCommand(arg string) {
	name := strings.TrimSpace(arg)
	if name == "" {
		e.setError("usage: :rename <new-name>")
		return
	}
	e.requestRename(name)
}
