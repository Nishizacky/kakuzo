package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestReadMessage(t *testing.T) {
	body := `{"jsonrpc":"2.0","method":"window/showMessage","params":{"message":"中😀"}}`
	input := "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
	got, err := readMessage(bufio.NewReader(strings.NewReader(input)))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Fatalf("got %q", got)
	}
}

func TestRPCRequestAndNotification(t *testing.T) {
	toServerR, toServerW := net.Pipe()
	fromServerR, fromServerW := net.Pipe()
	defer toServerW.Close()
	defer fromServerW.Close()

	c := newClient(nil, toServerW, fromServerR)
	go c.readLoop()

	serverErr := make(chan error, 1)
	go func() {
		r := bufio.NewReader(toServerR)
		msg, err := readMessage(r)
		if err != nil {
			serverErr <- err
			return
		}
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(msg, &req); err != nil {
			serverErr <- err
			return
		}
		if req.Method != "initialize" {
			serverErr <- fmt.Errorf("unexpected method: %s", req.Method)
			return
		}
		if err := writeMessage(fromServerW, map[string]any{
			"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"capabilities": map[string]any{}},
		}); err != nil {
			serverErr <- err
			return
		}
		if err := writeMessage(fromServerW, Notification{
			Method: "textDocument/publishDiagnostics",
			Params: json.RawMessage(`{"uri":"file:///a.go","diagnostics":[]}`),
		}); err != nil {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var res json.RawMessage
	if err := c.Request(ctx, "initialize", map[string]any{}, &res); err != nil {
		t.Fatalf("Request: %v", err)
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("server: %v", err)
	}
	select {
	case n := <-c.Notifications():
		if n.Method != "textDocument/publishDiagnostics" {
			t.Fatalf("notification = %q", n.Method)
		}
	case <-time.After(time.Second):
		t.Fatal("expected notification")
	}
}

func TestURIHelpers(t *testing.T) {
	u := URIFromPath("/tmp/hello world.go")
	if u != "file:///tmp/hello%20world.go" {
		t.Fatalf("URIFromPath = %q", u)
	}
	if got := PathFromURI(u); got != "/tmp/hello world.go" {
		t.Fatalf("PathFromURI = %q", got)
	}
}

