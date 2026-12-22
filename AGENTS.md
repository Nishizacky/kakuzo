# AGENTS.md

## Project intent
- Selection-first editing inspired by Helix/Kakoune, but the goal is a **lightweight, easy-to-pick-up editor in the spirit of nano/micro**, not a heavyweight modal IDE. Favor a small, approachable keymap and feature set over adding complex workflows.

## Hard constraints
- Pure Go, standard library only: `go.mod` has no `require` entries and `go list -m all` must print only `kakuzo`. No external dependencies, no plugins, no CGO (`CGO_ENABLED=0`).
- Go module is `kakuzo`; the built binary/command is `kz` (Go 1.27 in `go.mod`).
- Raw terminal support on macOS, Linux and Windows uses stdlib `syscall` only (no term libraries).

## Commands
- `go build -o kz .` builds the native static binary; `./build.sh` rebuilds `kz` with `-trimpath -ldflags="-s -w"` and cross-compiles darwin/linux (arm64, amd64) and windows/amd64 into `dist/`. `dist/` is a build artifact.
- Full verification: `go vet ./... && go test -race ./... -timeout 60s`.
- Focused: `go test ./internal/editor -run TestSelectionFirstDelete -v`, `go test ./internal/config ./internal/editor -run 'TestParseTOML|TestInsertJK' -v`; cross-compile check: `for os in darwin linux windows; do GOOS=$os CGO_ENABLED=0 go build ./...; done`.
- Unit tests are headless: construct `editor.NewBuffer(text)` and feed `term.Key` via `HandleKey` — no PTY needed.

## Wiring and invariants
- `main.go` → `internal/editor` (`Run` event loop, `keymap.go`, `commands.go`, `help.go`, `lsp.go`) → `internal/buffer`, `internal/selection`, `internal/term`, `internal/ui`, `internal/lsp`, `internal/config`.
- `Editor.Run` is the single-threaded event loop (`select` over keys, LSP notifications/results, debounced change timer). All `Editor` state mutations belong there; LSP goroutines must return results through `postLSPResult` / `e.lspResultCh`, never mutate editor state (the race detector will catch violations).
- Buffer edits normally go through `Editor.applyEdits`: it translates all selections, stores undo metadata and marks the buffer dirty for `didChange` (150 ms debounce). Direct `buffer.Insert`/`Delete` bypasses selection translation.
- `internal/term` shares one UTF-8/ANSI key decoder (`key.go`) and ANSI output (`term.go`) on all platforms; OS files only implement raw mode, terminal size and restore (`term_unix.go` for linux/darwin, `term_windows.go` for kernel32 VT).
- `internal/editor/clipboard.go` holds the stdlib-only system clipboard helpers behind package variables (`clipboardCopy` / `clipboardPaste`) so headless tests can mock them without touching the OS.
- `internal/editor/windows.go` keeps a window tree of `Window` snapshots; `Editor` mirrors the active window in `buf`/`sels`/`scroll`/`desiredCol` and calls `saveActiveWindow`/`loadWindow` on every switch. Shell commands run synchronously on the `Run` loop; their output is stored in editor fields and rendered via `ui.View.PopupLines`.
- LSP starts inside `Editor.Run` via `startLSP`, not in `editor.New`, so headless tests never spawn language servers. `$XDG_CONFIG_HOME/kz/config.toml` (default `~/.config/kz/config.toml`, with legacy `config.json` merged first) sets `tab_size`, `no_lsp`, `alt_esc`, `[whitespace]` (tab/space/eol glyphs, trailing-only; all empty by default = no-op), `[servers]` and `[keys.<mode>]`; `KZ_NO_LSP=1` or `-no-lsp` disables LSP. `editor.lspClient` is an interface for mocking.
- Config defaults have a single source of truth in `internal/config/config.go`: the `default*` constants, `defaultKeyModes` and `Default()`. `DefaultTOML()` renders `kz --config-defaults` from `Default()` — never hand-write a separate template. **After every implementation change, verify that the generated default `config.toml` still matches the code**: run `go run . --config-defaults` (or `./kz --config-defaults`), check its keys/values against `Default()` and `Load()`, and keep `TestDefaultTOMLMatchesDefaults` passing. When adding or changing a config key or default, update `Default()`/the constants and the README config example in the same change.
- `internal/config/toml.go` is a hand-written stdlib-only TOML subset parser (tables, strings, bools, ints, string arrays) — do not add external TOML libraries. `internal/editor/bindings.go` decodes key sequences (`"jk"`, `"<c-s>"`, `<esc>`), maps action names, and handles `bindPending` prefixes; unmatched printable prefixes in insert mode are replayed via `passThrough` so typing still works. Custom bindings take precedence over built-in keys; all editor state mutations stay on the `Run` loop.
- `h`/`j`/`k`/`l` and arrow keys use `Editor.moveCursor`: in `ModeNormal` they collapse the selection to the head so navigation is plain cursor movement (no underline); in `ModeVisual` they extend the selection via `normalKeyRaw`. Other motions still extend selections. Do not change this without updating `TestNormalHJKLIsPlainMovement` and the README keymap.
- `ModeVisual` (entered by `v`) shares `normalKeyRaw` for motions and commands; only `v` (toggle back to normal keeping selection), `i`/`a` (text-object prefixes `vi`/`va`) and `Esc` (collapse) differ. `:o`/`:open [!] <path>` replaces the single buffer and restarts LSP — keep `stopLSP()` before swapping `e.buf` and clear `lspResultCh`/diagnostics so stale server results cannot hit the new buffer.

## Intentional terminal/quirk decisions (covered by tests)
- `ESC` + printable rune decodes as `KeyEsc` then the rune (not Alt+rune): no Alt+printable chords are bound, and this prevents fast Esc+key sequences from being swallowed. Alt+arrows still work via CSI modifiers.
- `term.Parser.Feed` collapses CRLF into one `KeyEnter`. `ReadKey` waits 25 ms for split escape sequences then flushes them; removing this breaks real PTY input.
- Status line order is cursor position, diagnostics count, LSP status, then path; `displayPath` shortens paths over 32 chars so LSP/diagnostic indicators stay visible on narrow terminals.

## End-to-end verification recipes
- PTY smoke: run `./kz <tmpfile>` in a `pty.openpty()` with `KZ_NO_LSP=1`, send `i<text>\x1b`, `:w\r`, `<f1>` (or `:help\r`), `<f1>`/`\x1b` to close help, `:q\r` (or `Ctrl-q`); expect exit 0 and the exact text (no doubled newlines). `?` is backward search, `Ctrl+c` is reserved for comments.
- LSP smoke: set `XDG_CONFIG_HOME` to a config with `"servers": {".zz": ["python3", "<fake_lsp.py>"]}` and a stdio JSON-RPC 2.0 fake server (`Content-Length` framing) returning diagnostics, completion items and definition locations. Check `✗1`, `python3` status, `Ctrl+Space` (`\x00`) popup, `Tab` accept, and `gd` "jumped to definition".
