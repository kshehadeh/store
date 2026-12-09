package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/kshehadeh/store/internal/provider"
)

type batchProvider struct {
	provider.Provider
	items        map[string]*provider.Detail
	order        []string
	readSecrets  bool
	renameErr    map[string]error
	renamedCalls []string
}

func newBatchProvider(details ...provider.Detail) *batchProvider {
	p := &batchProvider{items: map[string]*provider.Detail{}, renameErr: map[string]error{}}
	for i := range details {
		d := details[i]
		p.items[d.ID] = &d
		p.order = append(p.order, d.ID)
	}
	return p
}

func (p *batchProvider) ListItems(context.Context) ([]provider.Item, error) {
	var out []provider.Item
	for _, id := range p.order {
		out = append(out, p.items[id].Item)
	}
	return out, nil
}
func (p *batchProvider) GetItem(_ context.Context, id string) (provider.Detail, error) {
	d, ok := p.items[id]
	if !ok {
		return provider.Detail{}, errors.New("not found")
	}
	return *d, nil
}
func (p *batchProvider) RenameItem(_ context.Context, id, title string) error {
	if err := p.renameErr[id]; err != nil {
		return err
	}
	p.renamedCalls = append(p.renamedCalls, id+"="+title)
	p.items[id].Title = title
	return nil
}
func (p *batchProvider) ReadNote(context.Context, string) (string, error) {
	p.readSecrets = true
	return "SECRET", nil
}
func (p *batchProvider) ReadField(context.Context, string, string) (string, error) {
	p.readSecrets = true
	return "SECRET", nil
}

type fakeAgent struct {
	reply  string
	err    error
	prompt string
	block  bool
}

func (a *fakeAgent) Name() string { return "fake-agent" }
func (a *fakeAgent) Ask(ctx context.Context, prompt string) (string, error) {
	a.prompt = prompt
	if a.block {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return a.reply, a.err
}

func batchDetails() []provider.Detail {
	return []provider.Detail{
		{Item: provider.Item{ID: "a", Title: "Root env", Kind: provider.KindDocument, Tags: []string{"store/project/api", "store/meta/type/file", "store/meta/host/laptop", "store/meta/source/Users/me/api"}}, Description: "env for the api server", FileName: ".env"},
		{Item: provider.Item{ID: "b", Title: "prod db", Kind: provider.KindFields, Category: "Login", Tags: []string{"store/project/api"}}, Fields: []provider.Field{{ID: "f1", Label: "username"}, {ID: "f2", Label: "password"}}},
		{Item: provider.Item{ID: "c", Title: "api-token", Kind: provider.KindNote, Tags: []string{"store/project/api"}}},
	}
}

func TestRenamePromptSendsMetadataAndDescriptions(t *testing.T) {
	p := newBatchProvider(batchDetails()...)
	agent := &fakeAgent{reply: "Sure!\n```json\n{\"renames\":[{\"key\":\"1\",\"name\":\"api-root-env\"},{\"key\":2,\"name\":\"api-prod-db\"}]}\n```"}
	a := &App{Provider: p, Agent: agent}
	items, _ := p.ListItems(context.Background())

	s, err := a.suggestRenames(context.Background(), items[:2], items[2:], "kebab-case with project prefix", func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"env for the api server", `"fileName": ".env"`, `"sourcePath": "/Users/me/api"`, `"host": "laptop"`, "password", "project/api", "kebab-case with project prefix", `"api-token"`, "Do not use tools"} {
		if !strings.Contains(agent.prompt, want) {
			t.Errorf("prompt is missing %q:\n%s", want, agent.prompt)
		}
	}
	if strings.Contains(agent.prompt, "meta/") || strings.Contains(agent.prompt, "SECRET") || p.readSecrets {
		t.Fatalf("prompt leaked metadata tags or secrets:\n%s", agent.prompt)
	}
	if len(s.proposals) != 2 || s.proposals[0].name != "api-root-env" || s.proposals[1].name != "api-prod-db" || !s.proposals[0].selected {
		t.Fatalf("proposals = %+v", s.proposals)
	}
}

func TestSuggestRenamesRequiresAgent(t *testing.T) {
	a := &App{Provider: newBatchProvider(batchDetails()...)}
	if _, err := a.suggestRenames(context.Background(), []provider.Item{{ID: "a"}}, nil, "", func(string) {}); !errors.Is(err, errNoAgent) {
		t.Fatalf("error = %v", err)
	}
}

func TestParseRenameReply(t *testing.T) {
	for _, reply := range []string{
		`{"renames":[{"key":"1","name":"x"}]}`,
		"Here you go:\n```json\n{\"renames\":[{\"key\":\"1\",\"name\":\"draft\"}]}\n```\nFinal:\n```json\n{\"renames\":[{\"key\":\"1\",\"name\":\"x\"}]}\n```",
		"```\n{\"renames\":[{\"key\":1,\"name\":\"x\"}]}\n```",
		"text before {\"renames\":[{\"key\":\"1\",\"name\":\"x\"}]} text after",
	} {
		names, err := parseRenameReply(reply)
		if err != nil || names["1"] != "x" {
			t.Errorf("parseRenameReply(%q) = %v, %v", reply, names, err)
		}
	}
	for _, reply := range []string{"", "I cannot help", `{"other":1}`} {
		if _, err := parseRenameReply(reply); err == nil {
			t.Errorf("parseRenameReply(%q) succeeded", reply)
		}
	}
}

func TestReviewRenamesFlagsClashes(t *testing.T) {
	details := []provider.Detail{
		{Item: provider.Item{ID: "1", Title: "one"}},
		{Item: provider.Item{ID: "2", Title: "two"}},
		{Item: provider.Item{ID: "3", Title: "three"}},
		{Item: provider.Item{ID: "4", Title: "four"}},
		{Item: provider.Item{ID: "5", Title: "five"}},
		{Item: provider.Item{ID: "6", Title: "six"}},
	}
	names := map[string]string{
		"1": "same", "2": "SAME", // duplicate suggestions
		"3": "Existing",   // clashes with an unmarked item
		"4": "four",       // unchanged
		"5": "bad\nname",  // invalid
		"6": "  renamed ", // fine, trimmed
		"9": "unknown key",
	}
	s := reviewRenames(details, names, []provider.Item{{ID: "x", Title: "existing"}})
	if s.unchanged != 1 || s.invalid != 1 || len(s.proposals) != 4 {
		t.Fatalf("suggestions = %+v", s)
	}
	for _, p := range s.proposals {
		wantWarning := p.item.ID != "6"
		if (p.warning != "") != wantWarning || p.selected == wantWarning {
			t.Errorf("proposal %s → %q: warning %q selected %v", p.item.Title, p.name, p.warning, p.selected)
		}
	}
	if s.proposals[3].name != "renamed" {
		t.Fatalf("name was not trimmed: %q", s.proposals[3].name)
	}
}

func TestApplyRenamesSkipsUncheckedAndReportsFailures(t *testing.T) {
	p := newBatchProvider(batchDetails()...)
	p.renameErr["b"] = errors.New("vault locked")
	p.items["c"].Title = "changed elsewhere"
	a := &App{Provider: p}
	renamed, failures := a.applyRenames(context.Background(), []renameProposal{
		{item: provider.Item{ID: "a", Title: "Root env"}, name: "api-root-env", selected: true},
		{item: provider.Item{ID: "b", Title: "prod db"}, name: "api-prod-db", selected: true},
		{item: provider.Item{ID: "c", Title: "api-token"}, name: "api-token-2", selected: true},
		{item: provider.Item{ID: "a", Title: "Root env"}, name: "unchecked", selected: false},
	})
	if renamed != 1 || len(p.renamedCalls) != 1 || p.renamedCalls[0] != "a=api-root-env" {
		t.Fatalf("renamed %d, calls %v", renamed, p.renamedCalls)
	}
	if len(failures) != 2 || !strings.Contains(failures[0], "vault locked") || !strings.Contains(failures[1], "since the suggestion") {
		t.Fatalf("failures = %v", failures)
	}
}

func TestExplorerMarksItems(t *testing.T) {
	var items []provider.Item
	for _, d := range batchDetails() {
		items = append(items, d.Item)
	}
	m := newExplorerModel("vault", items, "c", "", "")
	m.resize(100, 30)
	next, _ := m.Update(keyPress(tea.KeyTab))
	m = next.(explorerModel)
	if !m.marks["c"] || len(m.marks) != 1 {
		t.Fatalf("marks = %v", m.marks)
	}
	if item, _ := m.selectedItem(); item.ID != "b" {
		t.Fatalf("cursor did not advance: %s", item.ID)
	}
	if view := m.View().Content; !strings.Contains(view, "● api-token") || !strings.Contains(view, "1 marked") {
		t.Fatalf("mark is not shown:\n%s", view)
	}

	// Ctrl+A marks every visible item, then unmarks them.
	next, _ = m.Update(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	m = next.(explorerModel)
	if len(m.marks) != 3 {
		t.Fatalf("mark all = %v", m.marks)
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	m = next.(explorerModel)
	if len(m.marks) != 0 {
		t.Fatalf("unmark all = %v", m.marks)
	}

	// Marks survive filtering; Esc clears the filter, then the marks.
	m.Update(keyPress(tea.KeyTab))
	m.filter.SetValue("prod")
	next, _ = m.Update(keyPress(tea.KeyEscape))
	m = next.(explorerModel)
	if m.done || len(m.marks) != 1 {
		t.Fatalf("esc with a filter: done=%v marks=%v", m.done, m.marks)
	}
	next, _ = m.Update(keyPress(tea.KeyEscape))
	m = next.(explorerModel)
	if m.done || len(m.marks) != 0 {
		t.Fatalf("esc did not clear marks first: done=%v marks=%v", m.done, m.marks)
	}

	// Ctrl+R with marks starts a batch rename.
	m.Update(keyPress(tea.KeyTab))
	next, _ = m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	if got := next.(explorerModel); !got.done || got.action != explorerBatchRename {
		t.Fatalf("ctrl+r with marks: action %v", got.action)
	}
}

func newBatchSession(t *testing.T, p *batchProvider, agent Agent) (*explorerSession, chan tea.Msg) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	items, _ := p.ListItems(ctx)
	messages := make(chan tea.Msg, 8)
	s := &explorerSession{
		browser: newExplorerModel("vault", items, items[0].ID, "", ""),
		app:     &App{Provider: p, Agent: agent},
		ctx:     ctx,
		send:    func(msg tea.Msg) { messages <- msg },
	}
	s.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return s, messages
}

// runBatch drives a worker command until it returns a result, answering
// prompts with guidance.
func runBatch(t *testing.T, s *explorerSession, messages chan tea.Msg, cmd tea.Cmd, onStatus func()) {
	t.Helper()
	go func() { messages <- cmd() }()
	for {
		select {
		case msg := <-messages:
			switch msg.(type) {
			case explorerPrompt:
				s.Update(msg)
				s.Update(tea.PasteMsg{Content: "kebab-case"})
				s.Update(keyPress(tea.KeyEnter))
			case explorerStatus:
				s.Update(msg)
				if onStatus != nil {
					onStatus()
				}
			case explorerResult:
				s.Update(msg)
				return
			}
		case <-s.ctx.Done():
			t.Fatal("batch action did not complete")
		}
	}
}

func TestSessionBatchRenameReviewAndApply(t *testing.T) {
	p := newBatchProvider(batchDetails()...)
	agent := &fakeAgent{reply: `{"renames":[{"key":"1","name":"api-root-env"},{"key":"2","name":"api-prod-db"}]}`}
	s, messages := newBatchSession(t, p, agent)

	s.Update(keyPress(tea.KeyTab))
	s.Update(keyPress(tea.KeyUp))
	s.Update(keyPress(tea.KeyTab))
	_, cmd := s.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	if cmd == nil || !s.busy {
		t.Fatal("batch rename did not start")
	}
	runBatch(t, s, messages, cmd, nil)
	if !strings.Contains(agent.prompt, "kebab-case") {
		t.Fatal("guidance was not sent")
	}
	if s.review == nil || len(s.review.proposals) != 2 {
		t.Fatalf("review = %+v, status %q", s.review, s.browser.status)
	}
	view := s.View().Content
	for _, want := range []string{"Rename 2 of 2", "Root env", "api-root-env", "Enter rename"} {
		if !strings.Contains(view, want) {
			t.Fatalf("review is missing %q:\n%s", want, view)
		}
	}

	for _, size := range [][2]int{{40, 12}, {60, 16}, {120, 40}} {
		s.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		v := s.View().Content
		if w, h := lipgloss.Width(v), lipgloss.Height(v); w > size[0] || h > size[1] || !strings.Contains(v, "rename") {
			t.Fatalf("review at %dx%d is %dx%d:\n%s", size[0], size[1], w, h, v)
		}
	}
	s.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Uncheck the second rename, then apply.
	s.Update(keyPress(tea.KeyDown))
	s.Update(keyPress(tea.KeySpace))
	_, cmd = s.Update(keyPress(tea.KeyEnter))
	if cmd == nil || s.review != nil {
		t.Fatal("apply did not start")
	}
	runBatch(t, s, messages, cmd, nil)
	if len(p.renamedCalls) != 1 || p.renamedCalls[0] != "a=api-root-env" {
		t.Fatalf("renamed = %v", p.renamedCalls)
	}
	if s.browser.status != "Renamed 1 of 1 items." || len(s.browser.marks) != 0 || s.result != nil {
		t.Fatalf("status %q marks %v result %v", s.browser.status, s.browser.marks, s.result)
	}
	if !strings.Contains(s.View().Content, "api-root-env") {
		t.Fatal("list was not refreshed")
	}
}

func TestSessionBatchRenameCancel(t *testing.T) {
	p := newBatchProvider(batchDetails()...)
	agent := &fakeAgent{reply: `{"renames":[{"key":"1","name":"new"}]}`}
	s, messages := newBatchSession(t, p, agent)
	s.Update(keyPress(tea.KeyTab))
	_, cmd := s.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	runBatch(t, s, messages, cmd, nil)
	if s.review == nil {
		t.Fatal("no review")
	}
	s.Update(keyPress(tea.KeyEscape))
	if s.review != nil || len(p.renamedCalls) != 0 || len(s.browser.marks) != 1 {
		t.Fatalf("cancel renamed %v, marks %v", p.renamedCalls, s.browser.marks)
	}

	// Esc while waiting for the agent cancels the request.
	agent.block = true
	_, cmd = s.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	canceled := false
	runBatch(t, s, messages, cmd, func() {
		if !canceled && strings.Contains(s.browser.status, "Asking") {
			canceled = true
			s.Update(keyPress(tea.KeyEscape))
		}
	})
	if !canceled || s.browser.status != "Command canceled." || s.review != nil {
		t.Fatalf("status %q", s.browser.status)
	}
}

func TestSessionBatchRenameWithoutAgent(t *testing.T) {
	p := newBatchProvider(batchDetails()...)
	s, messages := newBatchSession(t, p, nil)
	s.Update(keyPress(tea.KeyTab))
	_, cmd := s.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	runBatch(t, s, messages, cmd, nil)
	if s.result == nil || !strings.Contains(s.View().Content, "store agent set") {
		t.Fatalf("missing setup guidance:\n%s", s.View().Content)
	}
}

func TestSessionBatchRenameRemembersGuidance(t *testing.T) {
	p := newBatchProvider(batchDetails()...)
	agent := &fakeAgent{reply: `{"renames":[{"key":"1","name":"new"}]}`}
	s, messages := newBatchSession(t, p, agent)
	saved, saves := "kebab-case", 0
	s.app.RenameGuidance = func() string { return saved }
	s.app.SaveRenameGuidance = func(g string) error { saved, saves = g, saves+1; return nil }

	run := func(answer func()) {
		t.Helper()
		_, cmd := s.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
		go func() { messages <- cmd() }()
		for {
			select {
			case msg := <-messages:
				switch msg.(type) {
				case explorerPrompt:
					s.Update(msg)
					answer()
				case explorerStatus:
					s.Update(msg)
				case explorerResult:
					s.Update(msg)
					s.Update(keyPress(tea.KeyEscape)) // close the review
					return
				}
			case <-s.ctx.Done():
				t.Fatal("batch action did not complete")
			}
		}
	}
	s.Update(keyPress(tea.KeyTab))

	// The saved guidance is pre-filled; Enter reuses it without saving again.
	run(func() {
		if !strings.Contains(s.View().Content, "kebab-case") {
			t.Fatalf("guidance was not pre-filled:\n%s", s.View().Content)
		}
		s.Update(keyPress(tea.KeyEnter))
	})
	if !strings.Contains(agent.prompt, "User guidance: kebab-case") || saves != 0 {
		t.Fatalf("saves %d, prompt:\n%s", saves, agent.prompt)
	}

	// Changed guidance is used and remembered.
	run(func() {
		s.Update(tea.PasteMsg{Content: ", project prefix"})
		s.Update(keyPress(tea.KeyEnter))
	})
	if saved != "kebab-case, project prefix" || saves != 1 || !strings.Contains(agent.prompt, "User guidance: kebab-case, project prefix") {
		t.Fatalf("saved %q (%d saves), prompt:\n%s", saved, saves, agent.prompt)
	}

	// Clearing it is remembered too.
	run(func() {
		s.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		s.Update(keyPress(tea.KeyEnter))
	})
	if saved != "" || strings.Contains(agent.prompt, "User guidance") {
		t.Fatalf("saved %q, prompt:\n%s", saved, agent.prompt)
	}
}
