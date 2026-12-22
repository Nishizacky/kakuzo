package lsp

import (
	"context"
	"encoding/json"
	"fmt"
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
				"publishDiagnostics": map[string]any{},
				"completion": map[string]any{
					"completionItem": map[string]any{"snippetSupport": false},
				},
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

func (c *Client) Definition(ctx context.Context, uri string, pos Position) ([]Location, error) {
	params := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: pos}
	var raw json.RawMessage
	if err := c.Request(ctx, "textDocument/definition", params, &raw); err != nil {
		return nil, err
	}
	var locs []Location
	if json.Unmarshal(raw, &locs) == nil {
		return locs, nil
	}
	var links []LocationLink
	if json.Unmarshal(raw, &links) == nil {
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

// Name returns the executable name of the server process.
func (c *Client) Name() string {
	if c.cmd != nil && c.cmd.Path != "" {
		return fmt.Sprintf("%s", c.cmd.Args[0])
	}
	return "lsp"
}
