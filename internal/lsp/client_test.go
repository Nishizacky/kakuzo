package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"
)

// fakeServer serves exactly one request and returns result JSON, letting tests
// verify the LSP method name and the decoded response type.
func fakeServer(t *testing.T, wantMethod, result string) *Client {
	t.Helper()
	toServerR, toServerW := net.Pipe()
	fromServerR, fromServerW := net.Pipe()
	t.Cleanup(func() {
		_ = toServerW.Close()
		_ = fromServerW.Close()
	})
	c := newClient(nil, toServerW, fromServerR)
	go c.readLoop()
	go func() {
		defer fromServerW.Close()
		r := bufio.NewReader(toServerR)
		msg, err := readMessage(r)
		if err != nil {
			return
		}
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(msg, &req); err != nil {
			return
		}
		if req.Method != wantMethod {
			_ = writeMessage(fromServerW, map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"error": map[string]any{"code": -32601, "message": fmt.Sprintf("want %s, got %s", wantMethod, req.Method)},
			})
			return
		}
		_ = writeMessage(fromServerW, map[string]any{
			"jsonrpc": "2.0", "id": req.ID, "result": json.RawMessage(result),
		})
	}()
	return c
}

func TestExtendedLSPMethods(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	pos := Position{Line: 1, Character: 2}
	rng := Range{Start: pos, End: pos}
	loc := `{"uri":"file:///a.go","range":{"start":{"line":1,"character":2},"end":{"line":1,"character":5}}}`

	for _, tc := range []struct {
		name   string
		method string
		result string
		call   func(*Client) error
	}{
		{"Declaration", "textDocument/declaration", loc, func(c *Client) error {
			locs, err := c.Declaration(ctx, "file:///a.go", pos)
			if err == nil && len(locs) != 1 {
				return fmt.Errorf("locs = %v", locs)
			}
			return err
		}},
		{"TypeDefinition", "textDocument/typeDefinition", loc, func(c *Client) error {
			locs, err := c.TypeDefinition(ctx, "file:///a.go", pos)
			if err == nil && len(locs) != 1 {
				return fmt.Errorf("locs = %v", locs)
			}
			return err
		}},
		{"Implementation", "textDocument/implementation", "[" + loc + "]", func(c *Client) error {
			locs, err := c.Implementation(ctx, "file:///a.go", pos)
			if err == nil && len(locs) != 1 {
				return fmt.Errorf("locs = %v", locs)
			}
			return err
		}},
		{"CodeAction", "textDocument/codeAction", `[{"title":"Fix it"}]`, func(c *Client) error {
			actions, err := c.CodeAction(ctx, "file:///a.go", rng, nil)
			if err == nil && (len(actions) != 1 || actions[0].Title != "Fix it") {
				return fmt.Errorf("actions = %v", actions)
			}
			return err
		}},
		{"SignatureHelp", "textDocument/signatureHelp", `{"signatures":[{"label":"f(x int)"}]}`, func(c *Client) error {
			help, err := c.SignatureHelp(ctx, "file:///a.go", pos)
			if err == nil && (help == nil || len(help.Signatures) != 1 || help.Signatures[0].Label != "f(x int)") {
				return fmt.Errorf("help = %v", help)
			}
			return err
		}},
		{"WorkspaceSymbol", "workspace/symbol", `[{"name":"Foo","location":` + loc + `}]`, func(c *Client) error {
			syms, err := c.WorkspaceSymbol(ctx, "Foo")
			if err == nil && (len(syms) != 1 || syms[0].Name != "Foo") {
				return fmt.Errorf("syms = %v", syms)
			}
			return err
		}},
		{"RangeFormatting", "textDocument/rangeFormatting", `[{"range":` + rngJSON(rng) + `,"newText":"x"}]`, func(c *Client) error {
			edits, err := c.RangeFormatting(ctx, "file:///a.go", rng, 4)
			if err == nil && (len(edits) != 1 || edits[0].NewText != "x") {
				return fmt.Errorf("edits = %v", edits)
			}
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fakeServer(t, tc.method, tc.result)
			if err := tc.call(c); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func rngJSON(r Range) string {
	b, _ := json.Marshal(r)
	return string(b)
}
