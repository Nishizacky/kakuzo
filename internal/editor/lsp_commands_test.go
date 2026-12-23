package editor

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kakuzo/internal/lsp"
	"kakuzo/internal/selection"
)

type mockLSP struct {
	called      []string
	locations   []lsp.Location
	actions     []lsp.CodeAction
	signatures  []string
	symbols     []lsp.SymbolInformation
	edits       []lsp.TextEdit
	diagnostics []lsp.Diagnostic
}

func (m *mockLSP) Notifications() <-chan lsp.Notification { return nil }
func (m *mockLSP) Done() <-chan struct{}                  { return make(chan struct{}) }
func (m *mockLSP) Close() error                           { return nil }
func (m *mockLSP) Initialize(string) error                { return nil }
func (m *mockLSP) DidOpen(lsp.TextDocumentItem) error     { return nil }
func (m *mockLSP) DidChange(string, string, int) error    { return nil }
func (m *mockLSP) DidClose(string) error                  { return nil }
func (m *mockLSP) Name() string                           { return "mock" }
func (m *mockLSP) Completion(context.Context, string, lsp.Position) ([]lsp.CompletionItem, error) {
	m.called = append(m.called, "completion")
	return nil, nil
}
func (m *mockLSP) Hover(context.Context, string, lsp.Position) (string, error) {
	m.called = append(m.called, "hover")
	return "hover text", nil
}
func (m *mockLSP) locs(name string) ([]lsp.Location, error) {
	m.called = append(m.called, name)
	return m.locations, nil
}
func (m *mockLSP) Definition(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error) {
	return m.locs("definition")
}
func (m *mockLSP) Declaration(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error) {
	return m.locs("declaration")
}
func (m *mockLSP) TypeDefinition(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error) {
	return m.locs("type-definition")
}
func (m *mockLSP) Implementation(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error) {
	return m.locs("implementation")
}
func (m *mockLSP) References(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error) {
	return m.locs("references")
}
func (m *mockLSP) Rename(context.Context, string, lsp.Position, string) (*lsp.WorkspaceEdit, error) {
	m.called = append(m.called, "rename")
	return &lsp.WorkspaceEdit{}, nil
}
func (m *mockLSP) Formatting(context.Context, string, int) ([]lsp.TextEdit, error) {
	m.called = append(m.called, "formatting")
	return m.edits, nil
}
func (m *mockLSP) RangeFormatting(context.Context, string, lsp.Range, int) ([]lsp.TextEdit, error) {
	m.called = append(m.called, "rangeFormatting")
	return m.edits, nil
}
func (m *mockLSP) CodeAction(context.Context, string, lsp.Range, []lsp.Diagnostic) ([]lsp.CodeAction, error) {
	m.called = append(m.called, "codeAction")
	return m.actions, nil
}
func (m *mockLSP) SignatureHelp(context.Context, string, lsp.Position) (*lsp.SignatureHelp, error) {
	m.called = append(m.called, "signatureHelp")
	var sigs []lsp.SignatureInformation
	for _, label := range m.signatures {
		sigs = append(sigs, lsp.SignatureInformation{Label: label})
	}
	return &lsp.SignatureHelp{Signatures: sigs}, nil
}
func (m *mockLSP) WorkspaceSymbol(context.Context, string) ([]lsp.SymbolInformation, error) {
	m.called = append(m.called, "workspaceSymbol")
	return m.symbols, nil
}
func (m *mockLSP) DocumentSymbol(context.Context, string) ([]lsp.SymbolInformation, error) {
	m.called = append(m.called, "documentSymbol")
	return m.symbols, nil
}

func attachMockLSP(e *Editor, m *mockLSP) {
	e.lspClient = m
	e.lspResultCh = make(chan lspResult, 32)
}

func drainLSP(t *testing.T, e *Editor) {
	t.Helper()
	select {
	case res := <-e.lspResultCh:
		e.applyLSPResult(res)
	case <-time.After(time.Second):
		t.Fatal("no LSP result posted")
	}
}

func TestHelixLSPNavigationAndPickers(t *testing.T) {
	uri := "file:///mock/main.go"
	m := &mockLSP{
		locations: []lsp.Location{{
			URI:   uri,
			Range: lsp.Range{Start: lsp.Position{Line: 0, Character: 2}, End: lsp.Position{Line: 0, Character: 4}},
		}},
	}
	e := NewBuffer("abcdef")
	e.Buffer().SetPath("/mock/main.go")
	attachMockLSP(e, m)

	for action, want := range map[string]string{
		"goto_definition":      "definition",
		"goto_declaration":     "declaration",
		"goto_type_definition": "type-definition",
		"goto_implementation":  "implementation",
		"goto_reference":       "references",
	} {
		m.called = nil
		e.runAction(action)
		drainLSP(t, e)
		if len(m.called) != 1 || m.called[0] != want {
			t.Fatalf("%s called %v, want [%s]", action, m.called, want)
		}
		if got := e.Selections().Main().Head; got != 2 {
			t.Fatalf("%s head = %d, want 2", action, got)
		}
		if action == "goto_reference" {
			// references keeps its summary message rather than jumping.
			e.sels = selection.New(0, 0)
		}
	}
}

func TestHelixLSPCodeActionSignatureFormatAndSymbols(t *testing.T) {
	uri := "file:///mock/main.go"
	edit := lsp.TextEdit{
		Range:   lsp.Range{Start: lsp.Position{Line: 0, Character: 0}, End: lsp.Position{Line: 0, Character: 1}},
		NewText: "Z",
	}
	m := &mockLSP{
		edits:      []lsp.TextEdit{edit},
		signatures: []string{"foo(a int)"},
		actions: []lsp.CodeAction{{
			Title: "Replace a with Z",
			Edit:  &lsp.WorkspaceEdit{Changes: map[string][]lsp.TextEdit{uri: {edit}}},
		}},
		symbols: []lsp.SymbolInformation{{
			Name:     "foo",
			Location: lsp.Location{URI: uri, Range: lsp.Range{Start: lsp.Position{Line: 0, Character: 0}}},
		}},
		diagnostics: []lsp.Diagnostic{{Message: "bad a", Range: edit.Range}},
	}
	e := NewBuffer("abc")
	e.Buffer().SetPath("/mock/main.go")
	attachMockLSP(e, m)
	e.handleLSPEvent(lsp.Notification{
		Method: "textDocument/publishDiagnostics",
		Params: mustJSON(map[string]any{"uri": uri, "diagnostics": m.diagnostics}),
	})

	e.runAction("format_selections")
	drainLSP(t, e)
	if len(m.called) == 0 || m.called[len(m.called)-1] != "formatting" {
		t.Fatalf("format_selections called %v, want formatting", m.called)
	}
	if e.Buffer().String() != "Zbc" {
		t.Fatalf("after format = %q", e.Buffer().String())
	}

	e.sels = selection.New(0, 1)
	e.runAction("format_selections")
	drainLSP(t, e)
	if got := m.called[len(m.called)-1]; got != "rangeFormatting" {
		t.Fatalf("format_selections with selection called %s, want rangeFormatting", got)
	}

	e.runAction("signature_help")
	drainLSP(t, e)
	if e.message != "foo(a int)" {
		t.Fatalf("signature help message = %q", e.message)
	}

	e.runAction("code_action")
	drainLSP(t, e)
	if !e.pickerActive || e.pickerKind != "code action" || len(e.popupLines) != 1 {
		t.Fatalf("code action picker = %v %v %v", e.pickerActive, e.pickerKind, e.popupLines)
	}
	enter(e)
	if e.Buffer().String() != "Zbc" || e.message != "applied code action: Replace a with Z" {
		t.Fatalf("after code action = %q / %q", e.Buffer().String(), e.message)
	}

	e.runAction("workspace_symbol_picker")
	if e.cmdline != "workspace-symbol " {
		t.Fatalf("workspace symbol prompt = %q", e.cmdline)
	}
	typeKeys(e, "foo")
	enter(e)
	drainLSP(t, e)
	if !e.pickerActive || e.pickerKind != "workspace symbols" {
		t.Fatalf("workspace symbol picker = %v %v", e.pickerActive, e.pickerKind)
	}

	e.runAction("diagnostics_picker")
	if !e.pickerActive || e.pickerKind != "diagnostics" {
		t.Fatalf("diagnostics picker = %v %v", e.pickerActive, e.pickerKind)
	}
	esc(e)
	e.runAction("workspace_diagnostics_picker")
	if !e.pickerActive || e.pickerKind != "workspace diagnostics" {
		t.Fatalf("workspace diagnostics picker = %v %v", e.pickerActive, e.pickerKind)
	}
	esc(e)

	e.runAction("rename_symbol")
	if e.cmdline != "rename " {
		t.Fatalf("rename symbol prompt = %q", e.cmdline)
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
