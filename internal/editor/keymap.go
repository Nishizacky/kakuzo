package editor

import (
	"strings"
	"unicode"

	"kakuzo/internal/selection"
	"kakuzo/internal/term"
)

// HandleKey dispatches one decoded key according to the current mode.
func (e *Editor) HandleKey(k term.Key) {
	if k.Type == term.KeyResize {
		return
	}
	if e.labelActive {
		if k.Type == term.KeyEsc {
			e.clearLabels()
			return
		}
		if k.Type == term.KeyRune && k.Mod == term.ModNone {
			e.labelBuf += strings.ToLower(string(k.Rune))
			if len([]rune(e.labelBuf)) >= 2 {
				label := e.labelBuf
				for _, l := range e.labels {
					if l.Text == label {
						e.pushJump(e.sels.Main().Head)
						e.sels = selection.New(l.Pos, l.Pos)
						e.syncDesiredCol()
						e.clearLabels()
						return
					}
				}
				e.setError("no such label: " + label)
				e.clearLabels()
			}
			return
		}
		return
	}
	if e.pickerActive {
		if e.handlePickerKey(k) {
			return
		}
	}
	if len(e.popupLines) > 0 && k.Type == term.KeyEsc {
		e.popupLines = nil
		e.popupTitle = ""
		return
	}
	if e.winPending {
		if e.handleWinKey(k) {
			return
		}
	}
	if e.recording && !e.playing && !k.IsRune('Q') && !k.IsRune('q') {
		e.macroBuf = append(e.macroBuf, k)
	}
	before := e.mode
	e.mutated = false
	defer func() {
		if before == ModeVisual && e.mode == ModeVisual && e.mutated {
			e.mode = ModeNormal
			e.syncDesiredCol()
		}
		e.mutated = false
	}()
	if k.Type == term.KeyF1 {
		e.mode = ModeHelp
		e.clearCount()
		return
	}
	if k.Mod == term.ModCtrl {
		switch {
		case k.IsCtrl('q'):
			e.bindPending = nil
			if e.mode == ModeNormal || e.mode == ModeHelp {
				e.quit = true
			} else {
				e.mode = ModeNormal
				e.sels = e.sels.Collapse()
				e.pending = ""
				e.cmdline = ""
				e.completions = nil
			}
			return
		case k.IsCtrl('c'):
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.toggleComments()
			}
			return

		case k.IsCtrl(' '):
			if e.mode == ModeInsert {
				e.requestCompletion()
				return
			}
		}
	}
	if k.Mod == term.ModAlt && k.Type == term.KeyRune {
		switch k.Rune {
		case ';':
			e.sels = e.sels.Flip()
			return
		case 'd':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.deleteSelectionsYank(false)
				return
			}
		case 'c':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.changeSelectionsYank(false)
				return
			}
		case 'r':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.startPrompt('r')
				return
			}
		case 's':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.splitSelectionsByNewline()
				return
			}
		case 'C':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.copyToSuitableLine(-1, e.count())
				e.clearCount()
				return
			}
		case '.':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.repeatLastFind()
				return
			}
		case ')':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.rotateSelectionContents(1)
				return
			}
		case '(':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.rotateSelectionContents(-1)
				return
			}
		case ',':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.removeMainSelection()
				return
			}
		case '`':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.convertSelectionCase(unicode.ToUpper)
				return
			}
		case '!':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.startPrompt('!')
				return
			}
		case '|':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.startPrompt('|')
				return
			}
		}
	}
	if e.handleBinding(e.mode, k) {
		return
	}
	// Built-in Ctrl commands run after configured bindings so e.g. <c-s> can
	// be remapped to save.
	if k.Mod == term.ModCtrl && (e.mode == ModeNormal || e.mode == ModeVisual) {
		switch {
		case k.IsCtrl('a'):
			e.adjustNumbers(1)
			return
		case k.IsCtrl('x'):
			e.adjustNumbers(-1)
			return
		case k.IsCtrl('s'):
			e.pushJump(e.sels.Main().Head)
			e.setMessage("position saved")
			return
		case k.IsCtrl('o'):
			e.gotoJump(-1)
			return
		case k.IsCtrl('i'):
			e.gotoJump(1)
			return
		case k.IsCtrl('w'):
			e.startWindowMenu()
			return
		}
	}
	switch e.mode {
	case ModeHelp:
		e.helpKeyRaw(k)
	case ModeCommand, ModeSearch:
		e.promptKeyRaw(k)
	case ModeInsert:
		e.insertKeyRaw(k)
	case ModeVisual:
		e.visualKeyRaw(k)
	case ModeMatch:
		e.matchKeyRaw(k)
	default:
		e.normalKeyRaw(k)
	}
	if e.mode != before {
		e.bindPending = nil
		e.clearCount()
		if e.mode == ModeInsert {
			e.typedBuf = ""
		}
	}
}

func (e *Editor) visualKeyRaw(k term.Key) {
	// A pending chord (e.g. a `"a` register prefix) must be resolved before
	// the visual-mode v/i/a shortcuts are considered.
	if e.pending != "" {
		e.normalKeyRaw(k)
		return
	}
	// VISUAL shares all normal-mode commands and motions; v toggles back to
	// NORMAL (keeping the selection), i/a select text objects, and Esc collapses.
	switch {
	case k.Type == term.KeyRune && k.Mod == term.ModNone:
		switch k.Rune {
		case 'v':
			e.mode = ModeNormal
			e.pending = ""
			return
		case 'i', 'a':
			e.pending = "v" + string(k.Rune)
			return
		}
	case k.Type == term.KeyEsc:
		e.mode = ModeNormal
		e.pending = ""
		e.sels = e.sels.Collapse()
		e.message = ""
		e.syncDesiredCol()
		return
	}
	e.normalKeyRaw(k)
}

func (e *Editor) matchKeyRaw(k term.Key) {
	if k.Type == term.KeyEsc {
		e.mode = ModeNormal
		e.pending = ""
		return
	}
	if e.pending != "" {
		e.chordKey(k)
		return
	}
	if k.Type == term.KeyRune && k.Mod == term.ModNone {
		switch k.Rune {
		case 'm':
			e.jumpToMatch()
		case 'i', 'a', 's', 'd', 'r':
			e.pending = "m" + string(k.Rune)
		default:
			e.setError("unknown match command: m" + string(k.Rune))
		}
	}
}

func (e *Editor) helpKeyRaw(k term.Key) {
	if k.Type == term.KeyEsc || k.Type == term.KeyEnter || k.IsRune('?') || k.IsRune('q') {
		e.mode = ModeNormal
	}
}

func (e *Editor) promptKeyRaw(k term.Key) {
	switch k.Type {
	case term.KeyEsc:
		e.mode = ModeNormal
		e.cmdline = ""
		e.cmdCandidates = nil
		e.cmdCandSel = 0
		e.pending = ""
		return
	case term.KeyEnter:
		line := e.cmdline
		e.cmdline = ""
		e.cmdCandidates = nil
		e.cmdCandSel = 0
		switch e.cmdKind {
		case ':':
			e.executeCommand(line)
		case '!':
			e.insertCommandOutput(line, true)
		case '|':
			e.filterSelections(line, false)
		case 's':
			e.executeSelectRegex(line)
		case 'r':
			e.executeReplaceRegex(line)
		default:
			e.executeSearch(line)
		}
		return
	case term.KeyBackspace:
		if len(e.cmdline) > 0 {
			runes := []rune(e.cmdline)
			e.cmdline = string(runes[:len(runes)-1])
		}
		e.updateCommandCandidates()
		return
	case term.KeyTab:
		if e.cmdKind == ':' && len(e.cmdCandidates) > 0 {
			sel := e.cmdCandSel
			if sel < 0 || sel >= len(e.cmdCandidates) {
				sel = 0
			}
			e.cmdline = e.cmdCandidates[sel] + " "
			e.updateCommandCandidates()
			return
		}
		return
	case term.KeyUp:
		if e.cmdKind == ':' && e.cmdCandSel > 0 {
			e.cmdCandSel--
		}
		return
	case term.KeyDown:
		if e.cmdKind == ':' && e.cmdCandSel+1 < len(e.cmdCandidates) {
			e.cmdCandSel++
		}
		return
	case term.KeyRune:
		if k.Mod == term.ModNone {
			e.cmdline += string(k.Rune)
			e.updateCommandCandidates()
		}
	}
}

// updateCommandCandidates refreshes the ':' prompt's candidate menu from the
// current command line, resetting the highlighted entry.
func (e *Editor) updateCommandCandidates() {
	if e.cmdKind == ':' {
		e.cmdCandidates = commandCandidates(e.cmdline)
		e.cmdCandSel = 0
	}
}

func (e *Editor) insertKeyRaw(k term.Key) {
	switch k.Type {
	case term.KeyEsc:
		e.exitInsert()
		return
	case term.KeyEnter:
		if e.acceptCompletion() {
			return
		}
		e.typedBuf += "\n"
		e.insertText("\n")
		return
	case term.KeyTab:
		if e.acceptCompletion() {
			return
		}
		e.typedBuf += "\t"
		e.insertText("\t")
		return
	case term.KeyBackspace:
		e.completions = nil
		e.backspace()
		e.typedBuf = ""
		return
	case term.KeyDelete:
		e.deleteCharForward()
		return
	case term.KeyUp:
		if len(e.completions) > 0 && e.compSel > 0 {
			e.compSel--
		}
		return
	case term.KeyDown:
		if len(e.completions) > 0 && e.compSel+1 < len(e.completions) {
			e.compSel++
		}
		return
	case term.KeyRune:
		if k.Mod == term.ModNone && k.Rune >= 0x20 {
			e.typedBuf += string(k.Rune)
			e.insertRune(k.Rune)
		}
	}
}

func (e *Editor) extend(m selection.Motion, syncCol bool) {
	e.sels = e.sels.Extend(e.buf, m)
	if syncCol {
		e.syncDesiredCol()
	}
}

// repeatMotion applies a motion n times; the count is consumed by the caller.
func (e *Editor) repeatMotion(m selection.Motion, n int, syncCol bool) {
	if n < 1 {
		n = 1
	}
	if n > 9999 {
		n = 9999
	}
	for i := 0; i < n; i++ {
		e.extend(m, syncCol)
	}
}

// moveCursor is hjkl/arrow navigation: in normal mode it moves the cursor
// without leaving an underlined selection, so it looks and behaves like plain
// movement. Visual mode keeps the selection-first behaviour (the motion
// extends the selection).
func (e *Editor) moveCursor(m selection.Motion, n int, syncCol bool) {
	e.repeatMotion(m, n, syncCol)
	if e.mode == ModeNormal {
		e.sels = e.sels.Collapse()
	}
}

func (e *Editor) normalKeyRaw(k term.Key) {
	if e.pending != "" {
		e.chordKey(k)
		return
	}
	// Numeric prefix: 1-9 accumulate, 0 extends a pending count but is the
	// line-start motion on its own.
	if k.Type == term.KeyRune && k.Mod == term.ModNone {
		if k.Rune >= '1' && k.Rune <= '9' {
			e.pushDigit(k.Rune)
			return
		}
		if k.Rune == '0' && e.countBuf != "" {
			e.pushDigit('0')
			return
		}
	}
	n := e.count()
	e.clearCount()
	if k.Type == term.KeyRune && k.Mod == term.ModNone {
		switch k.Rune {
		case 'h':
			e.moveCursor(selection.CharLeft, n, true)
		case 'l':
			e.moveCursor(selection.CharRight, n, true)
		case 'k':
			e.moveCursor(selection.LineUp(e.desiredCol), n, false)
		case 'j':
			e.moveCursor(selection.LineDown(e.desiredCol), n, false)
		case 'w':
			e.repeatMotion(selection.NextWord(false), n, true)
		case 'W':
			e.repeatMotion(selection.NextWord(true), n, true)
		case 'b':
			e.repeatMotion(selection.PrevWord(false), n, true)
		case 'B':
			e.repeatMotion(selection.PrevWord(true), n, true)
		case 'e':
			e.repeatMotion(selection.EndWord(false), n, true)
		case 'E':
			e.repeatMotion(selection.EndWord(true), n, true)
		case '0':
			e.extend(selection.LineStart, true)
		case '$':
			e.extend(selection.LineEnd, true)
		case 'G':
			e.pushJump(e.sels.Main().Head)
			e.extend(selection.FileEnd, true)
		case 'H':
			e.extend(selection.ScreenTop(e.scroll), true)
		case 'L':
			e.extend(selection.ScreenBottom(e.scroll+visibleHeight(e.size)), true)
		case 'x':
			e.selectLines(false, n)
		case 'X':
			e.selectLines(true, n)
		case '%':
			e.sels = selection.SelectAll(e.buf)
			e.syncDesiredCol()
		case ';':
			e.sels = e.sels.Collapse()
			e.syncDesiredCol()
			e.completions = nil
		case '*':
			e.selectMatchesAndSearch()
		case 'n':
			if e.mode == ModeVisual {
				e.findNextAdd(1)
			} else {
				e.findNext(1)
			}
		case 'N':
			if e.mode == ModeVisual {
				e.findNextAdd(-1)
			} else {
				e.findNext(-1)
			}
		case 'd':
			e.deleteSelections()
		case 'c':
			e.changeSelections()
		case 'y':
			e.yankSelections()
		case 'p':
			e.pasteSelections(true)
		case 'P':
			e.pasteSelections(false)
		case 's':
			e.startRegexPrompt(false)
		case 'S':
			e.startRegexPrompt(true)
		case '&':
			e.alignSelections()
		case 'C':
			e.copyToSuitableLine(1, n)
		case ',':
			e.removeMainSelection()
		case ')':
			e.rotateMainSelection(1)
		case '(':
			e.rotateMainSelection(-1)
		case '~':
			e.convertSelectionCase(toggleRuneCase)
		case '`':
			e.convertSelectionCase(unicode.ToLower)
		case 'R':
			e.replaceWithYank()
		case 'J':
			e.joinLines()
		case '>':
			e.indentLines(false)
		case '<':
			e.indentLines(true)
		case 'Q':
			e.toggleMacro()
		case 'q':
			e.playMacro()
		case '!':
			e.startPrompt('!')
		case '|':
			e.startPrompt('|')
		case 'g', ' ':
			e.pending = string(k.Rune)
		case 'v':
			e.mode = ModeVisual
			e.pending = ""
		case 'm':
			e.mode = ModeMatch
			e.pending = ""
		case 'f', 't', 'F', 'T', 'r':
			e.pending = string(k.Rune)
		case 'i':
			e.insertAtSelections(false)
		case 'a':
			e.insertAtSelections(true)
		case 'I':
			e.insertLineStart()
		case 'A':
			e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
				line, _ := e.buf.LineCol(s.Head)
				pos := e.buf.LineEnd(line)
				return selection.Selection{Anchor: pos, Head: pos}
			})
			e.syncDesiredCol()
			e.mode = ModeInsert
		case 'o':
			e.openLine(true)
		case 'O':
			e.openLine(false)
		case 'u':
			e.undo()
		case 'U':
			e.redo()
		case '.':
			e.repeatLastEdit()
		case '"':
			e.pending = string(k.Rune)
		case ':':
			e.startPrompt(':')
		case '/':
			e.startPrompt('/')
		case '?':
			e.startPrompt('?')
		}
		return
	}
	switch k.Type {
	case term.KeyLeft:
		e.moveCursor(selection.CharLeft, n, true)
	case term.KeyRight:
		e.moveCursor(selection.CharRight, n, true)
	case term.KeyUp:
		e.moveCursor(selection.LineUp(e.desiredCol), n, false)
	case term.KeyDown:
		e.moveCursor(selection.LineDown(e.desiredCol), n, false)
	case term.KeyHome:
		e.extend(selection.LineStart, true)
	case term.KeyEnd:
		e.extend(selection.LineEnd, true)
	case term.KeyEsc:
		if e.pending != "" {
			e.pending = ""
		} else {
			e.sels = e.sels.Collapse()
			e.message = ""
			e.syncDesiredCol()
		}
	default:
		if k.Mod == term.ModAlt && k.Type == term.KeyEsc {
			if e.pending != "" {
				e.pending = ""
			} else {
				e.sels = e.sels.Collapse()
			}
		}
	}
}

func (e *Editor) chordKey(k term.Key) {
	prefix := e.pending
	e.pending = ""
	if k.Type != term.KeyRune || k.Mod != term.ModNone {
		return
	}
	r := k.Rune
	if strings.HasPrefix(prefix, "mr") && len(prefix) == 3 {
		e.surroundReplace(rune(prefix[2]), r)
		if e.mode == ModeMatch {
			e.mode = ModeNormal
		}
		return
	}
	switch prefix {
	case " ":
		switch r {
		case 'y':
			e.copyYanksToClipboard()
		case 'p':
			e.pasteFromClipboard()
		case 'f':
			e.startPicker()
		default:
			e.setError("unknown Space command: " + string(r))
		}
	case "\"":
		e.register = r
		e.setMessage("register " + string(r))
	case "g":
		switch r {
		case 'w':
			e.startLabelJump()
		case 'g':
			e.pushJump(e.sels.Main().Head)
			e.extend(selection.FileStart, true)
		case 'd':
			e.requestDefinition()
		case 'h':
			e.requestHover()
		case 'r':
			e.requestReferences()
		case 's':
			e.splitSelections()
		case 'C':
			e.copyToNextMatch()
		default:
			e.setError("unknown g command: g" + string(r))
		}
	case "f", "t", "F", "T":
		forward := prefix == "f" || prefix == "t"
		inclusive := prefix == "f" || prefix == "F"
		m := selection.FindChar(r, forward, inclusive)
		e.lastFind = m
		e.extend(m, true)
	case "r":
		e.replaceSelections(r)
	case "vi", "va", "mi", "ma":
		e.applyTextObject(prefix == "va" || prefix == "ma", r)
		if e.mode == ModeMatch {
			e.mode = ModeNormal
		}
	case "ms":
		e.surroundAdd(r)
		e.mode = ModeNormal
	case "md":
		e.surroundDelete(r)
		e.mode = ModeNormal
	case "mr":
		e.pending = "mr" + string(r)
	}
}

// insertLineStart places cursors at the first non-whitespace rune of each
// selection's line (or at the line start for blank lines).
func (e *Editor) insertLineStart() {
	e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
		line, _ := e.buf.LineCol(s.Head)
		pos := e.buf.LineStart(line)
		end := e.buf.LineEnd(line)
		for pos < end {
			r, sz := e.buf.RuneAt(pos)
			if !unicode.IsSpace(r) {
				break
			}
			pos += sz
		}
		return selection.Selection{Anchor: pos, Head: pos}
	})
	e.syncDesiredCol()
	e.mode = ModeInsert
	e.completions = nil
}

func (e *Editor) applyTextObject(around bool, r rune) {
	var obj selection.TextObject
	switch r {
	case 'w':
		if around {
			obj = selection.AroundWord
		} else {
			obj = selection.InnerWord
		}
	case 'W':
		if around {
			obj = selection.AroundWORD
		} else {
			obj = selection.InnerWORD
		}
	case 'l':
		if around {
			obj = selection.AroundLine
		} else {
			obj = selection.InnerLine
		}
	case '(', ')', 'b':
		obj = pairObject('(', ')', around)
	case '{', '}':
		obj = pairObject('{', '}', around)
	case '[', ']':
		obj = pairObject('[', ']', around)
	case '<', '>':
		obj = pairObject('<', '>', around)
	case '"', '\'', '`':
		obj = pairObject(r, r, around)
	default:
		e.setError("unknown text object: " + string(r))
		return
	}
	e.applyObject(obj)
}

func pairObject(open, close rune, around bool) selection.TextObject {
	if around {
		return selection.AroundPair(open, close)
	}
	return selection.InnerPair(open, close)
}

func visibleHeight(s term.Size) int {
	h := s.Rows - 2
	if h < 1 {
		return 1
	}
	return h
}
