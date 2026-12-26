package editor

import (
	"sort"
	"strings"
	"unicode"

	"kz/internal/buffer"
	"kz/internal/selection"
)

// actionFunc is a named, parameterless editor command. Counts are read through
// Editor.countArg so every command behaves identically whether it was triggered
// by a built-in key, a configured binding, or the ':' command palette.
type actionFunc func(*Editor)

// commandDef couples a Helix-compatible command name, its documentation and
// its implementation. It is the single source of truth for keybinding action
// names, ':'-prompt command candidates, and the generated F1 help listing.
type commandDef struct {
	name string
	doc  string
	fn   actionFunc
}

// def constructs one commandDef entry.
func def(name, doc string, fn actionFunc) commandDef {
	return commandDef{name: name, doc: doc, fn: fn}
}

// staticCommands is populated in init to avoid initialization cycles between
// command dispatch, the ':' candidate menu, and help generation.
var staticCommands []commandDef
var keyActions map[string]actionFunc

func init() {
	staticCommands = buildStaticCommands()
	keyActions = buildKeyActions()
	helpLines = buildHelpLines()
}

func buildStaticCommands() []commandDef {
	return []commandDef{
		// Existing kz action names (kept for config compatibility).
		def("normal", "leave insert mode", (*Editor).exitInsert),
		def("visual", "enter visual selection mode", func(e *Editor) { e.setMode(ModeVisual) }),
		def("quit", "quit (fails on unsaved changes)", func(e *Editor) { e.executeCommand("q") }),
		def("quit!", "quit without saving", func(e *Editor) { e.executeCommand("q!") }),
		def("save", "write the current buffer", func(e *Editor) { e.executeCommand("w") }),
		def("save-quit", "write and quit", func(e *Editor) { e.executeCommand("wq") }),
		def("help", "open the help view", func(e *Editor) { e.executeCommand("help") }),
		def("command", "open the ':' command prompt", func(e *Editor) { e.startPrompt(':') }),
		def("search", "search forward", func(e *Editor) { e.startPrompt('/') }),
		def("search-backward", "search backward", func(e *Editor) { e.startPrompt('?') }),
		def("undo", "undo the last edit", (*Editor).undo),
		def("redo", "redo the last undone edit", (*Editor).redo),
		def("repeat", "repeat the last insert", (*Editor).repeatLastEdit),
		def("delete", "delete selections", func(e *Editor) { e.deleteSelections() }),
		def("change", "delete selections and enter insert mode", (*Editor).changeSelections),
		def("yank", "yank selections", (*Editor).yankSelections),
		def("paste", "paste after selections", func(e *Editor) { e.pasteSelections(true) }),
		def("paste-before", "paste before selections", func(e *Editor) { e.pasteSelections(false) }),
		def("collapse", "collapse selections to cursors", func(e *Editor) { e.collapseSelections() }),
		def("flip", "flip selection direction", func(e *Editor) { e.flipSelections() }),
		def("select-line", "select whole line(s)", func(e *Editor) { e.selectLines(false, e.countArg()) }),
		def("select-all", "select the entire file", (*Editor).selectAll),
		def("split", "split selections into characters", (*Editor).splitSelections),
		def("select-matches", "select all matches of the main selection", (*Editor).selectMatchesAndSearch),
		def("copy-next-match", "add a selection at the next match", (*Editor).copyToNextMatch),
		def("find-next", "jump to or extend the next search match", func(e *Editor) { e.findNextCmd(1) }),
		def("find-prev", "jump to or extend the previous search match", func(e *Editor) { e.findNextCmd(-1) }),
		def("insert", "insert at selection starts", func(e *Editor) { e.insertAtSelections(false) }),
		def("append", "insert at selection ends", func(e *Editor) { e.insertAtSelections(true) }),
		def("insert-line-start", "insert at first non-space of each line", (*Editor).insertLineStart),
		def("insert-line-end", "insert at the end of each line", (*Editor).insertLineEnd),
		def("open-line-below", "open a line below", func(e *Editor) { e.openLine(true) }),
		def("open-line-above", "open a line above", func(e *Editor) { e.openLine(false) }),
		def("ime", "toggle the Japanese IME split panel", (*Editor).toggleIME),
		def("ime_insert", "commit the IME candidate and keep composing", (*Editor).imeInsert),
		def("ime_quit", "close the IME panel without inserting", (*Editor).imeQuit),
		def("ime_insert_quit", "commit the IME candidate and close the panel", (*Editor).imeInsertQuit),
		def("ime_next_candidate", "select the next IME candidate", (*Editor).imeNextCandidate),
		def("ime_prev_candidate", "select the previous IME candidate", (*Editor).imePrevCandidate),
		def("completion", "request LSP completions", (*Editor).requestCompletion),
		def("definition", "jump to LSP definition", (*Editor).requestDefinition),
		def("hover", "show LSP hover information", (*Editor).requestHover),
		def("references", "show LSP references", (*Editor).requestReferences),
		def("format", "format the file with LSP", func(e *Editor) { e.executeCommand("format") }),
		def("left", "move left", func(e *Editor) { e.applyMotion(selection.CharLeft, e.countArg(), true) }),
		def("right", "move right", func(e *Editor) { e.applyMotion(selection.CharRight, e.countArg(), true) }),
		def("up", "move up", func(e *Editor) { e.applyMotion(selection.LineUp(e.desiredCol), e.countArg(), false) }),
		def("down", "move down", func(e *Editor) { e.applyMotion(selection.LineDown(e.desiredCol), e.countArg(), false) }),
		def("word-next", "move to or select next word start", func(e *Editor) { e.wordMotion(selection.NextWord(false), e.countArg(), true) }),
		def("word-prev", "move to or select previous word start", func(e *Editor) { e.wordMotion(selection.PrevWord(false), e.countArg(), true) }),
		def("line-start", "go to line start", func(e *Editor) { e.applyMotion(selection.LineStart, e.countArg(), true) }),
		def("line-end", "go to line end", func(e *Editor) { e.applyMotion(selection.LineEnd, e.countArg(), true) }),
		def("file-start", "go to file start", (*Editor).gotoFileStart),
		def("file-end", "go to file end", (*Editor).gotoFileEnd),

		// Phase 1: Helix movement and selection commands.
		def("move_char_left", "move left one character", func(e *Editor) { e.applyMotion(selection.CharLeft, e.countArg(), true) }),
		def("move_char_right", "move right one character", func(e *Editor) { e.applyMotion(selection.CharRight, e.countArg(), true) }),
		def("move_line_up", "move up one line", func(e *Editor) { e.applyMotion(selection.LineUp(e.desiredCol), e.countArg(), false) }),
		def("move_line_down", "move down one line", func(e *Editor) { e.applyMotion(selection.LineDown(e.desiredCol), e.countArg(), false) }),
		def("move_next_word_start", "move to next word start", func(e *Editor) { e.wordMotion(selection.NextWord(false), e.countArg(), true) }),
		def("move_prev_word_start", "move to previous word start", func(e *Editor) { e.wordMotion(selection.PrevWord(false), e.countArg(), true) }),
		def("move_next_word_end", "move to next word end", func(e *Editor) { e.wordMotion(selection.EndWord(false), e.countArg(), true) }),
		def("move_prev_word_end", "move to previous WORD end", func(e *Editor) { e.wordMotion(selection.EndWord(true), e.countArg(), true) }),
		def("move_next_big_word_start", "move to next WORD start", func(e *Editor) { e.wordMotion(selection.NextWord(true), e.countArg(), true) }),
		def("move_prev_big_word_start", "move to previous WORD start", func(e *Editor) { e.wordMotion(selection.PrevWord(true), e.countArg(), true) }),
		def("goto_line_start", "go to the start of the line", func(e *Editor) { e.applyMotion(selection.LineStart, e.countArg(), true) }),
		def("goto_line_end", "go to the end of the line", func(e *Editor) { e.applyMotion(selection.LineEnd, e.countArg(), true) }),
		def("goto_file_start", "go to the start of the file", (*Editor).gotoFileStart),
		def("goto_file_end", "go to the end of the file", (*Editor).gotoFileEnd),
		def("goto_window_top", "go to the top of the window", func(e *Editor) { e.applyMotion(selection.ScreenTop(e.scroll), e.countArg(), true) }),
		def("goto_window_center", "go to the centre of the window", (*Editor).gotoWindowCenter),
		def("goto_window_bottom", "go to the bottom of the window", func(e *Editor) {
			e.applyMotion(selection.ScreenBottom(e.scroll+visibleHeight(e.size)), e.countArg(), true)
		}),
		def("extend_char_left", "extend selection one character left", func(e *Editor) { e.extend(selection.CharLeft, true) }),
		def("extend_char_right", "extend selection one character right", func(e *Editor) { e.extend(selection.CharRight, true) }),
		def("extend_line_up", "extend selection one line up", func(e *Editor) { e.extend(selection.LineUp(e.desiredCol), false) }),
		def("extend_line_down", "extend selection one line down", func(e *Editor) { e.extend(selection.LineDown(e.desiredCol), false) }),
		def("extend_next_word_start", "select next word-start chunk", func(e *Editor) { e.wordMotion(selection.NextWord(false), e.countArg(), true) }),
		def("extend_prev_word_start", "select previous word-start chunk", func(e *Editor) { e.wordMotion(selection.PrevWord(false), e.countArg(), true) }),
		def("extend_next_word_end", "select next word-end chunk", func(e *Editor) { e.wordMotion(selection.EndWord(false), e.countArg(), true) }),
		def("extend_prev_word_end", "select previous WORD-end chunk", func(e *Editor) { e.wordMotion(selection.EndWord(true), e.countArg(), true) }),
		def("ensure_selections_forward", "make every selection forward", (*Editor).ensureSelectionsForward),
		def("select_all", "select the entire file", (*Editor).selectAll),
		def("collapse_selection", "collapse selections to cursors", (*Editor).collapseSelections),
		def("flip_selections", "flip selection direction", (*Editor).flipSelections),
		def("copy_selection_on_next_line", "copy selection to the next line", func(e *Editor) { e.copyToSuitableLine(1, e.countArg()) }),
		def("copy_selection_on_prev_line", "copy selection to the previous line", func(e *Editor) { e.copyToSuitableLine(-1, e.countArg()) }),

		// Phase 2: Helix editing commands.
		def("delete_selection", "delete selections and yank", func(e *Editor) { e.deleteSelections() }),
		def("delete_selection_noyank", "delete selections without yanking", func(e *Editor) { e.deleteSelectionsYank(false) }),
		def("change_selection", "change selections and yank", (*Editor).changeSelections),
		def("change_selection_noyank", "change selections without yanking", func(e *Editor) { e.changeSelectionsYank(false) }),
		def("yank", "yank selections into the register", (*Editor).yankSelections),
		def("paste_after", "paste after selections", func(e *Editor) { e.pasteSelections(true) }),
		def("paste_before", "paste before selections", func(e *Editor) { e.pasteSelections(false) }),
		def("replace_with_yanked", "replace selections with yanked text", (*Editor).replaceWithYank),
		def("indent", "indent selected lines", func(e *Editor) { e.indentLines(false) }),
		def("unindent", "dedent selected lines", func(e *Editor) { e.indentLines(true) }),
		def("join_selections", "join selected lines", (*Editor).joinLines),
		def("switch_case", "toggle the case of selection text", func(e *Editor) { e.convertSelectionCase(toggleRuneCase) }),
		def("switch_to_uppercase", "uppercase selection text", func(e *Editor) { e.convertSelectionCase(unicode.ToUpper) }),
		def("switch_to_lowercase", "lowercase selection text", func(e *Editor) { e.convertSelectionCase(unicode.ToLower) }),
		def("toggle_comments", "toggle line comments", (*Editor).toggleComments),
		def("replace", "replace selections with literal text", func(e *Editor) { e.startPrompt('r') }),
		def("find_next_char", "find next character (inclusive)", func(e *Editor) { e.startFindChar("f") }),
		def("find_till_char", "find next character (exclusive)", func(e *Editor) { e.startFindChar("t") }),
		def("find_prev_char", "find previous character (inclusive)", func(e *Editor) { e.startFindChar("F") }),
		def("till_prev_char", "find previous character (exclusive)", func(e *Editor) { e.startFindChar("T") }),
		def("increment", "increment numbers in selections", func(e *Editor) { e.adjustNumbers(1) }),
		def("decrement", "decrement numbers in selections", func(e *Editor) { e.adjustNumbers(-1) }),
		def("align_selections", "align selections to the furthest column", (*Editor).alignSelections),
		def("select_regex", "select regex matches inside selections", func(e *Editor) { e.startRegexPrompt(false) }),
		def("split_selection", "split selections at regex matches", func(e *Editor) { e.startRegexPrompt(true) }),
		def("split_selection_on_newline", "split selections at newlines", (*Editor).splitSelectionsByNewline),
		def("select_current_line", "keep only the current line selected", func(e *Editor) { e.selectLines(true, e.countArg()) }),
		def("remove_main_selection", "remove the main selection", (*Editor).removeMainSelection),
		def("rotate_main_selection", "rotate the main selection forward", func(e *Editor) { e.rotateMainSelection(1) }),
		def("rotate_main_selection_back", "rotate the main selection backward", func(e *Editor) { e.rotateMainSelection(-1) }),
		def("record_macro", "start or finish recording a macro", (*Editor).toggleMacro),
		def("replay_macro", "replay a macro", (*Editor).playMacro),
		def("shell_insert_output", "insert shell command output at selections", func(e *Editor) { e.startPrompt('!') }),
		def("shell_append_output", "append shell command output after selections", func(e *Editor) { e.startPrompt('A') }),
		def("shell_pipe", "filter selections through a shell command", func(e *Editor) { e.startPrompt('|') }),

		// Phase 3: search and selection operations.
		def("search", "search forward with a regex", func(e *Editor) { e.startPrompt('/') }),
		def("rsearch", "search backward with a regex", func(e *Editor) { e.startPrompt('?') }),
		def("search_next", "jump to the next search match", func(e *Editor) { e.findNext(1) }),
		def("search_prev", "jump to the previous search match", func(e *Editor) { e.findNext(-1) }),
		def("extend_search_next", "add the next search match", func(e *Editor) { e.findNextAdd(1) }),
		def("extend_search_prev", "add the previous search match", func(e *Editor) { e.findNextAdd(-1) }),
		def("search_selection", "select all matches of the main selection", (*Editor).searchSelection),
		def("keep_selections", "keep selections matching a regex", (*Editor).keepSelectionsPrompt),
		def("remove_selections", "remove selections matching a regex", (*Editor).removeSelectionsPrompt),
		def("merge_selections", "merge overlapping and adjacent selections", (*Editor).mergeSelections),
		def("merge_consecutive_selections", "merge selections joined by whitespace", (*Editor).mergeConsecutiveSelections),
		def("merge_ranges", "merge overlapping and adjacent selections", (*Editor).mergeSelections),
		def("merge_consecutive_ranges", "merge selections joined by whitespace", (*Editor).mergeConsecutiveSelections),
		def("global_search", "search all files in the current directory", (*Editor).globalSearchPrompt),

		// Phase 4: buffer and file management.
		def("buffer_next", "switch to the next open buffer", func(e *Editor) { e.switchBuffer(1) }),
		def("buffer_previous", "switch to the previous open buffer", func(e *Editor) { e.switchBuffer(-1) }),
		def("goto_next_buffer", "switch to the next open buffer", func(e *Editor) { e.switchBuffer(1) }),
		def("goto_previous_buffer", "switch to the previous open buffer", func(e *Editor) { e.switchBuffer(-1) }),
		def("buffer_picker", "pick an open buffer", (*Editor).startBufferPicker),
		def("file_picker", "pick a file in the current directory", (*Editor).startPicker),
		def("file_picker_in_current_directory", "pick a file near the current buffer", (*Editor).filePickerInCurrentDirectory),
		def("jumplist_picker", "pick a position from the jump list", (*Editor).startJumplistPicker),

		// Phase 5: LSP commands.
		def("goto_definition", "jump to LSP definition", (*Editor).requestDefinition),
		def("goto_declaration", "jump to or pick an LSP declaration", func(e *Editor) { e.requestLocationKind("declaration") }),
		def("goto_type_definition", "jump to or pick an LSP type definition", func(e *Editor) { e.requestLocationKind("type-definition") }),
		def("goto_implementation", "jump to or pick an LSP implementation", func(e *Editor) { e.requestLocationKind("implementation") }),
		def("goto_reference", "pick an LSP reference", func(e *Editor) { e.requestLocationKind("reference") }),
		def("code_action", "pick and apply an LSP code action", (*Editor).requestCodeAction),
		def("rename_symbol", "rename the symbol at the cursor", func(e *Editor) { e.startCommandWith("rename ") }),
		def("signature_help", "show LSP signature help", (*Editor).requestSignatureHelp),
		def("format_selections", "format selections (or the file) with LSP", func(e *Editor) { e.requestFormat(true) }),
		def("workspace_symbol_picker", "pick a workspace symbol", (*Editor).workspaceSymbolPrompt),
		def("diagnostics_picker", "pick a diagnostic in the current file", func(e *Editor) { e.startDiagnosticsPicker(false) }),
		def("workspace_diagnostics_picker", "pick a diagnostic across the workspace", func(e *Editor) { e.startDiagnosticsPicker(true) }),

		// Phase 6: UI and miscellaneous Helix commands.
		def("command_palette", "pick and run any named command", (*Editor).startCommandPalette),
		def("scroll_up", "move the view up half a page", func(e *Editor) { e.scrollPage(-1) }),
		def("scroll_down", "move the view down half a page", func(e *Editor) { e.scrollPage(1) }),
		def("transpose_view", "swap the current window split direction", (*Editor).transposeWindow),
		def("rotate_view", "switch to the next window", (*Editor).rotateView),
		def("hsplit", "open an empty horizontal split", func(e *Editor) { e.splitEmptyWindow('h') }),
		def("vsplit", "open an empty vertical split", func(e *Editor) { e.splitEmptyWindow('v') }),
		def("select_register", "choose a yank register", (*Editor).selectRegister),
		def("insert_register", "insert a yank register's contents", (*Editor).insertRegisterPrompt),
		def("select_line", "select the current line", func(e *Editor) { e.selectLines(false, e.countArg()) }),

		// Phase 7: remaining Helix keymap commands from Keymap.html.
		def("move_visual_line_down", "move down one visual line", func(e *Editor) { e.applyMotion(selection.LineDown(e.desiredCol), e.countArg(), false) }),
		def("move_visual_line_up", "move up one visual line", func(e *Editor) { e.applyMotion(selection.LineUp(e.desiredCol), e.countArg(), false) }),
		def("move_next_long_word_start", "move to next WORD start", func(e *Editor) { e.wordMotion(selection.NextWord(true), e.countArg(), true) }),
		def("move_prev_long_word_start", "move to previous WORD start", func(e *Editor) { e.wordMotion(selection.PrevWord(true), e.countArg(), true) }),
		def("move_next_long_word_end", "move to next WORD end", func(e *Editor) { e.wordMotion(selection.EndWord(true), e.countArg(), true) }),
		def("move_prev_long_word_end", "move to previous WORD end", func(e *Editor) { e.wordMotion(selection.EndWord(true), e.countArg(), true) }),
		def("goto_line", "go to line number (count) or file end", (*Editor).gotoLine),
		def("goto_column", "go to column number (count)", (*Editor).gotoColumn),
		def("goto_first_nonwhitespace", "go to first non-whitespace on line", (*Editor).gotoFirstNonWhitespace),
		def("goto_last_line", "go to the last line", (*Editor).gotoLastLine),
		def("repeat_last_motion", "repeat last find motion", (*Editor).repeatLastFind),
		def("page_up", "move one page up", (*Editor).pageUp),
		def("page_down", "move one page down", (*Editor).pageDown),
		def("page_cursor_half_up", "move cursor half page up", func(e *Editor) { e.scrollPage(-1) }),
		def("page_cursor_half_down", "move cursor half page down", func(e *Editor) { e.scrollPage(1) }),
		def("jump_forward", "jump forward on the jumplist", func(e *Editor) { e.gotoJump(1) }),
		def("jump_backward", "jump backward on the jumplist", func(e *Editor) { e.gotoJump(-1) }),
		def("save_selection", "save current position to the jumplist", func(e *Editor) { e.pushJump(e.sels.Main().Head) }),
		def("goto_word", "jump to a labelled word", (*Editor).startLabelJump),
		def("goto_file", "open the file path selected", (*Editor).gotoFileUnderSelection),
		def("align_view_center", "centre the current line", (*Editor).alignViewCenter),
		def("align_view_top", "put the current line at the top", (*Editor).alignViewTop),
		def("align_view_bottom", "put the current line at the bottom", (*Editor).alignViewBottom),
		def("align_view_middle", "centre the current line horizontally", (*Editor).alignViewMiddle),
		def("normal_mode", "leave insert mode", (*Editor).exitInsert),
		def("insert_mode", "enter insert mode before selections", func(e *Editor) { e.insertAtSelections(false) }),
		def("append_mode", "enter insert mode after selections", func(e *Editor) { e.insertAtSelections(true) }),
		def("insert_at_line_start", "insert at first non-space of each line", (*Editor).insertLineStart),
		def("insert_at_line_end", "insert at end of each line", (*Editor).insertLineEnd),
		def("open_below", "open a line below", func(e *Editor) { e.openLine(true) }),
		def("open_above", "open a line above", func(e *Editor) { e.openLine(false) }),
		def("select_mode", "enter visual selection mode", func(e *Editor) { e.setMode(ModeVisual) }),
		def("command_mode", "open the ':' command prompt", func(e *Editor) { e.startPrompt(':') }),
		def("commit_undo_checkpoint", "break undo coalescing", (*Editor).commitUndoCheckpoint),
		def("delete_word_backward", "delete previous word", (*Editor).deleteWordBackward),
		def("delete_word_forward", "delete next word", (*Editor).deleteWordForward),
		def("kill_to_line_start", "delete to line start", (*Editor).killToLineStart),
		def("kill_to_line_end", "delete to line end", (*Editor).killToLineEnd),
		def("delete_char_backward", "delete previous character", (*Editor).backspace),
		def("delete_char_forward", "delete next character", (*Editor).deleteCharForward),
		def("insert_newline", "insert a newline", func(e *Editor) { e.typedBuf += "\n"; e.insertText("\n") }),
		def("goto_line_end_newline", "go to line end", func(e *Editor) { e.applyMotion(selection.LineEnd, e.countArg(), true) }),
		def("trim_selections", "trim whitespace from selections", (*Editor).trimSelections),
		def("keep_primary_selection", "keep only the primary selection", (*Editor).keepPrimarySelection),
		def("remove_primary_selection", "remove the primary selection", (*Editor).removeMainSelection),
		def("rotate_selections_forward", "rotate main selection forward", func(e *Editor) { e.rotateMainSelection(1) }),
		def("rotate_selections_backward", "rotate main selection backward", func(e *Editor) { e.rotateMainSelection(-1) }),
		def("rotate_selection_contents_forward", "rotate selection contents forward", func(e *Editor) { e.rotateSelectionContents(1) }),
		def("rotate_selection_contents_backward", "rotate selection contents backward", func(e *Editor) { e.rotateSelectionContents(-1) }),
		def("extend_line_below", "select current line or extend below", func(e *Editor) { e.selectLines(false, e.countArg()) }),
		def("extend_to_line_bounds", "extend selection to line bounds", func(e *Editor) { e.selectLines(true, e.countArg()) }),
		def("shrink_to_line_bounds", "shrink selection to line bounds", (*Editor).shrinkLineBounds),
		def("join_selections_space", "join lines and select inserted spaces", (*Editor).joinSelectionsSpace),
		def("search_selection_detect_word_boundaries", "search selection with word boundaries", (*Editor).selectSearchWord),
		def("shell_pipe_to", "pipe selections through shell, ignoring output", (*Editor).shellPipeToPrompt),
		def("shell_keep_pipe", "keep selections whose shell command succeeds", (*Editor).shellKeepPipePrompt),
		def("match_brackets", "jump to matching bracket", (*Editor).jumpToMatch),
		def("select_textobject_inner", "select inside a text object", func(e *Editor) { e.textObjectPrompt(false) }),
		def("select_textobject_around", "select around a text object", func(e *Editor) { e.textObjectPrompt(true) }),
		def("surround_add", "surround selections with a delimiter", func(e *Editor) { e.surroundPrompt("add") }),
		def("surround_delete", "delete a surrounding delimiter", func(e *Editor) { e.surroundPrompt("delete") }),
		def("surround_replace", "replace a surrounding delimiter", func(e *Editor) { e.surroundPrompt("replace") }),
		def("symbol_picker", "pick a document symbol", (*Editor).symbolPicker),
		def("select_references_to_symbol_under_cursor", "select references to symbol", (*Editor).requestReferencesToSelections),
		def("last_picker", "reopen the last picker", (*Editor).reopenLastPicker),
		def("toggle_line_comments", "toggle line comments", (*Editor).toggleLineComments),
		def("toggle_block_comments", "toggle block comments", (*Editor).toggleBlockComments),
		def("paste_clipboard_after", "paste clipboard after selections", func(e *Editor) { e.pasteClipboardAt(true) }),
		def("paste_clipboard_before", "paste clipboard before selections", func(e *Editor) { e.pasteClipboardAt(false) }),
		def("yank_to_clipboard", "yank selections to system clipboard", (*Editor).yankToClipboard),
		def("yank_main_selection_to_clipboard", "yank main selection to clipboard", (*Editor).yankMainToClipboard),
		def("replace_selections_with_clipboard", "replace selections with clipboard", (*Editor).replaceSelectionsWithClipboard),
		def("goto_next_diag", "go to next diagnostic", func(e *Editor) { e.gotoDiag(1) }),
		def("goto_prev_diag", "go to previous diagnostic", func(e *Editor) { e.gotoDiag(-1) }),
		def("goto_last_diag", "go to last diagnostic", (*Editor).gotoDiagLast),
		def("goto_first_diag", "go to first diagnostic", (*Editor).gotoDiagFirst),
		def("goto_next_paragraph", "go to next paragraph", func(e *Editor) { e.gotoParagraph(1) }),
		def("goto_prev_paragraph", "go to previous paragraph", func(e *Editor) { e.gotoParagraph(-1) }),
		def("add_newline_below", "open a new line below", func(e *Editor) { e.openLine(true) }),
		def("add_newline_above", "open a new line above", func(e *Editor) { e.openLine(false) }),
		def("jump_view_left", "move to the left split", func(e *Editor) { e.jumpView('l') }),
		def("jump_view_down", "move to the split below", func(e *Editor) { e.jumpView('d') }),
		def("jump_view_up", "move to the split above", func(e *Editor) { e.jumpView('u') }),
		def("jump_view_right", "move to the right split", func(e *Editor) { e.jumpView('r') }),
		def("swap_view_left", "swap window left", func(e *Editor) { e.swapView('l') }),
		def("swap_view_down", "swap window down", func(e *Editor) { e.swapView('d') }),
		def("swap_view_up", "swap window up", func(e *Editor) { e.swapView('u') }),
		def("swap_view_right", "swap window right", func(e *Editor) { e.swapView('r') }),
	}
}

// keyActions is the lookup table used by runAction; it is generated from
// staticCommands so config actions and ':'-prompt commands never drift apart.
func buildKeyActions() map[string]actionFunc {
	out := make(map[string]actionFunc, len(staticCommands))
	for _, c := range staticCommands {
		out[c.name] = c.fn
	}
	return out
}

func lookupAction(name string) (commandDef, bool) {
	for _, c := range staticCommands {
		if c.name == name {
			return c, true
		}
	}
	return commandDef{}, false
}

func (e *Editor) runAction(name string) {
	if fn, ok := keyActions[name]; ok {
		e.takeCount()
		fn(e)
		return
	}
	e.setError("unknown keybinding action: " + name)
}

// commandCandidates returns ':'-prompt command names matching line. Typable
// commands come first (preserving their familiar ordering), followed by static
// Helix command names from the registry.
func commandCandidates(line string) []string {
	if strings.ContainsAny(line, " \t") {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	add := func(name string) {
		if strings.HasPrefix(name, line) && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, name := range commandNames {
		add(name)
	}
	for _, c := range staticCommands {
		add(c.name)
	}
	return out
}

// defaultKeyActions maps plain normal/visual mode runes to registry commands.
// Keys that introduce a chord (g, f, t, F, T, r, ", Space) or a mode switch
// are handled separately in normalKeyRaw.
var defaultKeyActions = map[rune]string{
	'h': "move_char_left", 'l': "move_char_right",
	'k': "move_line_up", 'j': "move_line_down",
	'w': "move_next_word_start", 'W': "move_next_long_word_start",
	'b': "move_prev_word_start", 'B': "move_prev_long_word_start",
	'e': "move_next_word_end", 'E': "move_next_long_word_end",
	'0': "goto_line_start", '$': "goto_line_end", 'G': "goto_line",
	'H': "goto_window_top", 'M': "goto_window_center", 'L': "goto_window_bottom",
	'x': "select-line", 'X': "select_current_line",
	'%': "select_all", ';': "collapse_selection",
	'*': "select-matches",
	'n': "find-next", 'N': "find-prev",
	'd': "delete_selection", 'c': "change_selection", 'y': "yank",
	'p': "paste_after", 'P': "paste_before",
	's': "select_regex", 'S': "split_selection", '&': "align_selections",
	'C': "copy_selection_on_next_line",
	',': "remove_main_selection", ')': "rotate_main_selection", '(': "rotate_main_selection_back",
	'~': "switch_case", '`': "switch_to_lowercase", 'R': "replace_with_yanked",
	'J': "join_selections", '>': "indent", '<': "unindent",
	'=': "format_selections", '_': "trim_selections",
	'K': "keep_selections",
	'Q': "record_macro", 'q': "replay_macro",
	'!': "shell_insert_output", '|': "shell_pipe",
	'i': "insert", 'a': "append", 'I': "insert-line-start", 'A': "insert-line-end",
	'o': "open-line-below", 'O': "open-line-above",
	'u': "undo", 'U': "redo", '.': "repeat",
	':': "command", '/': "search", '?': "search-backward",
}

// sortedCommandNames returns all registered static command names in order.
func sortedCommandNames() []string {
	out := make([]string, 0, len(staticCommands))
	for _, c := range staticCommands {
		out = append(out, c.name)
	}
	sort.Strings(out)
	return out
}

func (e *Editor) startFindChar(prefix string) { e.pending = prefix }

func (e *Editor) gotoFileStart() {
	e.pushJump(e.sels.Main().Head)
	e.applyMotion(selection.FileStart, e.countArg(), true)
}

func (e *Editor) gotoFileEnd() {
	e.pushJump(e.sels.Main().Head)
	e.applyMotion(selection.FileEnd, e.countArg(), true)
}

func (e *Editor) gotoWindowCenter() {
	center := e.scroll + visibleHeight(e.size)/2
	e.applyMotion(selection.ScreenCenter(center, e.desiredCol), e.countArg(), true)
}

func (e *Editor) selectAll() {
	e.sels = selection.SelectAll(e.buf)
	e.syncDesiredCol()
}

func (e *Editor) collapseSelections() {
	e.sels = e.sels.Collapse()
	e.syncDesiredCol()
	e.completions = nil
}

func (e *Editor) flipSelections() { e.sels = e.sels.Flip() }

func (e *Editor) ensureSelectionsForward() {
	e.sels = e.sels.EnsureForward()
	e.syncDesiredCol()
}

func (e *Editor) selectCurrentLine() { e.selectLines(true, e.countArg()) }

func (e *Editor) findNextCmd(dir int) {
	if e.mode == ModeVisual {
		e.findNextAdd(dir)
	} else {
		e.findNext(dir)
	}
}

func (e *Editor) startCommandWith(prefix string) {
	e.setMode(ModeCommand)
	e.clearRegister()
	e.cmdKind = ':'
	e.cmdline = prefix
	e.completions = nil
	e.cmdCandidates = nil
	e.cmdCandSel = 0
}

func (e *Editor) startCommandPalette() {
	cmds := append([]commandDef(nil), staticCommands...)
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].name < cmds[j].name })
	items := make([]pickerItem, 0, len(cmds))
	for _, c := range cmds {
		name := c.name
		items = append(items, pickerItem{
			label:  name + "  " + c.doc,
			action: func(ed *Editor) { ed.runAction(name) },
		})
	}
	e.openPicker("command palette", items)
}

func (e *Editor) scrollPage(dir int) {
	step := visibleHeight(e.size) / 2
	if step < 1 {
		step = 1
	}
	m := selection.LineDown(e.desiredCol)
	if dir < 0 {
		m = selection.LineUp(e.desiredCol)
	}
	e.applyMotion(m, step, false)
}

func (e *Editor) splitEmptyWindow(dir byte) {
	b := buffer.New("")
	e.ensureBuffer(b)
	e.splitWindow(dir, b)
}

func (e *Editor) selectRegister()       { e.pending = "\"" }
func (e *Editor) insertRegisterPrompt() { e.pending = "ir" }
