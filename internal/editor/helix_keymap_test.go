package editor

import (
	"testing"

	"kakuzo/internal/lsp"
	"kakuzo/internal/selection"
	"kakuzo/internal/term"
)

func ctrlKey(r rune) term.Key { return term.Key{Type: term.KeyRune, Rune: r, Mod: term.ModCtrl} }

func TestGotoAndWordCommandAliases(t *testing.T) {
	e := NewBuffer("one\n  two\nthree")
	typeKeys(e, "2G")
	line, _ := e.Buffer().LineCol(e.Selections().Main().Head)
	if line != 1 {
		t.Fatalf("2G line = %d, want 1", line)
	}
	e.runAction("goto_first_nonwhitespace")
	_, col := e.Buffer().LineCol(e.Selections().Main().Head)
	if col != 2 {
		t.Fatalf("first non-whitespace col = %d, want 2", col)
	}
	typeKeys(e, "4")
	e.runAction("goto_column")
	_, col = e.Buffer().LineCol(e.Selections().Main().Head)
	if col != 3 {
		t.Fatalf("goto_column col = %d, want 3", col)
	}
	for _, name := range []string{
		"move_visual_line_down", "move_next_long_word_start", "move_prev_long_word_start",
		"move_next_long_word_end", "goto_last_line", "page_up", "page_down",
		"jump_forward", "jump_backward", "save_selection", "insert_mode", "append_mode",
		"open_below", "open_above", "select_mode", "command_mode", "trim_selections",
		"extend_to_line_bounds", "shrink_to_line_bounds", "join_selections_space",
		"match_brackets", "symbol_picker", "select_references_to_symbol_under_cursor",
		"last_picker", "jump_view_left", "swap_view_right", "transpose_view",
		"align_view_center", "align_view_top", "align_view_bottom", "goto_next_paragraph",
	} {
		if _, ok := lookupAction(name); !ok {
			t.Errorf("action %q not registered", name)
		}
	}
}

func TestTrimPrimaryAndJoinSpace(t *testing.T) {
	e := NewBuffer("  a  \n  b  ")
	e.sels = selection.FromRanges([]selection.Selection{
		{Anchor: 0, Head: 5},
		{Anchor: 6, Head: 11},
	}, 0)
	e.trimSelections()
	if got := e.Buffer().String(); got != "a\nb" {
		t.Fatalf("trim = %q, want a\\nb", got)
	}
	e = NewBuffer("a\nb\nc")
	typeKeys(e, "3x")
	e.runAction("join_selections_space")
	if got := e.Buffer().String(); got != "a b c" {
		t.Fatalf("join_selections_space = %q", got)
	}
	if e.Selections().Len() != 2 {
		t.Fatalf("selected spaces = %d, want 2", e.Selections().Len())
	}
	for _, s := range e.Selections().All() {
		if e.Buffer().Slice(s.Start(), s.End()) != " " {
			t.Fatalf("joined selection = %q, want space", e.Buffer().Slice(s.Start(), s.End()))
		}
	}
	e = NewBuffer("abc")
	e.sels = selection.FromRanges([]selection.Selection{
		{Anchor: 0, Head: 1}, {Anchor: 2, Head: 3},
	}, 1)
	e.keepPrimarySelection()
	if e.Selections().Len() != 1 || e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()) != "c" {
		t.Fatalf("keepPrimarySelection = %#v", e.Selections().All())
	}
}

func TestViewModeAndInsertWordKills(t *testing.T) {
	e := NewBuffer("one\ntwo\nthree\nfour\nfive\nsix")
	e.SetSize(term.Size{Cols: 40, Rows: 5})
	typeKeys(e, "2jzt")
	if e.Mode() != ModeNormal {
		t.Fatalf("non-sticky view mode did not return to normal: %v", e.Mode())
	}
	if e.scroll != 2 {
		t.Fatalf("align view top scroll = %d, want 2", e.scroll)
	}
	press(e, 'Z')
	if e.Mode() != ModeView {
		t.Fatalf("Z mode = %v, want VIEW", e.Mode())
	}
	esc(e)
	if e.Mode() != ModeNormal {
		t.Fatalf("Esc in view mode = %v", e.Mode())
	}

	e = NewBuffer("")
	typeKeys(e, "ihello world")
	e.HandleKey(ctrlKey('w'))
	if got := e.Buffer().String(); got != "hello " {
		t.Fatalf("Ctrl-w insert = %q, want %q", got, "hello ")
	}
	e.HandleKey(ctrlKey('u'))
	if got := e.Buffer().String(); got != "" {
		t.Fatalf("Ctrl-u insert = %q, want empty", got)
	}
}

func TestPickerPromptAndUnimpairedHelpers(t *testing.T) {
	e := NewBuffer("one\ntwo\nthree")
	press(e, ':')
	typeKeys(e, "lsp")
	enter(e)
	press(e, ':')
	e.HandleKey(ctrlKey('p'))
	if e.cmdline != "lsp" {
		t.Fatalf("prompt history = %q, want lsp", e.cmdline)
	}
	e.HandleKey(ctrlKey('u'))
	if e.cmdline != "" {
		t.Fatalf("prompt Ctrl-u = %q, want empty", e.cmdline)
	}
	esc(e)

	e = NewBuffer("aa\n\nbb\ncc")
	e.Buffer().SetPath("/tmp/x.go")
	e.sels = selection.FromRanges([]selection.Selection{{Anchor: 0, Head: 5}}, 0)
	e.toggleLineComments()
	if got := e.Buffer().Slice(0, 5); got != "// aa" {
		t.Fatalf("go line comment = %q", got)
	}
	e = NewBuffer("one two\nthree four")
	e.lspDiagList = []lsp.Diagnostic{
		{Range: lsp.Range{Start: lsp.Position{Line: 0, Character: 4}}},
		{Range: lsp.Range{Start: lsp.Position{Line: 1, Character: 2}}},
	}
	e.sels = selection.New(0, 0)
	e.runAction("goto_next_diag")
	if e.Selections().Main().Head != 4 {
		t.Fatalf("goto_next_diag head = %d, want 4", e.Selections().Main().Head)
	}
	e.runAction("goto_prev_paragraph")
	e.runAction("goto_next_paragraph")
}

func TestDocumentSymbolAndReferenceSelection(t *testing.T) {
	uri := "file:///mock/main.go"
	edit := lsp.TextEdit{
		Range: lsp.Range{Start: lsp.Position{Line: 0, Character: 0}, End: lsp.Position{Line: 0, Character: 1}},
	}
	m := &mockLSP{
		symbols: []lsp.SymbolInformation{{
			Name: "foo", Location: lsp.Location{URI: uri, Range: lsp.Range{Start: lsp.Position{Line: 0, Character: 0}}},
		}},
		locations: []lsp.Location{
			{URI: uri, Range: edit.Range},
			{URI: uri, Range: lsp.Range{Start: lsp.Position{Line: 0, Character: 1}, End: lsp.Position{Line: 0, Character: 2}}},
		},
	}
	e := NewBuffer("abc")
	e.Buffer().SetPath("/mock/main.go")
	attachMockLSP(e, m)
	e.runAction("symbol_picker")
	drainLSP(t, e)
	if !e.pickerActive || e.pickerKind != "workspace symbols" {
		t.Fatalf("symbol picker = %v %q", e.pickerActive, e.pickerKind)
	}
	esc(e)
	e.runAction("select_references_to_symbol_under_cursor")
	drainLSP(t, e)
	if e.Selections().Len() != 2 {
		t.Fatalf("reference selections = %d, want 2", e.Selections().Len())
	}
}
