# kz

A small, dependency-free, **selection-first** terminal editor inspired by
[Kakoune](https://kakoune.org) and [Helix](https://helix-editor.com), written in
pure Go with **built-in LSP** — no plugins, no external modules, one static
binary for macOS, Linux, and Windows.

```
kz [options] [file]
```

## Why selection-first?

Vim composes `operator + motion`. `kz` (like Kakoune and Helix) keeps a **set of
selections** as its primary state:

- Motions **extend** the selection instead of moving an isolated cursor. In
  normal mode `h` / `j` / `k` / `l` (and the arrow keys) are plain cursor
  movement; in visual mode they extend the selection.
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
  insert is green, visual/select is magenta.
- Optional whitespace visualisation (tabs, spaces, line breaks) via
  `[whitespace]` config; disabled by default so rendering is unchanged.

## Build

Requires Go 1.27 or newer. The module has **no dependencies** and is built with
`CGO_ENABLED=0`.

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

Press `F1` or type `:help` at any time to see the in-editor keymap. Type `?`
for a backward regex search, or `Ctrl+q` to quit. `Ctrl+c` toggles comments.

### Keymap

| Keys | Action |
| --- | --- |
| `h j k l`, arrows | plain cursor movement in normal mode; extend selection in visual mode (keeps desired column) |
| `[n]<motion>` | repeat a motion `n` times (`2w`, `3e`, `2b`, `12j`, `5l`, `2x`) |
| `w b e`, `W B E` | next/previous word start, word end, and WORD equivalents |
| `0 $`, `Home End` | line start / line end |
| `gg`, `G`, `H`, `L` | file start, file end, screen top, screen bottom |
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
| `F1`, `:help`, `Esc`, `Ctrl+q` | help, close prompt, quit |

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

## Tests

All tests are headless and use the standard library only:

```sh
go vet ./...
go test -race ./... -timeout 60s
for os in darwin linux windows; do GOOS=$os CGO_ENABLED=0 go build ./...; done
```

## License

[MIT](LICENSE) — see the LICENSE file for details.
