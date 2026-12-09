package cli

import (
	"bytes"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/kshehadeh/store/internal/config"
)

func TestVersion(t *testing.T) {
	root := newRoot()
	root.Version = "v0.1.0"
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--version"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "store version v0.1.0" {
		t.Fatalf("version output = %q", got)
	}
}

func TestTUICommandIsRegistered(t *testing.T) {
	cmd, _, err := newRoot().Find([]string{"tui"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Use != "tui" || !strings.Contains(cmd.Long, "Ctrl-R to rename") || !strings.Contains(cmd.Long, "no\ncommand also opens") {
		t.Fatalf("tui command = %q, %q", cmd.Use, cmd.Long)
	}
}

func TestTUIViewPersistsInConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("STORE_CONFIG", path)
	cfg := &config.Config{}
	if err := cfg.Add("vault", config.Connection{Provider: "1password", Settings: map[string]string{"vault_id": "V1"}}); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	a, err := openApp(newRoot(), nil)
	if err != nil || a.TUIView != (config.TUIView{}) {
		t.Fatalf("opening a config without view preferences: %v, %v", a, err)
	}
	cfg.RenameGuidance = "kebab-case"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	want := config.TUIView{Grouping: "type", SortBy: "created", Descending: true}
	if err := a.SaveTUIView(want); err != nil {
		t.Fatal(err)
	}
	reopened, err := openApp(newRoot(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.TUIView != want || reopened.RenameGuidance() != "kebab-case" {
		t.Fatalf("reopened view = %+v, rename guidance = %q", reopened.TUIView, reopened.RenameGuidance())
	}
}

func TestResolveVersion(t *testing.T) {
	for _, tc := range []struct {
		override string
		module   string
		want     string
	}{
		{"dev", "v0.1.0", "v0.1.0"},
		{"v0.2.0", "v0.1.0", "v0.2.0"},
		{"dev", "(devel)", "dev"},
		{"dev", "", "dev"},
	} {
		info := &debug.BuildInfo{Main: debug.Module{Version: tc.module}}
		if got := resolveVersion(tc.override, info); got != tc.want {
			t.Errorf("resolveVersion(%q, %q) = %q; want %q", tc.override, tc.module, got, tc.want)
		}
	}
	if got := resolveVersion("dev", nil); got != "dev" {
		t.Errorf("version without build info = %q", got)
	}
}
