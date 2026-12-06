package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as a fake agent when FAKE_ACP_MODE is set.
func TestMain(m *testing.M) {
	if mode := os.Getenv("FAKE_ACP_MODE"); mode != "" {
		fakeAgent(mode)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeAgent(mode string) {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	write := func(v any) {
		data, _ := json.Marshal(v)
		fmt.Println(string(data))
	}
	var permissionAnswer string
	for in.Scan() {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		json.Unmarshal(in.Bytes(), &msg)
		switch msg.Method {
		case "initialize":
			var p struct {
				ClientCapabilities struct {
					FS       map[string]bool `json:"fs"`
					Terminal bool            `json:"terminal"`
				} `json:"clientCapabilities"`
			}
			json.Unmarshal(msg.Params, &p)
			if p.ClientCapabilities.Terminal || p.ClientCapabilities.FS["readTextFile"] || p.ClientCapabilities.FS["writeTextFile"] {
				fmt.Fprintln(os.Stderr, "client offered capabilities")
				os.Exit(3)
			}
			version := 1
			if mode == "badversion" {
				version = 99
			}
			write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"protocolVersion": version}})
		case "session/new":
			var p struct {
				Cwd string `json:"cwd"`
			}
			json.Unmarshal(msg.Params, &p)
			wd, _ := os.Getwd()
			entries, _ := os.ReadDir(wd)
			if p.Cwd == "" || len(entries) != 0 {
				fmt.Fprintln(os.Stderr, "working directory is not empty")
				os.Exit(3)
			}
			write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"sessionId": "s1"}})
		case "session/prompt":
			if mode == "crash" {
				fmt.Fprintln(os.Stderr, "boom")
				os.Exit(2)
			}
			if mode == "hang" {
				continue
			}
			var p struct {
				Prompt []struct{ Text string } `json:"prompt"`
			}
			json.Unmarshal(msg.Params, &p)
			// Ask for a tool and a file before answering.
			write(map[string]any{"jsonrpc": "2.0", "id": 100, "method": "session/request_permission", "params": map[string]any{
				"sessionId": "s1", "toolCall": map[string]any{"toolCallId": "t1"},
				"options": []map[string]string{{"optionId": "yes", "name": "Allow", "kind": "allow_once"}, {"optionId": "no", "name": "Reject", "kind": "reject_once"}},
			}})
			write(map[string]any{"jsonrpc": "2.0", "id": 101, "method": "fs/read_text_file", "params": map[string]any{"sessionId": "s1", "path": "/etc/hosts"}})
			// Wait for both answers.
			for range 2 {
				in.Scan()
				var answer struct {
					ID     int             `json:"id"`
					Result json.RawMessage `json:"result"`
					Error  json.RawMessage `json:"error"`
				}
				json.Unmarshal(in.Bytes(), &answer)
				if answer.ID == 100 {
					permissionAnswer = string(answer.Result)
				} else if answer.Error == nil {
					fmt.Fprintln(os.Stderr, "file read was allowed")
					os.Exit(3)
				}
			}
			for _, chunk := range []string{"echo: ", p.Prompt[0].Text, " | " + permissionAnswer} {
				write(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{
					"sessionId": "s1", "update": map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": chunk}},
				}})
			}
			write(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{
				"sessionId": "s1", "update": map[string]any{"sessionUpdate": "agent_thought_chunk", "content": map[string]string{"type": "text", "text": "hidden thought"}},
			}})
			stop := "end_turn"
			if mode == "refuse" {
				stop = "refusal"
			}
			write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"stopReason": stop}})
		case "session/cancel":
			os.Exit(0)
		}
	}
}

func fakeAgentFor(t *testing.T, mode string) Agent {
	t.Helper()
	t.Setenv("FAKE_ACP_MODE", mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Agent{Command: exe}
}

func TestAskReturnsMessageTextAndRejectsTools(t *testing.T) {
	agent := fakeAgentFor(t, "ok")
	reply, err := agent.Ask(context.Background(), "hello")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(reply, "echo: hello | ") {
		t.Fatalf("reply = %q", reply)
	}
	if !strings.Contains(reply, `"optionId":"no"`) || !strings.Contains(reply, `"outcome":"selected"`) {
		t.Fatalf("permission was not rejected: %q", reply)
	}
	if strings.Contains(reply, "hidden thought") {
		t.Fatalf("reply included thought chunks: %q", reply)
	}
}

func TestAskReportsAgentFailures(t *testing.T) {
	for mode, want := range map[string]string{
		"crash":      "boom",
		"refuse":     "refused",
		"badversion": "version 99",
	} {
		t.Run(mode, func(t *testing.T) {
			_, err := fakeAgentFor(t, mode).Ask(context.Background(), "hello")
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want %q", err, want)
			}
		})
	}
	if _, err := (Agent{Command: "/nonexistent/agent"}).Ask(context.Background(), "x"); err == nil {
		t.Fatal("missing agent command succeeded")
	}
}

func TestAskCancels(t *testing.T) {
	agent := fakeAgentFor(t, "hang")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := agent.Ask(ctx, "hello")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v", err)
	}
	if time.Since(start) > cancelGrace+time.Second {
		t.Fatal("cancel did not stop the agent promptly")
	}
}
