package app

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kshehadeh/store/internal/provider"
)

type sessionProvider struct {
	provider.Provider
	detail  provider.Detail
	data    []byte
	listErr error
}

func (p *sessionProvider) GetItem(context.Context, string) (provider.Detail, error) {
	return p.detail, nil
}
func (p *sessionProvider) ListItems(context.Context) ([]provider.Item, error) {
	return []provider.Item{p.detail.Item}, p.listErr
}
func (p *sessionProvider) DownloadDocument(_ context.Context, _ string, path string) error {
	return os.WriteFile(path, p.data, 0o600)
}
func (p *sessionProvider) ReadNote(context.Context, string) (string, error) {
	return string(p.data), nil
}
func (p *sessionProvider) ReadField(context.Context, string, string) (string, error) {
	return string(p.data), nil
}
func (p *sessionProvider) RenameItem(_ context.Context, _ string, title string) error {
	p.detail.Title = title
	return nil
}
func (p *sessionProvider) DeleteItem(context.Context, string) error {
	p.detail.Item = provider.Item{}
	return nil
}
func (p *sessionProvider) UpdateItemMetadata(_ context.Context, _ string, description *string, tags []string) error {
	p.detail.Description, p.detail.Tags = *description, tags
	return nil
}

func newTestSession(t *testing.T, p *sessionProvider) (*explorerSession, chan tea.Msg) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	messages := make(chan tea.Msg, 4)
	s := &explorerSession{
		browser: newExplorerModel("test vault", []provider.Item{p.detail.Item}, p.detail.ID, "", ""),
		app:     &App{Provider: p},
		ctx:     ctx,
		send:    func(msg tea.Msg) { messages <- msg },
	}
	return s, messages
}

func runSessionAction(t *testing.T, s *explorerSession, messages chan tea.Msg, key tea.KeyPressMsg, answer *string, cancel bool) {
	t.Helper()
	_, cmd := s.Update(key)
	if cmd == nil || !s.busy || !s.View().AltScreen || s.View().Content == "" {
		t.Fatal("action did not stay in the browser")
	}
	if lipgloss.Height(s.View().Content) > s.browser.height {
		t.Fatal("working status overflowed the terminal")
	}
	// An overlapping action cannot launch a second worker.
	if _, second := s.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}); second != nil {
		t.Fatal("busy browser launched another action")
	}
	go func() { messages <- cmd() }()
	for {
		select {
		case msg := <-messages:
			switch msg.(type) {
			case explorerPrompt:
				s.Update(msg)
				if !s.View().AltScreen || s.View().Content == "" {
					t.Fatal("prompt released the browser")
				}
				if cancel {
					s.Update(keyPress(tea.KeyEscape))
				} else {
					if answer != nil {
						s.Update(tea.PasteMsg{Content: *answer})
					}
					s.Update(keyPress(tea.KeyEnter))
				}
			case explorerResult:
				s.Update(msg)
				return
			default:
				t.Fatalf("action returned %T, not a result", msg)
			}
		case <-s.ctx.Done():
			t.Fatal("action did not complete")
		}
	}
}

func keyPress(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }

type sessionLinkProvider struct {
	provider.Provider
	openedID string
	link     string
}

func (p *sessionLinkProvider) ItemLink(_ context.Context, id string) (string, error) {
	p.openedID = id
	return p.link, nil
}

func TestSessionOpensSelectedItemInProvider(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("requires a supported desktop opener")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	log := filepath.Join(dir, "opened")
	t.Setenv("OPEN_LOG", log)
	for _, name := range []string{"open", "xdg-open"} {
		err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$OPEN_LOG\"\n"), 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}
	other := provider.Item{ID: "other", Title: "Duplicate"}
	selected := provider.Item{ID: "selected", Title: other.Title}
	p := &sessionProvider{detail: provider.Detail{Item: selected}}
	s, messages := newTestSession(t, p)
	s.browser = newExplorerModel("test vault", []provider.Item{other, selected}, selected.ID, "Duplicate", "")
	s.browser.restoreMarks(map[string]bool{other.ID: true})
	s.browser.resize(112, 24)
	linker := &sessionLinkProvider{Provider: p, link: "https://start.1password.com/open/i?i=selected&v=test"}
	s.app.Provider = linker

	key := tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}
	runSessionAction(t, s, messages, key, nil, false)
	if data, err := os.ReadFile(log); err != nil || string(data) != linker.link+"\n" {
		t.Fatalf("opener received %q, %v", data, err)
	}
	if item, ok := s.browser.selectedItem(); !ok || item.ID != selected.ID || linker.openedID != selected.ID {
		t.Fatalf("selected item = %q, opened item = %q", item.ID, linker.openedID)
	}
	if s.busy || s.result != nil || !s.View().AltScreen || s.browser.query != "Duplicate" || !s.browser.marks[other.ID] ||
		!strings.Contains(s.browser.status, "Opened") {
		t.Fatal("opening the item did not preserve the browser state")
	}

	t.Setenv("PATH", t.TempDir())
	runSessionAction(t, s, messages, key, nil, false)
	if s.result == nil || !strings.Contains(s.result.GetContent(), "could not open the item link") {
		t.Fatal("missing opener error")
	}
	s.Update(keyPress(tea.KeyEscape))
	s.app.Provider = p
	runSessionAction(t, s, messages, key, nil, false)
	if s.result == nil || !strings.Contains(s.result.GetContent(), "does not support opening items") {
		t.Fatal("missing unsupported provider error")
	}
}

func TestSessionPullResultsStayInBrowser(t *testing.T) {
	var folder bytes.Buffer
	z := zip.NewWriter(&folder)
	f, _ := z.Create("config.txt")
	f.Write([]byte("example file"))
	z.Close()
	for _, kind := range []string{"file", "folder", "text", "note", "field"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			p := &sessionProvider{detail: provider.Detail{
				Item:     provider.Item{ID: "a", Title: "Example", Kind: provider.KindDocument, Tags: []string{"store/meta/type/" + kind}},
				FileName: "example.txt",
			}, data: []byte("example result")}
			var answer *string
			path := filepath.Join(dir, "download")
			switch kind {
			case "file":
				answer = &path
			case "folder":
				answer = &path
				p.data = folder.Bytes()
				p.detail.FileName = "example.zip"
			case "note":
				p.detail.Kind = provider.KindNote
			case "field":
				p.detail.Kind = provider.KindFields
				p.detail.Fields = []provider.Field{{ID: "value", Label: "Value"}}
			}
			s, messages := newTestSession(t, p)
			runSessionAction(t, s, messages, keyPress(tea.KeyEnter), answer, false)
			if s.busy || s.result == nil || !s.View().AltScreen {
				t.Fatal("missing pull result modal")
			}
			view := ansi.Strip(s.View().Content)
			if kind == "file" || kind == "folder" {
				if !strings.Contains(s.result.GetContent(), path) {
					t.Fatalf("saved path missing: %s", view)
				}
				saved := path
				if kind == "folder" {
					saved = filepath.Join(path, "config.txt")
				}
				data, err := os.ReadFile(saved)
				if err != nil || len(data) == 0 {
					t.Fatalf("saved data: %q, %v", data, err)
				}
			} else if !strings.Contains(view, "example result") {
				t.Fatalf("text output missing: %s", view)
			}
			copyable := kind != "file" && kind != "folder"
			if (s.result.text != nil) != copyable || strings.Contains(view, "c copy") != copyable {
				t.Fatal("copy is not limited to text results")
			}
			s.Update(keyPress(tea.KeyEscape))
			if s.result != nil || !strings.Contains(s.View().Content, "Stored items") {
				t.Fatal("closing the modal did not return to the browser")
			}
			if lipgloss.Height(s.View().Content) > s.browser.height || !strings.Contains(s.View().Content, "Pulled") {
				t.Fatal("result status is not visible within the terminal")
			}
		})
	}
}

func TestSessionCopiesOriginalText(t *testing.T) {
	for _, kind := range []provider.Kind{provider.KindDocument, provider.KindNote, provider.KindFields} {
		t.Run(string(kind), func(t *testing.T) {
			payload := "  first\tline\r\n" + strings.Repeat("line\n", 100) + "\x1b[31mlast\x1b[0m  \n"
			p := &sessionProvider{detail: provider.Detail{
				Item:   provider.Item{ID: "a", Title: "Example", Kind: kind, Tags: []string{"store/meta/type/text"}},
				Fields: []provider.Field{{ID: "value", Label: "Value"}},
			}, data: []byte(payload)}
			s, messages := newTestSession(t, p)
			runSessionAction(t, s, messages, keyPress(tea.KeyEnter), nil, false)
			if strings.Contains(s.result.GetContent(), "\x1b") {
				t.Fatal("display contains terminal escape sequences")
			}
			for range 30 {
				s.Update(keyPress(tea.KeyPgDown))
			}
			calls := 0
			s.copyText = func(text string) error {
				calls++
				if text != payload {
					t.Fatal("copy changed or truncated the original text")
				}
				return nil
			}
			modal := s.result
			_, cmd := s.Update(keyPress('c'))
			if cmd == nil || !modal.copying || modal.status != "Copying…" {
				t.Fatal("copy did not start")
			}
			if _, duplicate := s.Update(keyPress('c')); duplicate != nil {
				t.Fatal("overlapping copy was started")
			}
			s.Update(cmd())
			if calls != 1 || s.result != modal || modal.copying || !strings.Contains(s.View().Content, "Copied to clipboard.") {
				t.Fatal("copy did not report success and keep the modal open")
			}
			s.copyText = func(string) error { return errors.New("clipboard unavailable: " + payload) }
			_, cmd = s.Update(keyPress('c'))
			s.Update(cmd())
			if modal.copying || !strings.Contains(modal.status, "Copy failed.") || strings.Contains(modal.status, payload) {
				t.Fatal("copy failure feedback is missing or exposes the secret")
			}
			for _, size := range [][2]int{{120, 40}, {80, 24}, {60, 18}, {40, 12}} {
				s.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				if view := s.View().Content; lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
					t.Fatalf("copy feedback overflows %v", size)
				}
			}
			s.copyText = func(string) error { return nil }
			_, cmd = s.Update(keyPress('c'))
			s.Update(keyPress(tea.KeyEnter))
			if s.result != nil || strings.Contains(s.View().Content, "first") {
				t.Fatal("dismissed modal retained the secret")
			}
			s.complete(explorerResult{output: "Another result"})
			s.Update(cmd())
			if s.result.status != "" {
				t.Fatal("late copy feedback changed a different modal")
			}
			s.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		})
	}
}

func TestSessionCannotCopyNonTextResults(t *testing.T) {
	for _, result := range []explorerResult{
		{action: explorerPull, output: "Saved to /example"},
		{action: explorerPull, output: "partial", err: errors.New("pull failed")},
		{action: explorerRename, output: "Could not refresh"},
	} {
		s, _ := newTestSession(t, &sessionProvider{})
		s.complete(result)
		s.copyText = func(string) error {
			t.Fatal("non-text result was copied")
			return nil
		}
		if _, cmd := s.Update(keyPress('c')); cmd != nil || s.result.text != nil || strings.Contains(s.View().Content, "c copy") {
			t.Fatal("non-text result offers copying")
		}
	}
}

func TestSessionCopiesEmptyText(t *testing.T) {
	p := &sessionProvider{detail: provider.Detail{Item: provider.Item{
		ID: "a", Title: "Empty note", Kind: provider.KindNote, Tags: []string{"store/notes"},
	}}}
	s, messages := newTestSession(t, p)
	runSessionAction(t, s, messages, keyPress(tea.KeyEnter), nil, false)
	if s.result == nil || s.result.text == nil {
		t.Fatal("empty text has no copyable modal")
	}
	copied := false
	s.copyText = func(text string) error {
		copied = true
		if text != "" {
			t.Fatal("empty text changed")
		}
		return nil
	}
	_, cmd := s.Update(keyPress('c'))
	s.Update(cmd())
	if !copied {
		t.Fatal("empty text was not copied")
	}
}

func TestSessionMutationsAndCancel(t *testing.T) {
	for _, action := range []rune{'r', 'd', 'e'} {
		t.Run(string(action), func(t *testing.T) {
			p := &sessionProvider{detail: provider.Detail{Item: provider.Item{ID: "a", Title: "Example", Kind: provider.KindDocument, Tags: []string{"store/team/api"}}}}
			s, messages := newTestSession(t, p)
			answer := "Renamed"
			if action == 'd' {
				answer = "yes"
			}
			runSessionAction(t, s, messages, tea.KeyPressMsg{Code: action, Mod: tea.ModCtrl}, &answer, false)
			if action == 'e' {
				if !s.browser.editing {
					t.Fatal("edit modal not opened")
				}
				s.browser.editDescriptionInput.SetValue("New description")
				runSessionAction(t, s, messages, keyPress(tea.KeyEnter), nil, false)
				if p.detail.Description != "New description" || s.browser.editing {
					t.Fatal("edit did not save and close")
				}
			}
			if s.result != nil || s.busy || s.browser.status == "" {
				t.Fatalf("missing mutation status: %+v", s)
			}
		})
	}
	p := &sessionProvider{detail: provider.Detail{Item: provider.Item{ID: "a", Title: "Example", Kind: provider.KindDocument, Tags: []string{"store/team/api"}}}}
	s, messages := newTestSession(t, p)
	runSessionAction(t, s, messages, keyPress(tea.KeyEnter), nil, true)
	if s.result != nil || s.browser.status != "Command canceled." {
		t.Fatal("pull cancellation was not shown as status")
	}
}

func TestSessionErrorRecoveryAndModalSizes(t *testing.T) {
	p := &sessionProvider{detail: provider.Detail{Item: provider.Item{ID: "a", Title: "Example", Tags: []string{"store/team/api"}}}}
	s, _ := newTestSession(t, p)
	s.browser.openEdit(p.detail.Item, "draft")
	s.complete(explorerResult{action: explorerSaveEdit, err: errors.New("save failed")})
	if !s.browser.editing || s.browser.editDescriptionInput.Value() != "draft" || s.browser.editError != "save failed" {
		t.Fatal("failed edit lost its form")
	}
	s.browser.editedDescription = "partial description"
	s.browser.editedTags = []string{"store/team/api"}
	s.complete(explorerResult{action: explorerCreate, created: keepResult{created: true, id: "new", name: "Created"}, refreshed: true, err: errors.New("metadata failed")})
	if s.browser.adding() || !s.browser.editing || s.browser.editItem.ID != "new" || s.browser.editDescriptionInput.Value() != "partial description" {
		t.Fatal("partial creation cannot be retried as an edit")
	}
	s.browser.editing = false
	s.complete(explorerResult{action: explorerPull, output: strings.Repeat("long result line\n", 100) + "\x1b[31mend\x1b[0m"})
	for _, size := range [][2]int{{120, 40}, {80, 24}, {60, 18}, {40, 12}} {
		s.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := s.View().Content
		if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] || !strings.Contains(ansi.Strip(view), "╰") {
			t.Fatalf("result modal overflows %v:\n%s", size, view)
		}
	}
	for range 30 {
		s.Update(keyPress(tea.KeyPgDown))
	}
	if !strings.Contains(s.result.View(), "end") {
		t.Fatal("result did not scroll to the end")
	}
	s.Update(keyPress(tea.KeyEnter))
	if lipgloss.Height(s.View().Content) > s.browser.height {
		t.Fatal("closing a result overflowed the minimum terminal size")
	}
	reply := make(chan tea.Model, 1)
	s.Update(explorerPrompt{model: newInputModel(strings.Repeat("Long prompt ", 30), "./example.txt", false), reply: reply})
	for _, size := range [][2]int{{80, 24}, {40, 12}} {
		s.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := s.View().Content
		if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] || !strings.Contains(ansi.Strip(view), "╰") {
			t.Fatalf("prompt modal overflows %v:\n%s", size, view)
		}
	}
	s.Update(keyPress(tea.KeyEscape))
	if s.prompt != nil {
		t.Fatal("prompt did not cancel")
	}
}

func TestSessionRefreshFailureDoesNotRetryMutation(t *testing.T) {
	p := &sessionProvider{detail: provider.Detail{Item: provider.Item{ID: "a", Title: "Example", Tags: []string{"store/team/api"}}}, listErr: errors.New("offline")}
	s, messages := newTestSession(t, p)
	answer := "New title"
	runSessionAction(t, s, messages, tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}, &answer, false)
	if p.detail.Title != "New title" || s.result == nil || !strings.Contains(s.result.View(), "Could not refresh") {
		t.Fatal("refresh failure did not preserve successful mutation")
	}
}
