// Package editor implements the Helix-inspired selection-first editing state
// machine and the main event loop.
package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"kz/internal/buffer"
	"kz/internal/config"
	"kz/internal/lsp"
	"kz/internal/selection"
	"kz/internal/term"
	"kz/internal/ui"
)

// Mode is the current editor mode.
type Mode int

const (
	ModeNormal Mode = iota
	ModeVisual
	ModeInsert
	ModeCommand
	ModeSearch
	ModeHelp
	ModeMatch
	ModeView
	ModeIME
)

func (m Mode) String() string {
	switch m {
	case ModeVisual:
		return "VISUAL"
	case ModeInsert:
		return "INSERT"
	case ModeCommand:
		return "COMMAND"
	case ModeSearch:
		return "SEARCH"
	case ModeHelp:
		return "HELP"
	case ModeMatch:
		return "MATCH"
	case ModeView:
		return "VIEW"
	case ModeIME:
		return "IME"
	default:
		return "NORMAL"
	}
}

// cursorStyle maps the current mode to the shape drawn for the cursor cell:
// a reverse block in normal/command modes, an underline bar in insert mode,
// and underline + reverse in visual (select) mode.
func cursorStyle(m Mode) ui.CursorStyle {
	switch m {
	case ModeInsert, ModeIME:
		return ui.CursorBar
	case ModeVisual:
		return ui.CursorSelect
	default:
		return ui.CursorBlock
	}
}

// undoMeta stores selection snapshots alongside buffer undo entries.
type undoMeta struct {
	before selection.SelectionSet
	after  selection.SelectionSet
}

// Editor owns the buffer, selections, mode state, and UI renderer.
type Editor struct {
	buf             *buffer.Buffer
	sels            selection.SelectionSet
	mode            Mode
	pending         string // pending chord prefix: g, f, t, F, T, r, i, a
	cmdline         string
	cmdKind         byte     // ':' or '/'
	cmdCandidates   []string // command-name candidates shown at the ':' prompt
	cmdCandSel      int      // selected candidate index
	countBuf        string   // numeric motion prefix (e.g. "12" in "12j")
	lastCount       int      // count consumed by the current key press (0 = none)
	message         string
	msgError        bool
	desiredCol      int
	registers       map[rune][]string // named yank registers ('@' is the default)
	register        rune              // pending register from a `"` prefix (0 = none)
	scroll          int
	helpTop         int // first help line shown by helpView (help-mode scroll offset)
	size            term.Size
	search          string
	searchDir       int
	quit            bool
	mutated         bool              // set by applyEdits; used to leave visual mode after edits
	lastEdit        func(*Editor)     // last insert-like edit, replayed by `.`
	lastFind        selection.Motion  // last f/t/F/T motion, replayed by `Alt-.`
	typedBuf        string            // characters typed in the current insert, replayed by `.`
	splitMode       bool              // true when the regex prompt came from `S` rather than `s`
	viewSticky      bool              // true for sticky view mode (Z)
	promptHist      map[byte][]string // per-prompt-kind input history ('/' '?' ':' etc.)
	promptHistIdx   int               // selected history entry when browsing (-1 = live input)
	lastPickerKind  string            // reopenable picker kind for last_picker
	lastPickerItems []pickerItem

	// Macros (T23) and jumplist (T24).
	macros       map[rune][]term.Key
	recording    bool
	recordingReg rune
	macroBuf     []term.Key
	playing      bool
	jumps        []int
	jumpIdx      int

	// Two-character label jump (T25).
	labels      []ui.Label
	labelBuf    string
	labelActive bool

	// Window tree (T30/T31) and open-buffer list (Phase 4).
	wins       []*Window
	activeWin  *Window
	root       *winNode
	winPending bool
	buffers    []*buffer.Buffer
	bufferIdx  int

	// Popups, pickers and shell output (T34–T37, Helix pickers).
	popupTitle   string
	popupLines   []string
	pickerActive bool
	pickerQuery  string
	pickerKind   string
	pickerItems  []pickerItem
	pickerSel    int

	// Built-in Japanese input mode (IME panel).
	imeActive     bool
	imePrevMode   Mode
	imeInput      string              // romaji/preedit typed in IME mode
	imeCandidates []string            // conversion candidates
	imeCandSel    int                 // selected candidate index
	imeDict       map[string][]string // kana -> candidates (built-in + SKK-JISYO)

	// LSP integration (initialized by Run when a server is available).
	lspMu             sync.Mutex
	lspClient         lspClient
	lspVersion        int
	lspStatus         string
	lspDiags          map[int]string
	lspDiagList       []lsp.Diagnostic
	lspWorkspaceDiags map[string][]lsp.Diagnostic
	completions       []lsp.CompletionItem
	compSel           int
	lspDirty          bool
	lspChangeAt       time.Time
	lspResultCh       chan lspResult
	cfg               config.Config

	bindings    map[Mode][]keyBinding
	bindPending []term.Key
}

// newEditor wires a buffer and config into a ready-to-use editor.
func newEditor(b *buffer.Buffer, cfg config.Config) *Editor {
	e := &Editor{
		buf: b, sels: selection.New(0, 0), searchDir: 1,
		cfg: cfg, bindings: compileBindings(cfg),
		buffers: []*buffer.Buffer{b},
	}
	e.initWindows()
	return e
}

// New opens path (or an empty buffer when path is empty).
func New(path string) (*Editor, error) {
	var b *buffer.Buffer
	var err error
	if path != "" {
		b, err = buffer.Load(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				b = buffer.New("")
				b.SetPath(path)
			} else {
				return nil, err
			}
		}
	} else {
		b = buffer.New("")
	}
	return newEditor(b, config.Load()), nil
}

// NewBuffer creates an editor over in-memory text (useful for tests).
func NewBuffer(text string) *Editor {
	return newEditor(buffer.New(text), config.Load())
}

// NewWithConfig creates an editor with an explicit config (useful for tests).
func NewWithConfig(text string, cfg config.Config) *Editor {
	return newEditor(buffer.New(text), cfg)
}

func (e *Editor) Buffer() *buffer.Buffer             { return e.buf }
func (e *Editor) Selections() selection.SelectionSet { return e.sels }
func (e *Editor) Mode() Mode                         { return e.mode }
func (e *Editor) Quit() bool                         { return e.quit }
func (e *Editor) SetSize(s term.Size)                { e.size = s }

func (e *Editor) setMessage(msg string) {
	e.message = msg
	e.msgError = false
}

func (e *Editor) setError(msg string) {
	e.message = msg
	e.msgError = true
}

func (e *Editor) clearCount() {
	e.countBuf = ""
	e.lastCount = 0
}

// takeCount consumes the numeric prefix once per key press and remembers it
// for the command dispatched by that key. All built-in keys and named actions
// read the same value through countArg, so counts work for custom bindings too.
func (e *Editor) takeCount() int {
	if e.countBuf != "" {
		e.lastCount = e.count()
		e.countBuf = ""
	}
	return e.countArg()
}

// countArg returns the count for the currently executing command (1 by default).
func (e *Editor) countArg() int {
	if e.lastCount > 0 {
		return e.lastCount
	}
	return 1
}

// setMode transitions between modes, clearing one-shot key state and binding
// prefixes so a pending chord never leaks into the next mode.
func (e *Editor) setMode(m Mode) {
	if e.mode == m {
		return
	}
	e.mode = m
	e.bindPending = nil
	e.pending = ""
	e.clearCount()
	if m != ModeView {
		e.viewSticky = false
	}
	if m == ModeInsert {
		e.typedBuf = ""
		e.completions = nil
	}
	if e.mode == ModeIME && m != ModeIME {
		e.imeDeactivate()
	}
}

// takeRegister returns the pending register (default '@') and consumes the
// one-shot prefix.
func (e *Editor) takeRegister() rune {
	r := e.register
	if r == 0 {
		r = '@'
	}
	e.register = 0
	return r
}

// registerValues reads a register. The '/' register is the search register,
// kept in sync with e.search.
func (e *Editor) registerValues(reg rune) []string {
	if reg == '/' {
		if e.search == "" {
			return nil
		}
		return []string{e.search}
	}
	return e.registers[reg]
}

func (e *Editor) setRegisterValues(reg rune, values []string) {
	if reg == '/' {
		if len(values) > 0 {
			e.search = values[0]
		}
		return
	}
	if e.registers == nil {
		e.registers = make(map[rune][]string)
	}
	e.registers[reg] = values
}

func (e *Editor) clearRegister() { e.register = 0 }

// count returns the accumulated motion prefix (1 when none), capped at 9999.
func (e *Editor) count() int {
	if e.countBuf == "" {
		return 1
	}
	n := 0
	for _, r := range e.countBuf {
		n = n*10 + int(r-'0')
		if n > 9999 {
			return 9999
		}
	}
	if n < 1 {
		return 1
	}
	return n
}

// pushDigit accumulates a count digit, ignoring digits past the cap.
func (e *Editor) pushDigit(r rune) {
	if len(e.countBuf) >= 4 {
		return
	}
	e.countBuf += string(r)
	if e.count() > 9999 {
		e.countBuf = e.countBuf[:len(e.countBuf)-1]
	}
}

func (e *Editor) syncDesiredCol() {
	_, col := e.buf.LineCol(e.sels.Main().Head)
	e.desiredCol = col
}

// applyEdits applies a sorted, non-overlapping transaction and transforms all
// selections through it.
func (e *Editor) applyEdits(edits []buffer.Edit, coalesce bool) {
	if len(edits) == 0 {
		return
	}
	before := e.sels
	e.mutated = true
	e.buf.Apply(edits, coalesce)
	e.sels = e.sels.Translate(edits)
	e.buf.SetUndoMeta(undoMeta{before: before, after: e.sels})
	e.markLSPDirty()
}

// applyObject applies a TextObject to all selections.
func (e *Editor) applyObject(obj selection.TextObject) {
	e.sels = e.sels.Map(func(s selection.Selection) selection.Selection {
		return obj(e.buf, s)
	})
	e.syncDesiredCol()
}

// View builds the current render snapshot.
func (e *Editor) View(size term.Size) ui.View {
	contentH := visibleHeight(size)
	main := e.sels.Main()
	line, col := e.buf.LineCol(main.Head)
	if line < e.scroll {
		e.scroll = line
	}
	if line >= e.scroll+contentH {
		e.scroll = line - contentH + 1
	}
	if e.scroll < 0 {
		e.scroll = 0
	}

	lines := []string{}
	offsets := []int{}
	for i := 0; i < contentH; i++ {
		abs := e.scroll + i
		if abs < e.buf.LineCount() {
			lines = append(lines, e.buf.LineContent(abs))
			offsets = append(offsets, e.buf.LineStart(abs))
		}
	}
	ranges := make([]ui.Range, 0, e.sels.Len())
	for i, s := range e.sels.All() {
		ranges = append(ranges, ui.Range{Start: s.Start(), End: s.End(), Head: s.Head, Main: i == e.sels.MainIndex()})
	}

	var syntaxLines []string
	if e.cfg.Highlight {
		syntaxLines = make([]string, 0, e.buf.LineCount())
		for i := 0; i < e.buf.LineCount(); i++ {
			syntaxLines = append(syntaxLines, e.buf.LineContent(i))
		}
	}

	completion := e.completionLabels()
	completionSel := e.compSel
	if e.mode == ModeCommand && e.cmdKind == ':' {
		completion = e.cmdCandidates
		completionSel = e.cmdCandSel
	}

	v := ui.View{
		Lines:          lines,
		LineOffsets:    offsets,
		TopLine:        e.scroll,
		TotalLines:     e.buf.LineCount(),
		Width:          size.Cols,
		Height:         size.Rows,
		Selections:     ranges,
		Path:           displayPath(e.buf.Path()),
		Modified:       e.buf.Dirty(),
		Mode:           e.mode.String(),
		Cursor:         cursorStyle(e.mode),
		Message:        e.message,
		MsgError:       e.msgError,
		CurrentLine:    line,
		CurrentCol:     col,
		SelectionCount: e.sels.Len(),
		MainIndex:      e.sels.MainIndex(),
		Labels:         e.labels,
		PopupTitle:     e.popupTitle,
		PopupLines:     e.popupLines,
		Recording:      e.recordingLabel(),
		Diagnostics:    e.lspDiags,
		LSPStatus:      e.lspStatus,
		Completion:     completion,
		CompletionSel:  completionSel,
		NoHighlight:    !e.cfg.Highlight,
		RelativeLines:  e.cfg.RelativeLines,
		SyntaxLines:    syntaxLines,
		Whitespace: ui.Whitespace{
			Tab:      e.cfg.Whitespace.Tab,
			Space:    e.cfg.Whitespace.Space,
			EOL:      e.cfg.Whitespace.EOL,
			Trailing: e.cfg.Whitespace.Trailing,
		},
	}
	if e.mode == ModeCommand {
		prefix := ":"
		switch e.cmdKind {
		case '!':
			prefix = "!"
		case 'A':
			prefix = "Alt-!"
		case '|':
			prefix = "|"
		case 'T':
			prefix = "|>"
		case 'K':
			prefix = "$"
		}
		v.Prompt = prefix + e.cmdline
	} else if e.mode == ModeSearch {
		prompt := "/"
		switch e.cmdKind {
		case '?':
			prompt = "?"
		case 's':
			prompt = "s"
		case 'r':
			prompt = "r"
		}
		v.Prompt = prompt + e.cmdline
	} else if e.mode == ModeHelp {
		v = e.helpView(size)
	}
	if e.mode == ModeMatch {
		v.Message = "mm jump | mi ma inner/around | ms md mr surround"
	}
	if e.mode == ModeView {
		v.Message = "VIEW: z/c center t top b bottom m middle j/k scroll PgUp/PgDn page Esc exit"
	}
	if e.imeActive {
		e.applyIMEView(&v, size)
		return v
	}
	if len(e.wins) > 1 {
		// Reserve a one-cell ring around the split area for pane frames on
		// terminals large enough to show them; fall back to the unframed layout
		// when there is no room for both the frames and pane content.
		framed := size.Cols >= 12 && contentH >= 8
		root := ui.Rect{X: 0, Y: 0, W: size.Cols, H: contentH}
		if framed {
			root = ui.Rect{X: 1, Y: 1, W: size.Cols - 2, H: contentH - 2}
		}
		rects := map[*Window]ui.Rect{}
		layoutWindows(e.root, root, rects)
		for i, win := range e.wins {
			r := rects[win]
			if r.W <= 0 || r.H <= 0 {
				continue
			}
			p := e.paneFor(win, r, e.cfg.Highlight)
			if framed {
				p.Frame = true
				p.Title = strconv.Itoa(i+1) + " " + p.Path
			}
			v.Panes = append(v.Panes, p)
		}
		v.Path += " [" + strconv.Itoa(e.indexOfWindow(e.activeWin)+1) + "/" + strconv.Itoa(len(e.wins)) + "]"
	}
	return v
}

func displayPath(p string) string {
	if p == "" {
		return "[no name]"
	}
	if s, err := filepath.Abs(p); err == nil {
		if cwd, err := os.Getwd(); err == nil {
			if rel, err := filepath.Rel(cwd, s); err == nil && !strings.HasPrefix(rel, "..") {
				return rel
			}
		}
		p = s
	}
	if len(p) > 32 {
		parts := strings.Split(filepath.ToSlash(p), "/")
		if len(parts) >= 2 {
			return "…/" + strings.Join(parts[len(parts)-2:], "/")
		}
		return filepath.Base(p)
	}
	return p
}

// Render draws one frame to w (used by Run and by headless tests).
func (e *Editor) Render(r *ui.Renderer, size term.Size) error {
	return r.Draw(e.View(size))
}

// Run enters the alternate screen and processes input until quit.
func (e *Editor) Run(t *term.Terminal) error {
	t.SetAltEsc(e.cfg.AltEsc)
	if err := t.EnterAltScreen(); err != nil {
		return err
	}
	defer func() { _ = t.LeaveAltScreen() }()

	if sz, err := t.Size(); err == nil {
		e.size = sz
	}
	e.startLSP()
	defer e.stopLSP()

	r := ui.NewRenderer(t)
	defer r.Close()
	resizeCh, stopResize := term.NotifyResize()
	defer stopResize()
	keyCh := make(chan term.Key, 32)
	errCh := make(chan error, 1)
	go func() {
		for {
			k, err := t.ReadKey()
			if err != nil {
				errCh <- err
				return
			}
			keyCh <- k
		}
	}()

	for !e.quit {
		if sz, err := t.Size(); err == nil {
			e.size = sz
		}
		if err := e.Render(r, e.size); err != nil {
			return err
		}
		select {
		case <-resizeCh:
			// Loop top re-reads the size and renders immediately.
		case k := <-keyCh:
			e.HandleKey(k)
		case err := <-errCh:
			return err
		case n := <-e.lspEvents():
			e.handleLSPEvent(n)
		case res := <-e.lspResultCh:
			e.applyLSPResult(res)
		case <-e.lSPChangeTimer():
			e.flushLSPChange()
		}
	}
	return nil
}
