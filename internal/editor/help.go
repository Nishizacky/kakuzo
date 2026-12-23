package editor

import (
	"fmt"
	"sort"

	"kakuzo/internal/term"
	"kakuzo/internal/ui"
)

var helpLinesBase = []string{
	"  kz — selection-first editor (Helix-inspired, pure Go, built-in LSP)",
	"",
	"  MOTIONS (goto: move in normal, extend in v) SELECTIONS",
	"    [n]h j k l, arrows  char / line         ;      collapse to cursors",
	"    w b e  W B E       word / WORD (always extends) Alt-; flip direction",
	"    0 $ / Home End     line start/end       x / X  select line(s)",
	"    insert: arrows/Home/End/PgUp/PgDn move the caret, stay in insert",
	"    insert: Ctrl-a/e line start/end, Ctrl-Home/End file start/end",
	"    gg / ge G          file start / end     %      select whole file",
	"    H  L               screen top/bottom    gs     split into chars",
	"    f t F T <char>     find char            gC     copy to next match",
	"                                            *      select all matches",
	"                                            v      visual selection mode",
	"  TEXT OBJECTS                             n N    next / prev match",
	"    vi<obj> / va<obj>  inner / around       / ?    search fwd / back",
	"    obj: w W l ( { [ < \" ' `                :      command prompt",
	"",
	"  EDITING (all selections at once)",
	"    i a I A            insert before / after / first non-space / line end",
	"    o O                open line below / above",
	"    d c y              delete, change, yank (d/c auto-yank)",
	"    Alt-d Alt-c        delete / change without yanking",
	"    p P                paste after / before",
	"    Space y / p        system clipboard copy / paste",
	"    r<char>            replace selection with char",
	"    u U                undo / redo            .    repeat last insert",
	"    Alt-.              repeat last f/t/F/T motion",
	"",
	"  SELECTION OPS / REGEX",
	"    s <regex>          select matches within selections",
	"    S <regex>          split selections at matches",
	"    Alt-r              replace all selections with literal text",
	"    &                  align selections to the furthest column",
	"    Alt-s              split selections at newlines",
	"    C / Alt-C          copy cursor to next / prev suitable line",
	"    , / Alt-,          drop the main selection",
	"    ) (                rotate main selection forward / back",
	"    Alt-) Alt-(        rotate selection contents forward / back",
	"    ~ ` Alt-`          toggle / lower / upper case",
	"",
	"  EDIT / REPEAT / JUMP",
	"    R                  replace selections with yanked text",
	"    J  >  <            join lines, indent, dedent",
	"    Ctrl-a / Ctrl-x    increment / decrement numbers (\"# = sequence)",
	"    Q / q              record / replay a macro",
	"    Ctrl-s / o / i     save position, older / newer jump",
	"    gw <2 chars>       jump to a labelled word",
	"    m                  match mode: mm mi ma ms md mr",
	"    Ctrl+c             comment / uncomment lines",
	"",
	"  WINDOWS / SHELL",
	"    Ctrl-w             menu: nv ns s v h j k l w q o HJKL t",
	"    :vs / :hs          open file in vertical / horizontal split",
	"    Space f            fuzzy file picker (Ctrl-v / Ctrl-s to split)",
	"    :sh <cmd>          show command output in a popup",
	"    ! / Alt-!          insert command output at selections",
	"    | / Alt-|          filter selections / show filter output",
	"",
	"  LSP (built in, no plugins)",
	"    Ctrl+Space         completions (in insert mode)",
	"    Tab / Enter        accept completion",
	"    gd  gh  gr         definition, hover, references",
	"    :format  :rename <name>",
	"",
	"  COMMANDS",
	"    :w  :o  :q  :q!  :wq / :write-quit  :vs  :hs  :sh  :pipe  :help",
	"    : shows matching commands; Up/Down select, Tab completes; Enter runs",
	"    F1 / :help open help; Ctrl+q quits; Ctrl+c comments",
	"",
	"  CONFIG  ~/.config/kz/config.toml  (e.g. [keys.insert] jk = \"normal\")",
	"    [whitespace] tab/space/eol glyphs, trailing = only trailing spaces",
	"",
	"  Scroll: j/k or arrows, PgUp/PgDn (page), gg/G (top/bottom).",
	"  Press ?, q, Enter or Esc to close this help.",
}

// helpLines is generated in init from helpLinesBase plus the static command
// registry, so every Helix-compatible action name has a documented F1 entry.
var helpLines []string

func buildHelpLines() []string {
	lines := append([]string(nil), helpLinesBase...)
	lines = append(lines,
		"",
		"  STATIC COMMANDS (Helix names; bind in [keys.<mode>] or run at ':')",
	)
	cmds := append([]commandDef(nil), staticCommands...)
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].name < cmds[j].name })
	for _, c := range cmds {
		lines = append(lines, fmt.Sprintf("    %-30s %s", c.name, c.doc))
	}
	return lines
}

// openHelp enters help mode from the top every time it is invoked.
func (e *Editor) openHelp() {
	e.mode = ModeHelp
	e.helpTop = 0
	e.pending = ""
	e.clearCount()
}

// helpClamp bounds a help scroll offset so the viewport always stays inside
// the available help lines, even when the terminal is taller than the help.
func helpClamp(top, contentH int) int {
	if contentH < 1 {
		contentH = 1
	}
	max := len(helpLines) - contentH
	if max < 0 {
		max = 0
	}
	if top < 0 {
		return 0
	}
	if top > max {
		return max
	}
	return top
}

// helpScroll moves the help viewport by delta lines.
func (e *Editor) helpScroll(delta int) {
	e.helpTop = helpClamp(e.helpTop+delta, visibleHeight(e.size))
}

func (e *Editor) helpView(size term.Size) ui.View {
	contentH := size.Rows - 2
	if contentH < 1 {
		contentH = 1
	}
	top := helpClamp(e.helpTop, contentH)
	lines := make([]string, 0, contentH)
	for i := top; i < top+contentH && i < len(helpLines); i++ {
		lines = append(lines, helpLines[i])
	}
	return ui.View{
		Lines:       lines,
		TopLine:     top,
		TotalLines:  len(helpLines),
		Width:       size.Cols,
		Height:      size.Rows,
		Path:        "kz help",
		Mode:        "HELP",
		Message:     "j/k arrows PgUp/PgDn scroll, gg/G top/bottom, q Enter Esc close",
		CurrentLine: top,
		CurrentCol:  0,
	}
}
