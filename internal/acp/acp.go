// Package acp is a minimal Agent Client Protocol client. It starts a coding
// agent, sends it one prompt, and returns the agent's text reply.
//
// The client offers the agent no file system or terminal access, runs it in
// an empty temporary directory, and rejects every permission request, so the
// agent can answer only from the prompt it is given.
package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// protocolVersion is the ACP major version this client speaks.
const protocolVersion = 1

// cancelGrace is how long an agent may take to stop after session/cancel
// before it is killed.
const cancelGrace = 2 * time.Second

// Agent is a configured ACP agent command.
type Agent struct {
	Command string
	Args    []string
	// Env adds KEY=VALUE entries to the inherited environment.
	Env []string
	// Label names the agent in messages instead of its command line.
	Label string
	// ClientVersion is reported to the agent as store's version.
	ClientVersion string
}

// Name describes the agent for messages.
func (a Agent) Name() string {
	if a.Label != "" {
		return a.Label
	}
	return strings.TrimSpace(strings.Join(append([]string{a.Command}, a.Args...), " "))
}

type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *rpcError        `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("%s (code %d)", e.Message, e.Code) }

type conn struct {
	w       io.Writer
	writeMu sync.Mutex
	nextID  int

	mu      sync.Mutex
	pending map[int]chan message
	closed  error

	session string
	reply   strings.Builder
}

// Ask runs one prompt turn and returns the agent's message text. Canceling
// ctx sends session/cancel and stops the agent.
func (a Agent) Ask(ctx context.Context, prompt string) (string, error) {
	if strings.TrimSpace(a.Command) == "" {
		return "", errors.New("no agent command is configured")
	}
	dir, err := os.MkdirTemp("", "store-agent-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	cmd := exec.Command(a.Command, a.Args...)
	cmd.Dir = dir
	if len(a.Env) > 0 {
		cmd.Env = append(os.Environ(), a.Env...)
	}
	var stderr tailBuffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("cannot start agent %q: %w", a.Command, err)
	}
	exited := make(chan struct{})
	go func() {
		cmd.Wait()
		close(exited)
	}()
	defer func() {
		stdin.Close()
		select {
		case <-exited:
		case <-time.After(cancelGrace):
			cmd.Process.Kill()
			<-exited
		}
	}()

	c := &conn{w: stdin, pending: map[int]chan message{}}
	go c.readLoop(stdout)

	reply, err := c.run(ctx, a, dir, prompt)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if tail := strings.TrimSpace(stderr.String()); tail != "" {
			err = fmt.Errorf("%w\nagent output:\n%s", err, tail)
		}
		return "", fmt.Errorf("agent %q: %w", a.Name(), err)
	}
	return reply, nil
}

func (c *conn) run(ctx context.Context, a Agent, dir, text string) (string, error) {
	version := a.ClientVersion
	if version == "" {
		version = "dev"
	}
	var init struct {
		ProtocolVersion int `json:"protocolVersion"`
	}
	if err := c.call(ctx, "initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"clientCapabilities": map[string]any{
			"fs":       map[string]bool{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
		"clientInfo": map[string]string{"name": "store", "version": version},
	}, &init); err != nil {
		return "", fmt.Errorf("initialize: %w", err)
	}
	if init.ProtocolVersion != protocolVersion {
		return "", fmt.Errorf("agent speaks ACP version %d; store supports version %d", init.ProtocolVersion, protocolVersion)
	}

	var session struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.call(ctx, "session/new", map[string]any{"cwd": dir, "mcpServers": []any{}}, &session); err != nil {
		return "", fmt.Errorf("new session: %w", err)
	}
	if session.SessionID == "" {
		return "", errors.New("agent returned no session ID")
	}
	c.mu.Lock()
	c.session = session.SessionID
	c.mu.Unlock()
	return c.prompt(ctx, text)
}

func (c *conn) prompt(ctx context.Context, text string) (string, error) {
	var result struct {
		StopReason string `json:"stopReason"`
	}
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	err := c.call(ctx, "session/prompt", map[string]any{
		"sessionId": session,
		"prompt":    []map[string]string{{"type": "text", "text": text}},
	}, &result)
	if err != nil {
		return "", err
	}
	switch result.StopReason {
	case "end_turn":
	case "cancelled":
		return "", context.Canceled
	case "refusal":
		return "", errors.New("the agent refused to answer")
	case "max_tokens", "max_turn_requests":
		return "", fmt.Errorf("the agent stopped before finishing (%s)", result.StopReason)
	default:
		return "", fmt.Errorf("the agent stopped unexpectedly (%q)", result.StopReason)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reply.String(), nil
}

// call sends a request and waits for its response. If ctx ends first, the
// prompt turn is canceled.
func (c *conn) call(ctx context.Context, method string, params, result any) error {
	c.mu.Lock()
	if c.closed != nil {
		c.mu.Unlock()
		return c.closed
	}
	c.nextID++
	id := c.nextID
	ch := make(chan message, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	raw, _ := json.Marshal(id)
	rawID := json.RawMessage(raw)
	if err := c.send(message{ID: &rawID, Method: method, Params: mustJSON(params)}); err != nil {
		return err
	}
	var msg message
	select {
	case msg = <-ch:
	case <-ctx.Done():
		c.mu.Lock()
		session := c.session
		c.mu.Unlock()
		if session != "" {
			c.send(message{Method: "session/cancel", Params: mustJSON(map[string]string{"sessionId": session})})
		}
		return ctx.Err()
	}
	if msg.Error != nil {
		return msg.Error
	}
	if msg.Method == "" && msg.ID == nil {
		c.mu.Lock()
		err := c.closed
		c.mu.Unlock()
		return err
	}
	if result != nil && len(msg.Result) > 0 {
		if err := json.Unmarshal(msg.Result, result); err != nil {
			return fmt.Errorf("unexpected %s response: %w", method, err)
		}
	}
	return nil
}

func (c *conn) send(msg message) error {
	msg.JSONRPC = "2.0"
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.w.Write(append(data, '\n'))
	return err
}

func (c *conn) readLoop(r io.Reader) {
	reader := bufio.NewReader(r)
	var err error
	for {
		var line []byte
		line, err = reader.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			var msg message
			if jsonErr := json.Unmarshal(trimmed, &msg); jsonErr == nil {
				c.handle(msg)
			}
		}
		if err != nil {
			break
		}
	}
	if err == io.EOF {
		err = errors.New("the agent exited before answering")
	}
	c.mu.Lock()
	c.closed = err
	for id, ch := range c.pending {
		ch <- message{}
		delete(c.pending, id)
	}
	c.mu.Unlock()
}

func (c *conn) handle(msg message) {
	switch {
	case msg.Method == "" && msg.ID != nil:
		var id int
		if json.Unmarshal(*msg.ID, &id) != nil {
			return
		}
		c.mu.Lock()
		ch, ok := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ok {
			ch <- msg
		}
	case msg.Method == "session/update":
		var p struct {
			Update struct {
				SessionUpdate string `json:"sessionUpdate"`
				Content       struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"update"`
		}
		if json.Unmarshal(msg.Params, &p) == nil && p.Update.SessionUpdate == "agent_message_chunk" && p.Update.Content.Type == "text" {
			c.mu.Lock()
			c.reply.WriteString(p.Update.Content.Text)
			c.mu.Unlock()
		}
	case msg.Method == "session/request_permission" && msg.ID != nil:
		// The agent gets no tools: reject every request.
		c.send(message{ID: msg.ID, Result: mustJSON(map[string]any{"outcome": rejection(msg.Params)})})
	case msg.ID != nil:
		// store offers no file system or terminal methods.
		c.send(message{ID: msg.ID, Error: &rpcError{Code: -32601, Message: "method not supported by store: " + msg.Method}})
	}
}

// rejection picks a reject option when the agent offers one, or cancels.
func rejection(params json.RawMessage) map[string]string {
	var p struct {
		Options []struct {
			OptionID string `json:"optionId"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	json.Unmarshal(params, &p)
	for _, kind := range []string{"reject_once", "reject_always"} {
		for _, o := range p.Options {
			if o.Kind == kind {
				return map[string]string{"outcome": "selected", "optionId": o.OptionID}
			}
		}
	}
	return map[string]string{"outcome": "cancelled"}
}

func mustJSON(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

// tailBuffer keeps the last few KiB an agent writes to stderr for errors.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

const tailLimit = 4 << 10

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > tailLimit {
		t.buf = t.buf[len(t.buf)-tailLimit:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
