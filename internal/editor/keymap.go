package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"kz/internal/buffer"
	"kz/internal/selection"
	"kz/internal/term"
)

// dispatchModeKey routes a key to the handler for its mode.
func (e *Editor) dispatchModeKey(mode Mode, k term.Key) {
	switch mode {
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
	case ModeView:
		e.viewKeyRaw(k)
	default:
		e.normalKeyRaw(k)
	}
}

// trimLastRune removes the final rune from s.
func trimLastRune(s string) string {
	if s == "" {
		return ""
	}
	_, sz := utf8.DecodeLastRuneInString(s)
	return s[:len(s)-sz]
}

// handlePaste inserts a bracketed-paste payload literally into the active
// input without running bindings, counts, or mode-specific key commands.
func (e *Editor) handlePaste(text string) {
	if text == "" {
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	switch {
	case e.pickerActive:
		for _, r := range text {
			if r >= 0x20 && r != 0x7f {
				e.pickerQuery += string(r)
			}
		}
		e.pickerSel = 0
		e.updatePickerPopup()
	case e.mode == ModeInsert:
		e.typedBuf = ""
		e.insertText(text)
	case e.mode == ModeCommand, e.mode == ModeSearch:
		for _, r := range text {
			if r >= 0x20 && r != 0x7f {
				e.cmdline += string(r)
			}
		}
		e.updateCommandCandidates()
	}
}

// HandleKey dispatches one decoded key according to the current mode.
func (e *Editor) HandleKey(k term.Key) {
	if k.Type == term.KeyResize {
		return
	}
	if k.Type == term.KeyPaste {
		e.handlePaste(k.Text)
		return
	}
	if e.mode == ModeIME || e.imeActive {
		e.handleIMEKey(k)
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
	e.lastCount = 0 // counts are consumed per key press
	defer func() { e.lastCount = 0 }()
	defer func() {
		if before == ModeVisual && e.mode == ModeVisual && e.mutated {
			e.mode = ModeNormal
			e.syncDesiredCol()
		}
		e.mutated = false
	}()
	if k.Type == term.KeyF1 {
		e.openHelp()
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
				e.startPrompt('T')
				return
			}
		case 'x':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.shrinkLineBounds()
				return
			}
		case 'J':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.joinSelectionsSpace()
				return
			}
		case 'K':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.removeSelectionsPrompt()
				return
			}
		case '*':
			if e.mode == ModeNormal || e.mode == ModeVisual {
				e.selectSearchWord()
				return
			}
		}
	}
	if e.handleBinding(e.mode, k) {
		return
	}
	// Built-in Ctrl commands run after configured bindings so e.g. <c-s> can
	// be remapped to save. Ctrl-w opens the window menu outside insert mode so
	// its single-key commands (notably v for vertical split) are never
	// intercepted by a mode's own v binding; insert mode keeps Ctrl-w as
	// delete-word-backward.
	if k.IsCtrl('w') && e.mode != ModeInsert {
		e.startWindowMenu()
		return
	}
	if k.Mod == term.ModCtrl && (e.mode == ModeNormal || e.mode == ModeVisual) {
		switch {
		case k.IsCtrl('b'):
			e.pageUp()
			return
		case k.IsCtrl('f'):
			e.pageDown()
			return
		case k.IsCtrl('u'):
			e.scrollPage(-1)
			return
		case k.IsCtrl('d'):
			e.scrollPage(1)
			return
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
		}
	}
	e.dispatchModeKey(e.mode, k)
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

func (e *Editor) viewKeyRaw(k term.Key) {
	if k.Type == term.KeyEsc || (!e.viewSticky && k.Type == term.KeyRune && k.Mod == term.ModNone && k.Rune == 'z') {
		e.viewSticky = false
		e.mode = ModeNormal
		return
	}
	sticky := e.viewSticky
	switch {
	case k.Type == term.KeyRune && k.Mod == term.ModNone:
		switch k.Rune {
		case 'z', 'c':
			e.alignViewCenter()
		case 't':
			e.alignViewTop()
		case 'b':
			e.alignViewBottom()
		case 'm':
			e.alignViewMiddle()
		case 'j':
			e.scrollPage(1)
		case 'k':
			e.scrollPage(-1)
		}
	case k.Type == term.KeyDown:
		e.scrollPage(1)
	case k.Type == term.KeyUp:
		e.scrollPage(-1)
	case k.Type == term.KeyPgDn:
		e.pageDown()
	case k.Type == term.KeyPgUp:
		e.pageUp()
	}
	if !sticky {
		e.mode = ModeNormal
	}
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
	// A pending `g` chord jumps to the top with `gg` (mirrors normal mode).
	if e.pending == "g" {
		e.pending = ""
		if k.IsRune('g') {
			e.helpTop = 0
		}
		return
	}
	if k.Type == term.KeyEsc || k.Type == term.KeyEnter || k.IsRune('?') || k.IsRune('q') {
		e.mode = ModeNormal
		return
	}
	page := visibleHeight(e.size)
	switch {
	case k.IsRune('j'), k.Type == term.KeyDown:
		e.helpScroll(1)
	case k.IsRune('k'), k.Type == term.KeyUp:
		e.helpScroll(-1)
	case k.Type == term.KeyPgDn, k.IsCtrl('d'), k.IsCtrl('f'), k.IsRune(' '):
		e.helpScroll(page)
	case k.Type == term.KeyPgUp, k.IsCtrl('u'), k.IsCtrl('b'):
		e.helpScroll(-page)
	case k.Type == term.KeyHome:
		e.helpTop = 0
	case k.Type == term.KeyEnd, k.IsRune('G'):
		e.helpTop = len(helpLines)
		e.helpTop = helpClamp(e.helpTop, page)
	case k.IsRune('g'):
		e.pending = "g"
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
		if line != "" {
			e.pushHistory(e.cmdKind, line)
		}
		e.cmdline = ""
		e.cmdCandidates = nil
		e.cmdCandSel = 0
		switch e.cmdKind {
		case ':':
			e.executeCommand(line)
		case '!':
			e.insertCommandOutput(line, true)
		case 'A':
			e.insertCommandOutput(line, false)
		case '|':
			e.filterSelections(line, false)
		case 'T':
			e.filterSelections(line, true)
		case 'K':
			e.keepShellSelections(line)
		case 's':
			e.executeSelectRegex(line)
		case 'r':
			e.executeReplaceRegex(line)
		default:
			e.executeSearch(line)
		}
		return
	case term.KeyBackspace:
		e.cmdline = trimLastRune(e.cmdline)
		e.updateCommandCandidates()
		return
	case term.KeyLeft:
		return
	case term.KeyHome:
		return
	case term.KeyEnd:
		return
	case term.KeyRune:
		if k.Mod == term.ModAlt {
			switch k.Rune {
			case 'b':
				e.cmdline = e.deleteWordBefore()
				e.updateCommandCandidates()
			case 'f':
				e.cmdline = e.deleteWordAfter(e.cmdline)
				e.updateCommandCandidates()
			case 'd':
				e.cmdline = e.deleteWordAfter(e.cmdline)
				e.updateCommandCandidates()
			}
			return
		}
		if k.Mod == term.ModCtrl {
			switch k.Rune {
			case 'w', 'h':
				e.cmdline = e.deleteWordBefore()
				e.updateCommandCandidates()
			case 'u':
				e.cmdline = e.trimAfterLastSpace(e.cmdline)
				e.updateCommandCandidates()
			case 'k':
				e.cmdline = e.trimAtFirstSpace(e.cmdline)
				e.updateCommandCandidates()
			case 'p':
				e.historyPrev()
			case 'n':
				e.historyNext()
			case 'c':
				e.mode = ModeNormal
				e.cmdline = ""
				e.cmdCandidates = nil
				e.cmdCandSel = 0
				e.pending = ""
			}
			return
		}
		if k.Mod == term.ModNone {
			e.cmdline += string(k.Rune)
			e.updateCommandCandidates()
		}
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
		if e.cmdKind == ':' && len(e.cmdCandidates) > 0 {
			if e.cmdCandSel > 0 {
				e.cmdCandSel--
			}
			return
		}
		e.historyPrev()
		return
	case term.KeyDown:
		if e.cmdKind == ':' && len(e.cmdCandidates) > 0 {
			if e.cmdCandSel+1 < len(e.cmdCandidates) {
				e.cmdCandSel++
			}
			return
		}
		e.historyNext()
		return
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
	if e.pending == "ir" {
		e.pending = ""
		if k.Type == term.KeyRune && k.Mod == term.ModNone {
			e.insertRegisterValue(k.Rune)
		}
		return
	}
	if k.Mod == term.ModCtrl && k.Type == term.KeyRune {
		switch k.Rune {
		case 'x':
			e.requestCompletion()
			return
		case 'r':
			e.pending = "ir"
			return
		case 'w', 'h':
			e.deleteWordBackward()
			return
		case 'u':
			e.killToLineStart()
			return
		case 'k':
			e.killToLineEnd()
			return
		case 'd':
			e.deleteCharForward()
			return
		case 'j':
			e.insertText("\n")
			e.typedBuf += "\n"
			return
		case 's':
			e.commitUndoCheckpoint()
			return
		}
	}
	if k.Mod == term.ModAlt && k.Type == term.KeyRune {
		switch k.Rune {
		case 'd':
			e.deleteWordForward()
			return
		case 'b':
			e.deleteWordBackward()
			return
		}
	}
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
		if k.Mod == term.ModCtrl || k.Mod == term.ModAlt {
			e.deleteWordBackward()
			return
		}
		e.completions = nil
		e.backspace()
		e.typedBuf = ""
		return
	case term.KeyDelete:
		if k.Mod != term.ModNone {
			e.deleteWordForward()
			return
		}
		e.deleteCharForward()
		return
	case term.KeyLeft:
		if k.Mod == term.ModCtrl || k.Mod == term.ModAlt {
			e.insertNavigate(selection.PrevWord(false), true)
		} else {
			e.insertNavigate(selection.CharLeft, true)
		}
		return
	case term.KeyRight:
		if k.Mod == term.ModCtrl || k.Mod == term.ModAlt {
			e.insertNavigate(selection.NextWord(false), true)
		} else {
			e.insertNavigate(selection.CharRight, true)
		}
		return
	case term.KeyUp:
		// While the completion popup is open, Up/Down only change the
		// highlighted entry so the caret stays at the completion site.
		if len(e.completions) > 0 {
			if e.compSel > 0 {
				e.compSel--
			}
			return
		}
		if k.Mod == term.ModCtrl {
			e.insertNavigate(selection.FileStart, true)
		} else {
			e.insertNavigate(selection.LineUp(e.desiredCol), false)
		}
		return
	case term.KeyDown:
		if len(e.completions) > 0 {
			if e.compSel+1 < len(e.completions) {
				e.compSel++
			}
			return
		}
		if k.Mod == term.ModCtrl {
			e.insertNavigate(selection.FileEnd, true)
		} else {
			e.insertNavigate(selection.LineDown(e.desiredCol), false)
		}
		return
	case term.KeyHome:
		if k.Mod == term.ModCtrl {
			e.insertNavigate(selection.FileStart, true)
		} else {
			e.insertNavigate(selection.LineStart, true)
		}
		return
	case term.KeyEnd:
		if k.Mod == term.ModCtrl {
			e.insertNavigate(selection.FileEnd, true)
		} else {
			e.insertNavigate(selection.LineEnd, true)
		}
		return
	case term.KeyPgUp:
		if k.Mod == term.ModCtrl {
			e.insertNavigate(selection.FileStart, true)
		} else {
			e.insertPage(false)
		}
		return
	case term.KeyPgDn:
		if k.Mod == term.ModCtrl {
			e.insertNavigate(selection.FileEnd, true)
		} else {
			e.insertPage(true)
		}
		return
	case term.KeyRune:
		if k.Mod == term.ModCtrl {
			switch k.Rune {
			case 'a': // nano-style beginning of line
				e.insertNavigate(selection.LineStart, true)
				return
			case 'e': // nano-style end of line
				e.insertNavigate(selection.LineEnd, true)
				return
			}
		}
		if k.Mod == term.ModNone && k.Rune >= 0x20 {
			e.typedBuf += string(k.Rune)
			e.insertRune(k.Rune)
		}
	}
}

// insertNavigate moves every insert cursor with a motion without leaving
// insert mode. The caret stays collapsed, the completion popup is dismissed,
// and the typed run is ended so `.` does not replay text typed before the move.
func (e *Editor) insertNavigate(m selection.Motion, syncCol bool) {
	e.applyMotion(m, 1, syncCol)
	e.sels = e.sels.Collapse()
	e.completions = nil
	e.typedBuf = ""
}

// insertPage moves the caret by one visible screen; View scrolls to follow.
func (e *Editor) insertPage(forward bool) {
	m := selection.LineUp(e.desiredCol)
	if forward {
		m = selection.LineDown(e.desiredCol)
	}
	e.repeatMotion(m, visibleHeight(e.size), false)
	e.sels = e.sels.Collapse()
	e.completions = nil
	e.typedBuf = ""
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

// applyMotion applies a goto/navigation motion n times. In normal mode it
// replaces the selection with a collapsed cursor at the new head (plain
// movement); in visual/select mode it extends the selection from its anchor.
// Selection-producing commands (x, %, search, text objects, ...) are not
// motions and keep their own behaviour in both modes.
func (e *Editor) applyMotion(m selection.Motion, n int, syncCol bool) {
	e.repeatMotion(m, n, syncCol)
	if e.mode == ModeNormal {
		e.sels = e.sels.Collapse()
	}
}

// wordMotion applies a word motion n times. In normal mode it is plain cursor
// movement with no underlined selection. In visual/select mode the selection
// covers only the chunk traversed by this motion (from the previous head to the
// new head), so repeated w/e/b never drags a growing selection along from the
// original anchor.
func (e *Editor) wordMotion(m selection.Motion, n int, syncCol bool) {
	if n < 1 {
		n = 1
	}
	if n > 9999 {
		n = 9999
	}
	e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
		start := s.Head
		cur := selection.Selection{Anchor: start, Head: start}
		for i := 0; i < n; i++ {
			cur = m(e.buf, cur)
		}
		if e.mode == ModeNormal {
			return selection.Selection{Anchor: cur.Head, Head: cur.Head}
		}
		return selection.Selection{Anchor: start, Head: cur.Head}
	})
	if syncCol {
		e.syncDesiredCol()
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
	e.takeCount()
	if k.Type == term.KeyRune && k.Mod == term.ModNone {
		if name, ok := defaultKeyActions[k.Rune]; ok {
			e.runAction(name)
			return
		}
		switch k.Rune {
		case 'g', ' ', '"', 'f', 't', 'F', 'T', 'r', '[', ']':
			e.pending = string(k.Rune)
		case 'v':
			e.setMode(ModeVisual)
		case 'm':
			e.setMode(ModeMatch)
		case 'z':
			e.viewSticky = false
			e.mode = ModeView
		case 'Z':
			e.viewSticky = true
			e.mode = ModeView
		}
		e.clearCount() // chords and mode switches do not carry a count
		return
	}
	switch k.Type {
	case term.KeyLeft:
		e.applyMotion(selection.CharLeft, e.countArg(), true)
	case term.KeyRight:
		e.applyMotion(selection.CharRight, e.countArg(), true)
	case term.KeyUp:
		e.applyMotion(selection.LineUp(e.desiredCol), e.countArg(), false)
	case term.KeyDown:
		e.applyMotion(selection.LineDown(e.desiredCol), e.countArg(), false)
	case term.KeyHome:
		e.applyMotion(selection.LineStart, e.countArg(), true)
	case term.KeyEnd:
		e.applyMotion(selection.LineEnd, e.countArg(), true)
	case term.KeyPgUp:
		e.scrollPage(-1)
	case term.KeyPgDn:
		e.scrollPage(1)
	case term.KeyEsc:
		e.clearCount()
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
		e.spaceKey(r)
	case "[":
		e.unimpairedKey(r, -1)
	case "]":
		e.unimpairedKey(r, 1)
	case "\"":
		e.register = r
		e.setMessage("register " + string(r))
	case "g":
		switch r {
		case 'w':
			e.startLabelJump()
		case 'g':
			e.pushJump(e.sels.Main().Head)
			e.applyMotion(selection.FileStart, 1, true)
		case 'e':
			e.pushJump(e.sels.Main().Head)
			e.applyMotion(selection.FileEnd, 1, true)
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
		case 't':
			e.applyMotion(selection.ScreenTop(e.scroll), 1, true)
		case 'c':
			e.gotoWindowCenter()
		case 'b':
			e.applyMotion(selection.ScreenBottom(e.scroll+visibleHeight(e.size)), 1, true)
		case 'y':
			e.requestLocationKind("type-definition")
		case 'i':
			e.requestLocationKind("implementation")
		case 'n':
			e.switchBuffer(1)
		case 'p':
			e.switchBuffer(-1)
		default:
			e.setError("unknown g command: g" + string(r))
		}
	case "f", "t", "F", "T":
		forward := prefix == "f" || prefix == "t"
		inclusive := prefix == "f" || prefix == "F"
		m := selection.FindChar(r, forward, inclusive)
		e.lastFind = m
		e.applyMotion(m, 1, true)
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
	case "ir":
		e.insertRegisterValue(r)
	}
}

// insertRegisterValue inserts the contents of register r at each selection's
// start (Helix `insert_register`).
func (e *Editor) insertRegisterValue(r rune) {
	vals := e.registerValues(r)
	if len(vals) == 0 {
		e.setError("nothing in register " + string(r))
		return
	}
	text := vals[0]
	edits := make([]buffer.Edit, 0, e.sels.Len())
	for _, s := range e.sels.All() {
		edits = append(edits, buffer.Edit{Start: s.Start(), End: s.Start(), Text: text})
	}
	e.applyEdits(edits, false)
	e.setMessage("inserted register " + string(r))
}

// insertLineStart places cursors at the first non-whitespace rune of each
// selection's line (or at the line start for blank lines).
func (e *Editor) insertLineStart() {
	e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
		line, _ := e.buf.LineCol(s.Head)
		pos := lineIndentEnd(e.buf, line)
		return selection.Selection{Anchor: pos, Head: pos}
	})
	e.syncDesiredCol()
	e.mode = ModeInsert
	e.completions = nil
}

// insertLineEnd places cursors at the end of each selection's line.
func (e *Editor) insertLineEnd() {
	e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
		line, _ := e.buf.LineCol(s.Head)
		pos := e.buf.LineEnd(line)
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
