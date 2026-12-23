package lsp

import (
	"context"
	"encoding/json"
	"time"
)

// Initialize performs the LSP initialize/initialized handshake.
func (c *Client) Initialize(rootURI string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	params := map[string]any{
		"processId": nil,
		"rootUri":   rootURI,
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"publishDiagnostics":      map[string]any{},
				"definitionProvider":      true,
				"declarationProvider":     true,
				"typeDefinitionProvider":  true,
				"implementationProvider":  true,
				"referencesProvider":      true,
				"renameProvider":          true,
				"hoverProvider":           true,
				"codeActionProvider":      true,
				"signatureHelpProvider":   map[string]any{},
				"formattingProvider":      true,
				"rangeFormattingProvider": true,
				"documentSymbolProvider":  true,
				"completion": map[string]any{
					"completionItem": map[string]any{"snippetSupport": false},
				},
			},
			"workspace": map[string]any{
				"symbolProvider": true,
			},
		},
	}
	var result json.RawMessage
	if err := c.Request(ctx, "initialize", params, &result); err != nil {
		return err
	}
	return c.Notify("initialized", map[string]any{})
}

func (c *Client) DidOpen(item TextDocumentItem) error {
	return c.Notify("textDocument/didOpen", DidOpenTextDocumentParams{TextDocument: item})
}

func (c *Client) DidChange(uri, text string, version int) error {
	return c.Notify("textDocument/didChange", DidChangeTextDocumentParams{
		TextDocument:   VersionedTextDocumentIdentifier{URI: uri, Version: version},
		ContentChanges: []TextDocumentContentChangeEvent{{Text: text}},
	})
}

func (c *Client) DidClose(uri string) error {
	return c.Notify("textDocument/didClose", DidCloseTextDocumentParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
	})
}

func (c *Client) Completion(ctx context.Context, uri string, pos Position) ([]CompletionItem, error) {
	params := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: pos}
	var raw json.RawMessage
	if err := c.Request(ctx, "textDocument/completion", params, &raw); err != nil {
		return nil, err
	}
	var list CompletionList
	if err := json.Unmarshal(raw, &list); err == nil && list.Items != nil {
		return list.Items, nil
	}
	var items []CompletionItem
	if err := json.Unmarshal(raw, &items); err == nil {
		return items, nil
	}
	return nil, nil
}

func (c *Client) Hover(ctx context.Context, uri string, pos Position) (string, error) {
	params := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: pos}
	var res HoverResult
	if err := c.Request(ctx, "textDocument/hover", params, &res); err != nil {
		return "", err
	}
	return HoverText(res.Contents), nil
}

// locationRequest handles the Location | Location[] | LocationLink[] | null
// shapes allowed by LSP definition/declaration/implementation requests.
func (c *Client) locationRequest(ctx context.Context, method string, params any) ([]Location, error) {
	var raw json.RawMessage
	if err := c.Request(ctx, method, params, &raw); err != nil {
		return nil, err
	}
	var locs []Location
	if json.Unmarshal(raw, &locs) == nil && locs != nil {
		return locs, nil
	}
	var links []LocationLink
	if json.Unmarshal(raw, &links) == nil && links != nil {
		for _, l := range links {
			locs = append(locs, Location{URI: l.TargetURI, Range: l.TargetSelection})
		}
		return locs, nil
	}
	var single Location
	if json.Unmarshal(raw, &single) == nil && single.URI != "" {
		return []Location{single}, nil
	}
	return nil, nil
}

func (c *Client) Definition(ctx context.Context, uri string, pos Position) ([]Location, error) {
	params := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: pos}
	return c.locationRequest(ctx, "textDocument/definition", params)
}

func (c *Client) Declaration(ctx context.Context, uri string, pos Position) ([]Location, error) {
	params := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: pos}
	return c.locationRequest(ctx, "textDocument/declaration", params)
}

func (c *Client) TypeDefinition(ctx context.Context, uri string, pos Position) ([]Location, error) {
	params := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: pos}
	return c.locationRequest(ctx, "textDocument/typeDefinition", params)
}

func (c *Client) Implementation(ctx context.Context, uri string, pos Position) ([]Location, error) {
	params := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: pos}
	return c.locationRequest(ctx, "textDocument/implementation", params)
}

func (c *Client) References(ctx context.Context, uri string, pos Position) ([]Location, error) {
	params := map[string]any{
		"textDocument": TextDocumentIdentifier{URI: uri},
		"position":     pos,
		"context":      map[string]any{"includeDeclaration": true},
	}
	var locs []Location
	if err := c.Request(ctx, "textDocument/references", params, &locs); err != nil {
		return nil, err
	}
	return locs, nil
}

func (c *Client) Rename(ctx context.Context, uri string, pos Position, newName string) (*WorkspaceEdit, error) {
	params := RenameParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     pos,
		NewName:      newName,
	}
	var edit WorkspaceEdit
	if err := c.Request(ctx, "textDocument/rename", params, &edit); err != nil {
		return nil, err
	}
	return &edit, nil
}

func (c *Client) Formatting(ctx context.Context, uri string, tabSize int) ([]TextEdit, error) {
	params := DocumentFormattingParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Options:      FormattingOptions{TabSize: tabSize, InsertSpaces: true},
	}
	var edits []TextEdit
	if err := c.Request(ctx, "textDocument/formatting", params, &edits); err != nil {
		return nil, err
	}
	return edits, nil
}

func (c *Client) CodeAction(ctx context.Context, uri string, rng Range, diags []Diagnostic) ([]CodeAction, error) {
	params := CodeActionParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Range:        rng,
		Context:      CodeActionContext{Diagnostics: diags},
	}
	var actions []CodeAction
	if err := c.Request(ctx, "textDocument/codeAction", params, &actions); err != nil {
		return nil, err
	}
	return actions, nil
}

func (c *Client) SignatureHelp(ctx context.Context, uri string, pos Position) (*SignatureHelp, error) {
	params := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: pos}
	var help SignatureHelp
	if err := c.Request(ctx, "textDocument/signatureHelp", params, &help); err != nil {
		return nil, err
	}
	return &help, nil
}

func (c *Client) WorkspaceSymbol(ctx context.Context, query string) ([]SymbolInformation, error) {
	var symbols []SymbolInformation
	if err := c.Request(ctx, "workspace/symbol", WorkspaceSymbolParams{Query: query}, &symbols); err != nil {
		return nil, err
	}
	return symbols, nil
}

// DocumentSymbol requests a flat SymbolInformation list by flattening the
// hierarchical DocumentSymbol[] servers usually return.
func (c *Client) DocumentSymbol(ctx context.Context, uri string) ([]SymbolInformation, error) {
	params := DocumentSymbolParams{TextDocument: TextDocumentIdentifier{URI: uri}}
	var raw json.RawMessage
	if err := c.Request(ctx, "textDocument/documentSymbol", params, &raw); err != nil {
		return nil, err
	}
	var flat []SymbolInformation
	if err := json.Unmarshal(raw, &flat); err == nil && flat != nil {
		return flat, nil
	}
	var tree []DocumentSymbol
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, nil
	}
	var out []SymbolInformation
	var walk func([]DocumentSymbol)
	walk = func(list []DocumentSymbol) {
		for _, s := range list {
			out = append(out, SymbolInformation{
				Name:     s.Name,
				Kind:     s.Kind,
				Location: Location{URI: uri, Range: s.SelectionRange},
			})
			walk(s.Children)
		}
	}
	walk(tree)
	return out, nil
}

func (c *Client) RangeFormatting(ctx context.Context, uri string, rng Range, tabSize int) ([]TextEdit, error) {
	params := DocumentRangeFormattingParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Range:        rng,
		Options:      FormattingOptions{TabSize: tabSize, InsertSpaces: true},
	}
	var edits []TextEdit
	if err := c.Request(ctx, "textDocument/rangeFormatting", params, &edits); err != nil {
		return nil, err
	}
	return edits, nil
}

// Name returns the executable name of the server process.
func (c *Client) Name() string {
	if c.cmd != nil && len(c.cmd.Args) > 0 {
		return c.cmd.Args[0]
	}
	return "lsp"
}
