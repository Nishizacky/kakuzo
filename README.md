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

- Goto/navigation motions (`h` / `j` / `k` / `l`, arrows, `w` / `b` / `e` and
  `W` / `B` / `E`, `0` / `$`, `gg` / `ge` / `G`, `H` / `L`, `f` / `t`) are plain
  cursor movement in normal mode (no selection underline). Press `v` for
  visual/select mode to make them select instead; word motions there select
  only the single chunk just traversed, not a growing span from the anchor.
  Editing commands then act on the selection.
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
- Vertical and horizontal window splits with framed borders and an
  active-window highlight, a fuzzy file picker, and a system clipboard bridge.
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
  mode, and the same bar over a reverse-highlighted selection head in
  visual/select mode. Selection text is underlined, but empty lines and the
  cursor cell never are. The bar is the terminal's own caret, positioned on the
  boundary between two characters, so it never covers a glyph.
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

Every key below maps to a named Helix-style static command (shown in parentheses).
You can rebind any of those names in `config.toml`, run them at the `:` prompt,
or pick them from the `command_palette`.

| Keys | Helix command / Action |
| --- | --- |
| Goto/navigation motions | plain cursor movement in normal mode; extend selection in visual mode |
| `h j k l`, arrows | `move_char_left`, `move_char_right`, `move_line_up`, `move_line_down` (keeps desired column) |
| `[n]<motion>` | repeat a motion `n` times (`2w`, `3e`, `2b`, `12j`, `5l`, `2x`) |
| `w b e`, `W B E` | `move_next_word_start`, `move_prev_word_start`, `move_next_word_end`, `move_prev_word_end` — plain movement in normal mode; in visual mode select only the last traversed chunk |
| `0 $`, `Home End` | `goto_line_start`, `goto_line_end` |
| `gg`, `ge`, `G` | `goto_file_start`, `goto_last_line`/`goto_file_end`; `G` with a count is `goto_line` |
| `g` mode | `gt`/`gc`/`gb` window top/center/bottom, `gy`/`gi` type-def/implementation, `gn`/`gp` next/prev buffer, `g|` column (with count), `g` goto helpers |
| `H`, `M`, `L` | `goto_window_top`, `goto_window_center`, `goto_window_bottom` |
| `PgUp`, `PgDn`, `Ctrl-b`, `Ctrl-f` | `page_up`, `page_down` (full page); `Ctrl-u`/`Ctrl-d` half page (`page_cursor_half_up/down`) |
| `z`, `Z` | view mode: `z`/`c` center, `t` top, `b` bottom, `m` middle, `j`/`k` scroll, `Esc` exit (`Z` sticky) |
| `[`/`]` mode | `]d`/`[d` next/previous diagnostic, `]D`/`[D` last/first diagnostic, `]p`/`[p` next/previous paragraph, `]Space`/`[Space` newline below/above |
| `f t F T <char>` | `find_next_char`, `find_till_char`, `find_prev_char`, `till_prev_char` |
| `x`, `X`, `%` | `select_line`, `select_current_line`, `select_all` |
| `;`, `Alt-;` | `collapse_selection`, `flip_selections` |
| `v` | `visual` selection mode (`v` or `Esc` to leave; editing returns to normal) |
| `gs`, `gC`, `*` | `split`, `copy_next_match`, `search_selection` |
| `s<regex>`, `S<regex>` | `select_regex`, `split_selection` |
| `Alt-r` | `replace` all selections with literal text (one undo step) |
| `&`, `Alt-s` | `align_selections`, `split_selection_on_newline` |
| `C`, `Alt-C`, `,`, `Alt-,` | `copy_selection_on_next_line`, `copy_selection_on_prev_line`, `remove_main_selection` |
| `)`, `(`, `Alt-)`, `Alt-(` | `rotate_main_selection`, rotate selection contents |
| `~`, `` ` ``, `` Alt-` `` | `switch_case`, `switch_to_lowercase`, `switch_to_uppercase` |
| `/pattern`, `?pattern`, `n`, `N` | `search`, `rsearch`, `search_next`, `search_prev` (visual mode: `extend_search_next` / `extend_search_prev`) |
| `vi<obj>`, `va<obj>` | inner / around text object (`w W l ( { [ < " ' \``) |
| `i`, `a`, `I`, `A` | insert at selection start/end, first non-space, line end |
| `Insert-mode caret moves` | arrows, `Home`/`End`, `PgUp`/`PgDn` move the caret without leaving insert (nano-style); `Ctrl-a`/`Ctrl-e` line start/end, `Ctrl-Home`/`Ctrl-End` file start/end, `Ctrl-`/`Alt-`arrows by word |
| Insert-mode edits | `Ctrl-x` completion, `Ctrl-r<char>` insert register, `Ctrl-w`/`Alt-Backspace` delete word backward, `Alt-d`/`Alt-Delete` delete word forward, `Ctrl-u`/`Ctrl-k` kill to line start/end, `Ctrl-d` delete char forward, `Ctrl-j` newline, `Ctrl-s` commit undo checkpoint |
| `o`, `O` | `open_line_below`, `open_line_above` |
| `d`, `c`, `y`, `p`, `P` | `delete_selection`, `change_selection`, `yank`, `paste_after`, `paste_before` (delete/change auto-yank) |
| `Alt-d`, `Alt-c` | `delete_selection_noyank`, `change_selection_noyank` |
| `"a y`, `"a p`, `Space y`, `Space p` | named register / system clipboard yank and paste |
| `r<char>`, `R` | `replace` with a character / `replace_with_yanked` |
| `J`, `>`, `<` | `join_selections`, `indent`, `unindent` |
| `Ctrl-a`, `Ctrl-x` | `increment`, `decrement` numbers (`"#` gives 1, 2, 3, ...) |
| `u`, `U`, `.`, `Alt-.` | `undo`, `redo`, `repeat`, repeat last find |
| `Q`, `q` | `record_macro`, `replay_macro` |
| `Ctrl-s`, `Ctrl-o`, `Ctrl-i`, `gw` | save a jump, older/newer jump, label jump |
| `m` | match mode: `mm` jump, `mi`/`ma` inner/around, `ms`/`md`/`mr` surround |
| `Ctrl+c` | `toggle_comments` on selected lines |
| `Ctrl-w` | single-key split-window menu: `s v h j k l w q HJKL t`; actions `jump_view_*`, `swap_view_*`, `rotate_view`, `transpose_view` |
| `Space` mode | `f`/`F` file picker, `b` buffer picker, `j` jumplist picker, `k` hover, `s`/`S` document/workspace symbol picker, `d`/`D` diagnostics pickers, `r` rename, `a` code action, `h` select references, `'` last picker, `c`/`C` line/block comments, `p`/`P`/`y`/`Y`/`R` clipboard ops, `/` global search, `?` command palette |
| `Space f` | `file_picker` (`Ctrl-v` / `Ctrl-s` open in a split) |
| `_`, `Alt-x`, `Alt-J`, `K`, `Alt-K` | `trim_selections`, `shrink_to_line_bounds`, `join_selections_space`, `keep_selections`, `remove_selections` |
| `=`, `Alt-|` | `format_selections`, `shell_pipe_to` |
| `]`/`[` | diagnostics/paragraph/newline unimpaired motions (see `F1` help) |
| Picker keys | `Up`/`Down`, `Ctrl-p`/`Ctrl-n`, `Shift-Tab`, `PgUp`/`PgDn`, `Ctrl-u`/`Ctrl-d`, `Home`/`End`, `Enter`, `Esc`/`Ctrl-c` |
| `:sh`, `!`, `Alt-!`, `\|`, `Alt-\|` | `shell_insert_output`, `shell_append_output`, `shell_pipe`, `shell_pipe_to` (`Alt-\|`) |
| `F1`, `:help` | open help; `j/k`/arrows or `PgUp`/`PgDn` scroll, `gg`/`G` or `Home`/`End` jump, `?`/`q`/`Enter`/`Esc` close |
| `Esc`, `Ctrl+q` | close prompt, quit |

Split windows each have their own frame: inactive panes use a faint
single-line border, while the active pane uses a bold double-line border with
a numbered title so the boundary and focused window are always clear.

### Commands

`:w [path]`, `:w!`, `:o [!] <path>` (alias `:open`), `:q`, `:q!`,
`:wq` / `:write-quit`, `:vs [!] <path>`, `:hs [!] <path>`, `:sh <cmd>`,
`:insert-output <cmd>`, `:append-output <cmd>`, `:pipe <cmd>`,
`:pipe-to <cmd>`, `:format`, `:rename <name>`, `:help`,
`:global-search <pattern>`, `:keep-selections <regex>`,
`:remove-selections <regex>`, `:merge-selections`,
`:merge-consecutive-selections`, `:workspace-symbol <query>`,
`:bn`, `:bp`, `:buffers`, `:command-palette`,
`:select-textobject-inner <obj>`, `:select-textobject-around <obj>`,
`:surround-add <char>`, `:surround-delete <char>`,
`:surround-replace <from><to>`.

Typing `:` opens a command prompt with a menu of matching commands (typable
commands plus every Helix-style static command from the registry). The list
narrows as you type; use `Up`/`Down` to pick an entry and `Tab` to complete it
(and add a space for arguments), then `Enter` to run it. The prompt also keeps
per-kind history (`Ctrl-p`/`Ctrl-n` or `Up`/`Down` when no candidates are
shown) and word/line editing (`Ctrl-a`/`Ctrl-e`, `Ctrl-w`, `Ctrl-u`, `Ctrl-k`).
The full list of static commands and their descriptions is shown in `F1` help.

Helix compatibility covers the commands in the upstream keymap except
tree-sitter-dependent syntactic motions/objects (kz has no tree-sitter
dependency) and DAP/debugging; those names simply are not registered.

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

Features: diagnostics, completions, hover, goto definition/declaration/type
definition/implementation, references, code actions, signature help, workspace
symbols, rename, and document/range formatting. JSON-RPC 2.0 framing is
implemented in-tree; requests run asynchronously so typing never blocks on the
server. Static commands such as `goto_definition`, `code_action`,
`rename_symbol`, `format_selections`, `workspace_symbol_picker` and
`diagnostics_picker` expose these features from keybindings, `:` and `F1`.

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
"<c-g>" = "ime"        # open the Japanese IME panel

[keys.ime]
"<enter>" = "ime_insert"       # commit and keep composing
"<esc>" = "ime_quit"           # close without inserting
"<c-o>" = "ime_insert_quit"    # commit and close

[keys."*"]             # every mode
"<c-q>" = "quit!"
```

### Keybindings

`[keys.<mode>]` maps a key sequence to an action name. Modes are `normal`,
`visual`, `insert`, `ime`, `command`, `search`, `help`, `match`, `view`, and `*`
(all modes).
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

Actions: every Helix-style static command in the registry (see `F1` help),
for example `move_char_left`, `move_char_right`, `move_line_up`,
`move_line_down`, `move_next_word_start`, `move_prev_word_start`,
`goto_line_start`, `goto_file_start`, `goto_window_center`, `select_all`,
`collapse_selection`, `delete_selection`, `delete_selection_noyank`,
`change_selection`, `yank`, `paste_after`, `paste_before`, `indent`,
`unindent`, `join_selections`, `toggle_comments`, `select_regex`,
`split_selection`, `keep_selections`, `merge_selections`, `global_search`,
`buffer_next`, `buffer_picker`, `command_palette`, `goto_definition`,
`goto_reference`, `code_action`, `rename_symbol`, `format_selections`,
`diagnostics_picker`, `symbol_picker`,
`select_references_to_symbol_under_cursor`, `goto_line`,
`goto_first_nonwhitespace`, `trim_selections`, `join_selections_space`,
`shell_pipe_to`, `shell_keep_pipe`, `align_view_center`,
`select_textobject_inner`, `surround_add`, `jump_view_left`,
`goto_next_diag`. The original short kz action names (`normal`, `visual`,
`quit`, `save`, `undo`, `redo`, `definition`, `format`, `left`, `right`,
`word-next`, ...) remain supported as aliases.

### Built-in Japanese input (IME)

`:ime` (or a configured binding such as `<c-g> = "ime"`) opens the built-in
Japanese input panel: the main buffer stays in the upper half, while the lower
half splits into a **buffer preview** on the left (showing the selected
candidate inserted at the cursor) and a **conversion candidate list** on the
right. Type romaji to compose; `Tab` / `Ctrl-n` and `Ctrl-p` move through
candidates, `Backspace` deletes preedit characters.

Three control flows are available as commands and configurable `[keys.ime]`
bindings: `ime_insert` (`Enter`, commit and keep composing), `ime_quit` (`Esc`,
close without inserting), and `ime_insert_quit` (`Ctrl-o`, commit and close).
`toggleIME` / `ime` switches the panel on and off.

Conversion is pure Go (romaji → kana plus a small starter dictionary) with no
OS IME API, CGO, or external libraries, so it works on a bare TTY. Drop an SKK
`SKK-JISYO` file into `~/.config/kz/` (or `$XDG_CONFIG_HOME/kz/`) for a full
`kana /candidate1;candidate2;/` dictionary.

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
