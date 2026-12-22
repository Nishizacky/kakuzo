package editor

import (
	"sort"
	"strings"
	"unicode/utf8"

	"kakuzo/internal/config"
	"kakuzo/internal/selection"
	"kakuzo/internal/term"
)

// keyBinding is a configured key sequence and the named action it invokes.
type keyBinding struct {
	seq    []term.Key
	action string
}

func modeName(m Mode) string {
	switch m {
	case ModeVisual:
		return "visual"
	case ModeInsert:
		return "insert"
	case ModeCommand:
		return "command"
	case ModeSearch:
		return "search"
	case ModeHelp:
		return "help"
	case ModeMatch:
		return "match"
	default:
		return "normal"
	}
}

func allModes() []Mode {
	return []Mode{ModeNormal, ModeVisual, ModeInsert, ModeCommand, ModeSearch, ModeHelp, ModeMatch}
}

// compileBindings turns config key strings into decoded key sequences per mode.
func compileBindings(cfg config.Config) map[Mode][]keyBinding {
	out := map[Mode][]keyBinding{}
	modes := map[string][]Mode{}
	for _, m := range allModes() {
		modes[modeName(m)] = []Mode{m}
	}
	modes["*"] = allModes()
	modes["all"] = allModes()
	for rawMode, table := range cfg.Keys {
		targets, ok := modes[strings.ToLower(rawMode)]
		if !ok {
			continue
		}
		for seqStr, action := range table {
			seq, ok := parseKeySeq(seqStr)
			if !ok || action == "" {
				continue
			}
			b := keyBinding{seq: seq, action: action}
			for _, m := range targets {
				out[m] = append(out[m], b)
			}
		}
	}
	for m := range out {
		sort.Slice(out[m], func(i, j int) bool {
			if len(out[m][i].seq) != len(out[m][j].seq) {
				return len(out[m][i].seq) > len(out[m][j].seq)
			}
			return out[m][i].action < out[m][j].action
		})
	}
	return out
}

// parseKeySeq decodes "jk", "<esc>", "<c-s>", "<c-space><enter>", etc.
func parseKeySeq(s string) ([]term.Key, bool) {
	var out []term.Key
	for i := 0; i < len(s); {
		if s[i] == '<' {
			end := strings.IndexByte(s[i:], '>')
			if end < 0 {
				return nil, false
			}
			k, ok := parseSpecialKey(s[i+1 : i+end])
			if !ok {
				return nil, false
			}
			out = append(out, k)
			i += end + 1
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && sz == 1 {
			return nil, false
		}
		out = append(out, term.Key{Type: term.KeyRune, Rune: r})
		i += sz
	}
	return out, len(out) > 0
}

func parseSpecialKey(name string) (term.Key, bool) {
	name = strings.ToLower(name)
	switch name {
	case "esc", "escape":
		return term.Key{Type: term.KeyEsc}, true
	case "enter", "cr":
		return term.Key{Type: term.KeyEnter}, true
	case "tab":
		return term.Key{Type: term.KeyTab}, true
	case "backspace", "bs":
		return term.Key{Type: term.KeyBackspace}, true
	case "delete", "del":
		return term.Key{Type: term.KeyDelete}, true
	case "up":
		return term.Key{Type: term.KeyUp}, true
	case "down":
		return term.Key{Type: term.KeyDown}, true
	case "left":
		return term.Key{Type: term.KeyLeft}, true
	case "right":
		return term.Key{Type: term.KeyRight}, true
	case "home":
		return term.Key{Type: term.KeyHome}, true
	case "end":
		return term.Key{Type: term.KeyEnd}, true
	case "pgup":
		return term.Key{Type: term.KeyPgUp}, true
	case "pgdn":
		return term.Key{Type: term.KeyPgDn}, true
	case "space":
		return term.Key{Type: term.KeyRune, Rune: ' '}, true
	case "lt":
		return term.Key{Type: term.KeyRune, Rune: '<'}, true
	case "c-space":
		return term.Key{Type: term.KeyRune, Rune: ' ', Mod: term.ModCtrl}, true
	}
	if strings.HasPrefix(name, "c-") && len(name) == 3 {
		r := rune(name[2])
		if r >= 'a' && r <= 'z' {
			return term.Key{Type: term.KeyRune, Rune: r, Mod: term.ModCtrl}, true
		}
	}
	if strings.HasPrefix(name, "a-") || strings.HasPrefix(name, "m-") {
		rest := name[2:]
		if rest == "space" {
			return term.Key{Type: term.KeyRune, Rune: ' ', Mod: term.ModAlt}, true
		}
		if rest == "lt" {
			return term.Key{Type: term.KeyRune, Rune: '<', Mod: term.ModAlt}, true
		}
		r, size := utf8.DecodeRuneInString(rest)
		if size > 0 && r != utf8.RuneError && size == len(rest) {
			return term.Key{Type: term.KeyRune, Rune: r, Mod: term.ModAlt}, true
		}
	}
	return term.Key{}, false
}

func seqEqual(a, b []term.Key) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func seqHasPrefix(seq, prefix []term.Key) bool {
	if len(prefix) > len(seq) {
		return false
	}
	for i := range prefix {
		if seq[i] != prefix[i] {
			return false
		}
	}
	return true
}

func exactBinding(list []keyBinding, seq []term.Key) (keyBinding, bool) {
	for _, b := range list {
		if seqEqual(b.seq, seq) {
			return b, true
		}
	}
	return keyBinding{}, false
}

func prefixBinding(list []keyBinding, seq []term.Key) bool {
	for _, b := range list {
		if len(b.seq) > len(seq) && seqHasPrefix(b.seq, seq) {
			return true
		}
	}
	return false
}

// handleBinding consumes k when it begins or completes a configured binding.
// Unmatched pending prefixes are replayed as normal input so printable
// prefixes (e.g. "jk" in insert mode) do not eat typed text.
func (e *Editor) handleBinding(mode Mode, k term.Key) bool {
	list := e.bindings[mode]
	if len(list) == 0 {
		return false
	}
	if len(e.bindPending) > 0 {
		seq := append(append([]term.Key(nil), e.bindPending...), k)
		if b, ok := exactBinding(list, seq); ok {
			e.bindPending = nil
			e.runAction(b.action)
			return true
		}
		if prefixBinding(list, seq) {
			e.bindPending = seq
			return true
		}
		pending := e.bindPending
		e.bindPending = nil
		e.passThrough(mode, pending)
		return false
	}
	seq := []term.Key{k}
	if b, ok := exactBinding(list, seq); ok {
		e.runAction(b.action)
		return true
	}
	if prefixBinding(list, seq) {
		e.bindPending = seq
		return true
	}
	return false
}

func (e *Editor) passThrough(mode Mode, keys []term.Key) {
	for _, k := range keys {
		switch mode {
		case ModeInsert:
			e.insertKeyRaw(k)
		case ModeCommand, ModeSearch:
			e.promptKeyRaw(k)
		case ModeHelp:
			e.helpKeyRaw(k)
		case ModeVisual:
			e.visualKeyRaw(k)
		default:
			e.normalKeyRaw(k)
		}
	}
}

func (e *Editor) runAction(name string) {
	if fn, ok := keyActions[name]; ok {
		fn(e)
		return
	}
	e.setError("unknown keybinding action: " + name)
}

var keyActions = map[string]func(*Editor){
	"normal":            (*Editor).exitInsert,
	"visual":            func(e *Editor) { e.mode = ModeVisual; e.pending = "" },
	"quit":              func(e *Editor) { e.executeCommand("q") },
	"quit!":             func(e *Editor) { e.executeCommand("q!") },
	"save":              func(e *Editor) { e.executeCommand("w") },
	"save-quit":         func(e *Editor) { e.executeCommand("wq") },
	"help":              func(e *Editor) { e.executeCommand("help") },
	"command":           func(e *Editor) { e.startPrompt(':') },
	"search":            func(e *Editor) { e.startPrompt('/') },
	"search-backward":   func(e *Editor) { e.startPrompt('?') },
	"undo":              (*Editor).undo,
	"redo":              (*Editor).redo,
	"repeat":            (*Editor).repeatLastEdit,
	"delete":            func(e *Editor) { e.deleteSelections() },
	"change":            (*Editor).changeSelections,
	"yank":              (*Editor).yankSelections,
	"paste":             func(e *Editor) { e.pasteSelections(true) },
	"paste-before":      func(e *Editor) { e.pasteSelections(false) },
	"collapse":          func(e *Editor) { e.sels = e.sels.Collapse(); e.syncDesiredCol() },
	"flip":              func(e *Editor) { e.sels = e.sels.Flip() },
	"select-line":       func(e *Editor) { e.selectLines(false, e.count()) },
	"select-all":        func(e *Editor) { e.sels = selection.SelectAll(e.buf); e.syncDesiredCol() },
	"split":             (*Editor).splitSelections,
	"select-matches":    (*Editor).selectMatchesAndSearch,
	"copy-next-match":   (*Editor).copyToNextMatch,
	"find-next":         func(e *Editor) { e.findNext(1) },
	"find-prev":         func(e *Editor) { e.findNext(-1) },
	"insert":            func(e *Editor) { e.insertAtSelections(false) },
	"append":            func(e *Editor) { e.insertAtSelections(true) },
	"insert-line-start": (*Editor).insertLineStart,
	"insert-line-end": func(e *Editor) {
		e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
			line, _ := e.buf.LineCol(s.Head)
			pos := e.buf.LineEnd(line)
			return selection.Selection{Anchor: pos, Head: pos}
		})
		e.syncDesiredCol()
		e.mode = ModeInsert
	},
	"open-line-below": func(e *Editor) { e.openLine(true) },
	"open-line-above": func(e *Editor) { e.openLine(false) },
	"completion":      (*Editor).requestCompletion,
	"definition":      (*Editor).requestDefinition,
	"hover":           (*Editor).requestHover,
	"references":      (*Editor).requestReferences,
	"format":          func(e *Editor) { e.executeCommand("format") },
	"left":            func(e *Editor) { e.applyMotion(selection.CharLeft, 1, true) },
	"right":           func(e *Editor) { e.applyMotion(selection.CharRight, 1, true) },
	"up":              func(e *Editor) { e.applyMotion(selection.LineUp(e.desiredCol), 1, false) },
	"down":            func(e *Editor) { e.applyMotion(selection.LineDown(e.desiredCol), 1, false) },
	"word-next":       func(e *Editor) { e.repeatMotion(selection.NextWord(false), 1, true) },
	"word-prev":       func(e *Editor) { e.repeatMotion(selection.PrevWord(false), 1, true) },
	"line-start":      func(e *Editor) { e.applyMotion(selection.LineStart, 1, true) },
	"line-end":        func(e *Editor) { e.applyMotion(selection.LineEnd, 1, true) },
	"file-start":      func(e *Editor) { e.applyMotion(selection.FileStart, 1, true) },
	"file-end":        func(e *Editor) { e.applyMotion(selection.FileEnd, 1, true) },
}

func (e *Editor) exitInsert() {
	if e.typedBuf != "" {
		typed := e.typedBuf
		e.lastEdit = func(ed *Editor) { ed.insertText(typed) }
		e.typedBuf = ""
	}
	e.mode = ModeNormal
	e.sels = e.sels.Collapse()
	e.syncDesiredCol()
	e.completions = nil
}

func (e *Editor) startRegexPrompt(split bool) {
	e.splitMode = split
	e.startPrompt('s')
}

func (e *Editor) startPrompt(kind byte) {
	if kind == '/' || kind == '?' || kind == 's' || kind == 'r' {
		e.mode = ModeSearch
	} else {
		e.mode = ModeCommand
	}
	e.clearRegister()
	e.cmdKind = kind
	if kind == '?' {
		e.searchDir = -1
	} else if kind == '/' {
		e.searchDir = 1
	}
	e.cmdline = ""
	e.completions = nil
	// The ':' prompt shows a menu of matching command names as you type.
	e.cmdCandidates = nil
	e.cmdCandSel = 0
	if kind == ':' {
		e.cmdCandidates = commandCandidates("")
	}
}
