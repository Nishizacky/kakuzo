package editor

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
)

// ---------- Space mode ----------

func (e *Editor) spaceKey(r rune) {
	switch r {
	case 'y':
		e.copyYanksToClipboard()
	case 'Y':
		e.yankMainToClipboard()
	case 'p':
		e.pasteClipboardAt(true)
	case 'P':
		e.pasteClipboardAt(false)
	case 'R':
		e.replaceSelectionsWithClipboard()
	case 'f':
		e.startPicker()
	case 'F':
		e.filePickerInCurrentDirectory()
	case 'b':
		e.startBufferPicker()
	case 'j':
		e.startJumplistPicker()
	case 'k':
		e.requestHover()
	case 's':
		e.symbolPicker()
	case 'S':
		e.workspaceSymbolPrompt()
	case 'd':
		e.startDiagnosticsPicker(false)
	case 'D':
		e.startDiagnosticsPicker(true)
	case 'r':
		e.startCommandWith("rename ")
	case 'a':
		e.requestCodeAction()
	case 'h':
		e.requestReferencesToSelections()
	case '\'':
		e.reopenLastPicker()
	case 'c':
		e.toggleLineComments()
	case 'C':
		e.toggleBlockComments()
	case 'w':
		e.startWindowMenu()
	case '/':
		e.globalSearchPrompt()
	case '?':
		e.startCommandPalette()
	default:
		e.setError("unknown Space command: " + string(r))
	}
}

// ---------- Unimpaired [ / ] ----------

func (e *Editor) unimpairedKey(r rune, dir int) {
	switch r {
	case 'd':
		e.gotoDiag(dir)
	case 'D':
		if dir > 0 {
			e.gotoDiagLast()
		} else {
			e.gotoDiagFirst()
		}
	case 'p':
		e.gotoParagraph(dir)
	case ' ':
		e.openLine(dir > 0)
	default:
		e.setError("unknown unimpaired command: " + string(r))
	}
}

func (e *Editor) diagPositions() []int {
	pos := make([]int, 0, len(e.lspDiagList))
	for _, d := range e.lspDiagList {
		pos = append(pos, e.buf.PosFromUTF16(d.Range.Start.Line, d.Range.Start.Character))
	}
	sort.Ints(pos)
	return pos
}

func (e *Editor) gotoDiag(dir int) {
	pos := e.diagPositions()
	if len(pos) == 0 {
		e.setMessage("no diagnostics")
		return
	}
	head := e.sels.Main().Head
	target := -1
	if dir > 0 {
		for _, p := range pos {
			if p > head {
				target = p
				break
			}
		}
		if target < 0 {
			target = pos[0]
		}
	} else {
		for i := len(pos) - 1; i >= 0; i-- {
			if pos[i] < head {
				target = pos[i]
				break
			}
		}
		if target < 0 {
			target = pos[len(pos)-1]
		}
	}
	e.pushJump(head)
	e.sels = selection.New(target, target)
	e.syncDesiredCol()
}

func (e *Editor) gotoDiagFirst() {
	pos := e.diagPositions()
	if len(pos) == 0 {
		e.setMessage("no diagnostics")
		return
	}
	e.pushJump(e.sels.Main().Head)
	e.sels = selection.New(pos[0], pos[0])
	e.syncDesiredCol()
}

func (e *Editor) gotoDiagLast() {
	pos := e.diagPositions()
	if len(pos) == 0 {
		e.setMessage("no diagnostics")
		return
	}
	e.pushJump(e.sels.Main().Head)
	e.sels = selection.New(pos[len(pos)-1], pos[len(pos)-1])
	e.syncDesiredCol()
}

// gotoParagraph moves to the next/previous blank-line boundary.
func (e *Editor) gotoParagraph(dir int) {
	line, _ := e.buf.LineCol(e.sels.Main().Head)
	target := line
	if dir > 0 {
		target = line + 1
		for target < e.buf.LineCount() && strings.TrimSpace(e.buf.LineContent(target)) == "" {
			target++
		}
		for target < e.buf.LineCount() && strings.TrimSpace(e.buf.LineContent(target)) != "" {
			target++
		}
	} else {
		target = line - 1
		for target >= 0 && strings.TrimSpace(e.buf.LineContent(target)) == "" {
			target--
		}
		for target >= 0 && strings.TrimSpace(e.buf.LineContent(target)) != "" {
			target--
		}
		if target < 0 {
			target = 0
		} else {
			target++
		}
	}
	if target >= e.buf.LineCount() {
		target = e.buf.LineCount() - 1
	}
	if target < 0 {
		target = 0
	}
	e.pushJump(e.sels.Main().Head)
	pos := e.buf.LineStart(target)
	e.sels = selection.New(pos, pos)
	e.syncDesiredCol()
}

// ---------- Comments ----------

func (e *Editor) lineCommentPrefix() string {
	switch strings.ToLower(filepath.Ext(e.buf.Path())) {
	case ".go", ".js", ".jsx", ".ts", ".tsx", ".c", ".h", ".cpp", ".hpp",
		".rs", ".java", ".kt", ".swift", ".scala", ".css", ".json":
		return "//"
	case ".lua":
		return "--"
	case ".sql", ".haskell", ".hs":
		return "--"
	case ".html", ".htm", ".xml", ".svg":
		return "<!--"
	case ".py", ".sh", ".bash", ".zsh", ".rb", ".yaml", ".yml", ".toml",
		".ini", ".conf", ".tf", ".pl", ".r":
		return "#"
	}
	return "#"
}

func (e *Editor) lineCommentSuffix() string {
	switch strings.ToLower(filepath.Ext(e.buf.Path())) {
	case ".html", ".htm", ".xml", ".svg":
		return " -->"
	}
	return ""
}

func (e *Editor) toggleLineComments() {
	lines := e.selectedLines()
	if len(lines) == 0 {
		return
	}
	prefix := e.lineCommentPrefix()
	suffix := e.lineCommentSuffix()
	allCommented := true
	for _, l := range lines {
		p := lineIndentEnd(e.buf, l)
		if p >= e.buf.LineEnd(l) {
			allCommented = false
			break
		}
		if !strings.HasPrefix(e.buf.Slice(p, e.buf.LineEnd(l)), prefix) {
			allCommented = false
			break
		}
	}
	var edits []buffer.Edit
	for _, l := range lines {
		end := e.buf.LineEnd(l)
		p := lineIndentEnd(e.buf, l)
		if allCommented {
			// remove prefix
			q := p + len(prefix)
			if q < end && e.buf.Slice(q, q+1) == " " {
				q++
			}
			if suffix != "" {
				text := e.buf.Slice(p, end)
				if strings.HasSuffix(text, suffix) {
					edits = append(edits, buffer.Edit{Start: end - len(suffix), End: end})
				}
			}
			edits = append(edits, buffer.Edit{Start: p, End: q})
			continue
		}
		if p < end && strings.HasPrefix(e.buf.Slice(p, end), prefix) {
			continue
		}
		if suffix != "" {
			edits = append(edits, buffer.Edit{Start: end, End: end, Text: suffix})
		}
		insert := prefix + " "
		if suffix != "" {
			insert = prefix + " "
		}
		edits = append(edits, buffer.Edit{Start: p, End: p, Text: insert})
	}
	e.applyEdits(edits, false)
}

func (e *Editor) toggleComments() { e.toggleLineComments() }

func (e *Editor) toggleBlockComments() {
	open, close := "/*", "*/"
	switch strings.ToLower(filepath.Ext(e.buf.Path())) {
	case ".html", ".htm", ".xml", ".svg":
		open, close = "<!--", "-->"
	case ".py", ".sh", ".rb", ".yaml", ".yml", ".toml":
		e.toggleLineComments()
		return
	}
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		e.toggleLineComments()
		return
	}
	var edits []buffer.Edit
	for _, s := range sel {
		text := e.buf.Slice(s.Start(), s.End())
		if strings.HasPrefix(text, open) && strings.HasSuffix(text, close) {
			inner := strings.TrimSpace(text[len(open) : len(text)-len(close)])
			edits = append(edits, buffer.Edit{Start: s.Start(), End: s.End(), Text: inner})
		} else {
			edits = append(edits, buffer.Edit{Start: s.Start(), End: s.End(), Text: open + " " + text + " " + close})
		}
	}
	e.applyEdits(edits, false)
}

// ---------- Clipboard ----------

func (e *Editor) yankToClipboard() {
	sel := e.sels.All()
	texts := make([]string, len(sel))
	for i, s := range sel {
		texts[i] = e.buf.Slice(s.Start(), s.End())
	}
	if err := clipboardCopy(strings.Join(texts, "\n")); err != nil {
		e.setError("clipboard: " + err.Error())
		return
	}
	e.setMessage("copied to clipboard")
}

func (e *Editor) yankMainToClipboard() {
	s := e.sels.Main()
	if err := clipboardCopy(e.buf.Slice(s.Start(), s.End())); err != nil {
		e.setError("clipboard: " + err.Error())
		return
	}
	e.setMessage("copied main selection to clipboard")
}

func (e *Editor) pasteClipboardAt(after bool) {
	text, err := clipboardPaste()
	if err != nil {
		e.setError("clipboard: " + err.Error())
		return
	}
	if text == "" {
		e.setError("clipboard empty")
		return
	}
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		pos := s.Start()
		if after {
			pos = s.End()
		}
		edits = append(edits, buffer.Edit{Start: pos, End: pos, Text: text})
	}
	e.applyEdits(edits, false)
	e.setMessage("pasted from clipboard")
}

func (e *Editor) replaceSelectionsWithClipboard() {
	text, err := clipboardPaste()
	if err != nil {
		e.setError("clipboard: " + err.Error())
		return
	}
	if text == "" {
		e.setError("clipboard empty")
		return
	}
	sel := e.editableSelections()
	if len(sel) == 0 {
		e.setError("no selection")
		return
	}
	edits := make([]buffer.Edit, len(sel))
	for i, s := range sel {
		edits[i] = buffer.Edit{Start: s.Start(), End: s.End(), Text: text}
	}
	e.applyEdits(edits, false)
	e.setMessage("replaced from clipboard")
}

// ---------- Pickers ----------

func (e *Editor) reopenLastPicker() {
	if e.lastPickerKind == "" || len(e.lastPickerItems) == 0 {
		e.setError("no previous picker")
		return
	}
	e.openPicker(e.lastPickerKind, e.lastPickerItems)
}

func (e *Editor) symbolPicker() { e.requestDocumentSymbol() }

// ---------- Window view helpers ----------

func (e *Editor) jumpView(dir byte) { e.moveWindow(dir) }
func (e *Editor) swapView(dir byte) { e.swapWindow(dir) }
func (e *Editor) rotateView()       { e.moveWindow('w') }
func (e *Editor) transposeView()    { e.transposeWindow() }

// ---------- Misc helpers ----------

func (e *Editor) openBelow() { e.openLine(true) }
func (e *Editor) openAbove() { e.openLine(false) }

func (e *Editor) pathFromSelection() string {
	s := e.sels.Main()
	raw := strings.TrimSpace(e.buf.Slice(s.Start(), s.End()))
	return expandTilde(raw)
}

func (e *Editor) gotoFileUnderSelection() {
	path := e.pathFromSelection()
	if path == "" {
		e.setError("no file path in selection")
		return
	}
	if _, err := os.Stat(path); err != nil {
		e.setError("goto_file: " + err.Error())
		return
	}
	e.openLocation(path, 0)
}
