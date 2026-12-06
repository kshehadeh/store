package acp

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeSystem replaces PATH lookup with the files in bin, and the home
// directory with home.
func fakeSystem(t *testing.T, bin, home string) {
	t.Helper()
	oldLook, oldHome, oldSystem := lookPath, homeDir, systemNodes
	t.Cleanup(func() { lookPath, homeDir, systemNodes = oldLook, oldHome, oldSystem })
	systemNodes = nil
	homeDir = func() (string, error) { return home, nil }
	lookPath = func(name string) (string, error) {
		path := filepath.Join(bin, name)
		if _, err := os.Stat(path); err != nil {
			return "", exec.ErrNotFound
		}
		return path, nil
	}
}

func writeExe(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestPresetResolve(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	fakeSystem(t, bin, home)
	claude, _ := LookupPreset("Claude")
	droid, _ := LookupPreset("droid")

	_, err := claude.Resolve()
	if err == nil || !strings.Contains(err.Error(), "not installed") || !strings.Contains(err.Error(), "npm install -g @agentclientprotocol/claude-agent-acp") {
		t.Fatalf("missing agent error = %v", err)
	}

	// A native binary runs directly, with preset args and env.
	writeExe(t, filepath.Join(bin, "droid"), "\x7fELF")
	agent, err := droid.Resolve()
	if err != nil || agent.Command != filepath.Join(bin, "droid") || !slices.Equal(agent.Args, []string{"exec", "--output-format", "acp-daemon"}) || !slices.Contains(agent.Env, "DROID_DISABLE_AUTO_UPDATE=true") || agent.Name() != "Factory Droid" {
		t.Fatalf("droid = %+v, %v", agent, err)
	}

	// The legacy adapter name is used when the current one is missing.
	writeExe(t, filepath.Join(bin, "claude-code-acp"), "#!/bin/sh\n")
	if agent, err := claude.Resolve(); err != nil || agent.Command != filepath.Join(bin, "claude-code-acp") {
		t.Fatalf("legacy claude = %+v, %v", agent, err)
	}
}

func TestPresetFindsNodeForScripts(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	fakeSystem(t, bin, home)
	claude, _ := LookupPreset("claude")
	script := filepath.Join(bin, "claude-agent-acp")
	writeExe(t, script, "#!/usr/bin/env node\nconsole.log(1)\n")

	_, err := claude.Resolve()
	if err == nil || !strings.Contains(err.Error(), "Node.js") {
		t.Fatalf("no node error = %v", err)
	}

	// The newest version-manager install is preferred.
	for _, v := range []string{"v9.11.0", "v22.3.0", "v18.20.1"} {
		writeExe(t, filepath.Join(home, ".nvm/versions/node", v, "bin/node"), "")
	}
	agent, err := claude.Resolve()
	want := filepath.Join(home, ".nvm/versions/node/v22.3.0/bin/node")
	if err != nil || agent.Command != want || !slices.Equal(agent.Args, []string{script}) {
		t.Fatalf("agent = %+v, %v; want %s", agent, err, want)
	}

	// node on PATH lets the script run as is.
	writeExe(t, filepath.Join(bin, "node"), "")
	if agent, err := claude.Resolve(); err != nil || agent.Command != script {
		t.Fatalf("agent with node on PATH = %+v, %v", agent, err)
	}
}

func TestNeedsNode(t *testing.T) {
	dir := t.TempDir()
	for content, want := range map[string]bool{
		"#!/usr/bin/env node\n":                  true,
		"#!/usr/bin/env -S node --no-warnings\n": true,
		"#!/bin/sh\n":                            false,
		"#!/usr/bin/env python3\n":               false,
		"\x7fELF":                                false,
	} {
		path := filepath.Join(dir, "script")
		writeExe(t, path, content)
		if got := needsNode(path); got != want {
			t.Errorf("needsNode(%q) = %v", content, got)
		}
	}
}

func TestPresetAgentReportsInstallSteps(t *testing.T) {
	fakeSystem(t, t.TempDir(), t.TempDir())
	codex, _ := LookupPreset("codex")
	_, err := PresetAgent{Preset: codex}.Ask(t.Context(), "x")
	if err == nil || !strings.Contains(err.Error(), "codex-acp") {
		t.Fatalf("error = %v", err)
	}
	if len(Presets) != len(PresetNames()) {
		t.Fatal("preset names out of sync")
	}
}
