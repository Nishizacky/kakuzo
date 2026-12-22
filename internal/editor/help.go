package editor

import (
	"kakuzo/internal/term"
	"kakuzo/internal/ui"
)

var helpLines = []string{
	"  kz — selection-first editor (Helix-inspired, pure Go, built-in LSP)",
	"",
	"  MOTIONS (extend in visual mode)         SELECTIONS",
	"    [n]h[l][j][k]      plain move in normal   ;      collapse to cursors",
	"    w b e  W B E       word / WORD          Alt-;  flip direction",
	"    0 $ / Home End     line start/end       x / X  select line(s)",
	"    gg  G              file start/end       %      select whole file",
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
	"  Press ?, q, Enter or Esc to close this help.",
}

func (e *Editor) helpView(size term.Size) ui.View {
	contentH := size.Rows - 2
	if contentH < 1 {
		contentH = 1
	}
	lines := make([]string, 0, contentH)
	for i := 0; i < contentH; i++ {
		if i < len(helpLines) {
			lines = append(lines, helpLines[i])
		}
	}
	return ui.View{
		Lines:       lines,
		TopLine:     0,
		TotalLines:  len(helpLines),
		Width:       size.Cols,
		Height:      size.Rows,
		Path:        "kz help",
		Mode:        "HELP",
		Message:     "? q Enter Esc: close help",
		CurrentLine: 0,
		CurrentCol:  0,
	}
}
