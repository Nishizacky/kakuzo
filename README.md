# kz

A small, **selection-first** terminal editor inspired by
[Kakoune](https://kakoune.org) and [Helix](https://helix-editor.com), written in
pure Go with **built-in LSP** — no plugins, one static binary for macOS, Linux,
and Windows. Syntax highlighting uses TextMate grammars (the same format as
VS Code), with textmate-go as the only external dependency.

```
kz [options] [file]
```

## Why selection-first?

Vim composes `operator + motion`. `kz` (like Kakoune and Helix) keeps a **set of
selections** as its primary state:

- Word motions (`w` / `b` / `e` and `W` / `B` / `E`) **extend** the selection in
  both normal and visual mode. Goto/navigation motions (`h` / `j` / `k` / `l`,
  arrows, `0` / `$`, `gg` / `ge` / `G`, `H` / `L`, `f` / `t`) are plain cursor
  movement in normal mode; press `v` for visual/select mode to make them
  extend the selection instead. Editing commands then act on the selection.
- Editing commands (`d`, `c`, `y`, `p`, `r`, ...) act on **all selections at
  once**.
- `;` collapses selections to cursors; `Alt-;` flips their direction.
- `s` / `S` run regular expressions inside selections; `&` aligns them;
  `Alt-s` splits them at newlines.
- Insert mode types at every selection head simultaneously.

The goal is a lightweight, easy-to-pick-up editor in the spirit of nano/micro —
not a heavyweight modal IDE.

## Features

- Helix-style selection-first editing with counts (`2w`, `12j`, `5l`).
- Multiple selections, registers, macros, a jump list, and two-letter labels.
- Regex selection / splitting / replacement, shell filtering and output
  insertion, comment toggling, and match mode for surround operations.
- Vertical and horizontal window splits, a fuzzy file picker, and a system
  clipboard bridge.
- Built-in LSP client (diagnostics, completion, hover, definition, references,
  rename, formatting) with no external dependencies.
- UTF-8, ANSI output, and raw terminal handling implemented with the standard
  library on every platform.
- Colors follow the terminal emulator's theme: only standard ANSI SGR
  attributes and the eight base palette colors are used (no 256-color or
  truecolor overrides). The mode badge changes color by mode — normal is blue,
  insert is green, visual/select is magenta. Everything after the badge (cursor
  position, diagnostics, LSP status, file name) uses a fixed black background
  with bright gray text, so it stays unobtrusive and never inherits the badge
  color. The cursor shape changes too:
  a reverse-video **block** in normal mode, a thin vertical **bar** in insert
  mode, and the same bar over an underlined selection in visual/select mode.
  The bar is the terminal's own caret, positioned on the boundary between two
  characters, so it never covers a glyph.
- Syntax highlighting with TextMate grammars (VS Code compatible) via
  [textmate-go](https://github.com/eugenioenko/textmate-go): keywords, strings,
  numbers, comments, functions, types, variables, operators, punctuation and
  markup are all styled from a terminal palette. 124 bundled grammars, selected
  by filename; unknown types render plain. Set `highlight = false` for plain text.
- Line numbers in the gutter, right-aligned so they never overlap the file
  text. Set `relative_lines = true` to show each line's distance from the
  cursor instead (the cursor line keeps its absolute number).
- Optional whitespace visualisation (tabs, spaces, line breaks) via
  `[whitespace]` config; disabled by default so rendering is unchanged.

## Build

Requires Go 1.27 or newer. Built with `CGO_ENABLED=0`; the only dependencies
are `textmate-go` and its `regexp2` fork for syntax highlighting.

```sh
go build -o kz .          # native binary
./build.sh                # kz plus cross-compiled binaries in dist/
```

`build.sh` produces `kz-{darwin,linux}-{arm64,amd64}` and
`kz-windows-amd64.exe`.

## Usage

```
kz                 # empty buffer
kz file.go         # open a file
kz --no-lsp file   # disable language servers for this session
kz --config-defaults  # print a config.toml filled with all built-in defaults
kz --version
```

`--config-defaults` (also `--print-config`) writes a ready-to-use config file
to stdout, generated directly from the built-in defaults. Redirect it to get
started: `kz --config-defaults > ~/.config/kz/config.toml`.

Press `F1` or type `:help` at any time to see the in-editor keymap. Scroll it
with `j`/`k`, arrows, `PgUp`/`PgDn` (or `Space`), `gg`/`G` (or `Home`/`End`);
press `?`, `q`, `Enter` or `Esc` to close. Type `?` in normal mode for a
backward regex search, or `Ctrl+q` to quit. `Ctrl+c` toggles comments.

### Keymap

| Keys | Action |
| --- | --- |
| Goto/navigation motions | plain cursor movement in normal mode; extend selection in visual mode |
| `h j k l`, arrows | character / visual line (keeps desired column) |
| `[n]<motion>` | repeat a motion `n` times (`2w`, `3e`, `2b`, `12j`, `5l`, `2x`) |
| `w b e`, `W B E` | next/previous word start, word end, WORD equivalents — extend selection in both modes |
| `0 $`, `Home End` | line start / line end |
| `gg`, `ge`, `G` | file start, file end, file end |
| `H`, `L` | screen top / screen bottom |
| `f t F T <char>` | find character (forward/backward, inclusive/exclusive) |
| `x`, `X`, `%` | select whole lines, only the current line, whole file |
| `;`, `Alt-;` | collapse to cursors, flip selection direction |
| `v` | visual selection mode (`v` or `Esc` to leave; editing returns to normal) |
| `gs`, `gC`, `*` | split into characters, copy to next match, select all matches |
| `s<regex>`, `S<regex>` | select matches inside selections / split at matches |
| `Alt-r` | replace all selections with literal text (one undo step) |
| `&`, `Alt-s` | align selections / split selections at newlines |
| `C`, `Alt-C`, `,`, `Alt-,` | duplicate to next/previous suitable line, drop main selection |
| `)`, `(`, `Alt-)`, `Alt-(` | rotate main selection / rotate selection contents |
| `~`, `` ` ``, `` Alt-` `` | toggle / lowercase / uppercase selection text |
| `/pattern`, `?pattern`, `n`, `N` | forward/backward regex search, next/previous match |
| `vi<obj>`, `va<obj>` | inner / around text object (`w W l ( { [ < " ' \``) |
| `i`, `a`, `I`, `A` | insert at selection start/end, first non-space, line end |
| Insert-mode caret moves | arrows, `Home`/`End`, `PgUp`/`PgDn` move the caret without leaving insert (nano-style); `Ctrl-a`/`Ctrl-e` line start/end, `Ctrl-Home`/`Ctrl-End` file start/end, `Ctrl-`/`Alt-`arrows by word |
| `o`, `O` | open a line below / above |
| `d`, `c`, `y`, `p`, `P` | delete, change, yank, paste after/before (delete/change auto-yank) |
| `Alt-d`, `Alt-c` | delete / change without updating the yank register |
| `"a y`, `"a p` | yank into / paste from a named register (`@` default, `/` search) |
| `Space y`, `Space p` | copy yanks to / paste from the system clipboard |
| `r<char>`, `R` | replace with a character / with yanked text |
| `J`, `>`, `<` | join lines, indent, dedent |
| `u`, `U`, `.`, `Alt-.` | undo, redo, repeat last insert, repeat last find |
| `Ctrl-a`, `Ctrl-x`, `"#` | increment/decrement numbers; `"#` gives 1, 2, 3, ... |
| `Q`, `q` | record / replay a macro |
| `Ctrl-s`, `Ctrl-o`, `Ctrl-i`, `gw` | save a jump, older/newer jump, label jump |
| `m` | match mode: `mm` jump, `mi`/`ma` inner/around, `ms`/`md`/`mr` surround |
| `Ctrl+c` | comment / uncomment selected lines |
| `Ctrl-w` | split-window menu: `nv ns s v h j k l w q o HJKL t` |
| `Space f` | fuzzy file picker (`Ctrl-v` / `Ctrl-s` open in a split) |
| `:sh`, `!`, `Alt-!`, `\|`, `Alt-\|` | shell output, insert output, filter selections |
| `F1`, `:help` | open help; `j/k`/arrows or `PgUp`/`PgDn` scroll, `gg`/`G` or `Home`/`End` jump, `?`/`q`/`Enter`/`Esc` close |
| `Esc`, `Ctrl+q` | close prompt, quit |

### Commands

`:w [path]`, `:w!`, `:o [!] <path>` (alias `:open`), `:q`, `:q!`,
`:wq` / `:write-quit`, `:vs [!] <path>`, `:hs [!] <path>`, `:sh <cmd>`,
`:insert-output <cmd>`, `:append-output <cmd>`, `:pipe <cmd>`,
`:pipe-to <cmd>`, `:format`, `:rename <name>`, `:help`.

Typing `:` opens a command prompt with a menu of matching commands. The list
narrows as you type; use `Up`/`Down` to pick an entry and `Tab` to complete it
(and add a space for arguments), then `Enter` to run it.

## Built-in LSP

`kz` detects the file type and launches a matching language server if its
executable is on `PATH`:

| Extension | Server |
| --- | --- |
| `.go` | `gopls` |
| `.rs` | `rust-analyzer` |
| `.py` | `pyright-langserver --stdio` |
| `.ts`, `.tsx`, `.js`, `.jsx` | `typescript-language-server --stdio` |
| `.c`, `.h`, `.cpp`, `.hpp` | `clangd` |
| `.lua`, `.sh`, `.json` | `lua-language-server`, `bash-language-server`, `vscode-json-languageserver` |

Features: diagnostics, completions, hover, goto definition, references, rename,
and formatting. JSON-RPC 2.0 framing is implemented in-tree; requests run
asynchronously so typing never blocks on the server.

## Configuration

`~/.config/kz/config.toml` (legacy `config.json` is merged first; TOML wins on
conflict, and `XDG_CONFIG_HOME` is respected):

```toml
tab_size = 4
no_lsp = false
alt_esc = false   # true: ESC + printable rune becomes Alt+rune (macOS Option)
highlight = true  # false: render every file type as plain text
relative_lines = false  # true: gutter shows distance from the cursor

# Leave the glyphs empty (the default) to keep rendering untouched.
[whitespace]
tab = "→"         # glyph for a tab (empty = native expansion)
space = "·"       # glyph for a space
eol = "↵"        # glyph at the end of a line that has a newline
trailing = false  # true: mark only trailing spaces

[servers]
".go" = ["gopls"]
".zz" = ["python3", "/path/to/fake_lsp.py"]

[keys.insert]
"jk" = "normal"        # leave insert mode without Esc
"<c-s>" = "save"

[keys.normal]
"Q" = "quit"
"Z" = "help"

[keys."*"]             # every mode
"<c-q>" = "quit!"
```

### Keybindings

`[keys.<mode>]` maps a key sequence to an action name. Modes are `normal`,
`visual`, `insert`, `command`, `search`, `help`, `match`, and `*` (all modes).
Custom bindings take precedence over built-in keys. In insert mode, printable
prefixes stay pending only until the next key: with `jk = "normal"`, typing
`j` then `x` inserts `jx`, while `j` then `k` exits insert mode.

Sequences are plain runes plus named keys in angle brackets: `<esc>`,
`<enter>`, `<tab>`, `<backspace>`, `<delete>`, `<up>`, `<down>`, `<left>`,
`<right>`, `<home>`, `<end>`, `<pgup>`, `<pgdn>`, `<space>`, `<lt>`,
`<c-a>`…`<c-z>`, `<c-space>`, and `<a-x>` / `<m-x>` for Alt — for example
`"jj"`, `"<c-s>"`, `"<esc>u"`, `"<a-;>"`, `"<a-\`>"`. Alt works out of the box
on Kitty/CSI-style terminals; set `alt_esc = true` for terminals that send
ESC + printable rune (macOS Option-as-Alt).

Actions: `normal`, `visual`, `quit`, `quit!`, `save`, `save-quit`, `help`,
`command`, `search`, `search-backward`, `undo`, `redo`, `repeat`, `delete`,
`change`, `yank`, `paste`, `paste-before`, `collapse`, `flip`, `select-line`,
`select-all`, `split`, `select-matches`, `copy-next-match`, `find-next`,
`find-prev`, `insert`, `append`, `insert-line-start`, `insert-line-end`,
`open-line-below`, `open-line-above`, `completion`, `definition`, `hover`,
`references`, `format`, `left`, `right`, `up`, `down`, `word-next`,
`word-prev`, `line-start`, `line-end`, `file-start`, `file-end`.

Set `KZ_NO_LSP=1` to disable LSP for a session.

## Architecture

- `main.go` → `internal/editor` (event loop, keymap, commands, help, LSP) →
  `internal/buffer`, `internal/selection`, `internal/term`, `internal/ui`,
  `internal/lsp`, `internal/config`.
- `Editor.Run` is a single-threaded event loop. All editor state changes stay
  there; LSP goroutines return results through a channel.
- Buffer edits go through `Editor.applyEdits`, which translates selections,
  stores undo metadata, and schedules `didChange` notifications.
- The window tree in `internal/editor/windows.go` mirrors its active window in
  the editor's `buf`/`sels`/`scroll` fields.
- Terminal input shares one UTF-8/ANSI decoder on all platforms; OS-specific
  files only implement raw mode, terminal size, and restore.
- `internal/ui/highlight.go` keeps one textmate-go grammar registry and an
  incrementally tokenized `Document` per file path. `Editor.View` passes the
  full buffer lines so multi-line constructs (block comments, docstrings) stay
  correct; token categories map to standard ANSI styles.

## Tests

All tests are headless (no PTY required):

```sh
go vet ./...
go test -race ./... -timeout 60s
for os in darwin linux windows; do GOOS=$os CGO_ENABLED=0 go build ./...; done
```

## License

[MIT](LICENSE) — see the LICENSE file for details.
