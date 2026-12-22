// Package lsp implements a dependency-free LSP client over JSON-RPC 2.0 stdio.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// Notification is an unsolicited message from the language server.
type Notification struct {
	Method string
	Params json.RawMessage
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Client manages one language server process.
type Client struct {
	cmd       *exec.Cmd
	in        io.WriteCloser
	reader    *bufio.Reader
	mu        sync.Mutex
	nextID    int
	pending   map[string]chan rpcMessage
	notify    chan Notification
	done      chan struct{}
	closeOnce sync.Once
}

// Start launches a language server command with stdio pipes.
func Start(command []string) (*Client, error) {
	if len(command) == 0 {
		return nil, errors.New("empty LSP command")
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stderr = io.Discard
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := newClient(cmd, in, out)
	go c.readLoop()
	return c, nil
}

func newClient(cmd *exec.Cmd, in io.WriteCloser, out io.ReadCloser) *Client {
	return &Client{
		cmd:     cmd,
		in:      in,
		reader:  bufio.NewReader(out),
		pending: make(map[string]chan rpcMessage),
		notify:  make(chan Notification, 128),
		done:    make(chan struct{}),
	}
}

func (c *Client) Notifications() <-chan Notification { return c.notify }
func (c *Client) Done() <-chan struct{}              { return c.done }

func (c *Client) writeMessage(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return writeMessage(c.in, v)
}

func writeMessage(w io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

func (c *Client) readLoop() {
	defer close(c.done)
	for {
		body, err := readMessage(c.reader)
		if err != nil {
			c.failPending(err)
			return
		}
		var msg rpcMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			continue
		}
		if len(msg.ID) > 0 && msg.Method != "" {
			// Incoming server request.
			c.handleServerRequest(msg)
			continue
		}
		if len(msg.ID) > 0 {
			key := string(msg.ID)
			c.mu.Lock()
			ch := c.pending[key]
			delete(c.pending, key)
			c.mu.Unlock()
			if ch != nil {
				ch <- msg
			}
			continue
		}
		if msg.Method != "" {
			n := Notification{Method: msg.Method, Params: msg.Params}
			select {
			case c.notify <- n:
			default:
				// Keep the most recent notification (diagnostics) if saturated.
				select {
				case <-c.notify:
				default:
				}
				select {
				case c.notify <- n:
				default:
				}
			}
		}
	}
}

func (c *Client) handleServerRequest(msg rpcMessage) {
	var result any
	var rpcErr *rpcError
	switch msg.Method {
	case "workspace/configuration":
		var params struct {
			Items []json.RawMessage `json:"items"`
		}
		_ = json.Unmarshal(msg.Params, &params)
		result = make([]map[string]any, len(params.Items))
	case "client/registerCapability", "client/unregisterCapability", "window/workDoneProgress/create":
		result = nil
	default:
		rpcErr = &rpcError{Code: -32601, Message: "method not found: " + msg.Method}
	}
	resp := map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(msg.ID)}
	if rpcErr != nil {
		resp["error"] = rpcErr
	} else {
		resp["result"] = result
	}
	_ = c.writeMessage(resp)
}

func (c *Client) failPending(err error) {
	c.mu.Lock()
	pending := c.pending
	c.pending = make(map[string]chan rpcMessage)
	c.mu.Unlock()
	msg := rpcMessage{Error: &rpcError{Code: -32000, Message: err.Error()}}
	for _, ch := range pending {
		ch <- msg
	}
}

// Notify sends a JSON-RPC notification.
func (c *Client) Notify(method string, params any) error {
	return c.writeMessage(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

// Request sends a JSON-RPC request and waits for its response or ctx cancellation.
func (c *Client) Request(ctx context.Context, method string, params any, result any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	key := strconv.Itoa(id)
	ch := make(chan rpcMessage, 1)
	c.pending[key] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, key)
		c.mu.Unlock()
	}()

	if err := c.writeMessage(map[string]any{
		"jsonrpc": "2.0", "id": id, "method": method, "params": params,
	}); err != nil {
		return err
	}
	select {
	case resp := <-ch:
		if resp.Error != nil {
			return fmt.Errorf("%s: %s (%d)", method, resp.Error.Message, resp.Error.Code)
		}
		if result != nil && len(resp.Result) > 0 && string(resp.Result) != "null" {
			return json.Unmarshal(resp.Result, result)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return errors.New("language server exited")
	}
}

// Close terminates the language server process.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		_ = c.Notify("shutdown", nil)
		_ = c.Notify("exit", nil)
		_ = c.in.Close()
		if c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		err = c.cmd.Wait()
	})
	return err
}

func readMessage(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "content-length:") {
			n, convErr := strconv.Atoi(strings.TrimSpace(lower[len("content-length:"):]))
			if convErr == nil {
				length = n
			}
		}
	}
	if length < 0 || length > 32<<20 {
		return nil, errors.New("invalid Content-Length")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return body, nil
}
