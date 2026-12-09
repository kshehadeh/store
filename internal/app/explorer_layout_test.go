package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kshehadeh/store/internal/config"
	"github.com/kshehadeh/store/internal/provider"
)

func TestExplorerGroupedRowsKeepItemIdentity(t *testing.T) {
	items := []provider.Item{
		{ID: "z", Title: "Zulu", Kind: provider.KindDocument, Tags: []string{"store/team"}},
		{ID: "a", Title: "alpha", Kind: provider.KindNote, Tags: []string{"store/other", "store/team", "store/team"}},
		{ID: "b", Title: "Beta", Kind: provider.KindNote, Tags: []string{"store/meta/managed/v1", "external"}},
	}
	ctrlV := tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl}
	down, up, enter := key(tea.KeyDown), key(tea.KeyUp), key(tea.KeyEnter)
	m := newExplorerModel("vault", items, "", "", "")
	checkExplorerRows(t, m, []string{"a", "b", "z"})
	m = send(t, m, ctrlV)
	if view := m.View().Content; !strings.Contains(view, "Flat List") || !strings.Contains(view, "Group By") {
		t.Fatalf("view picker is missing choices:\n%s", view)
	}
	m = send(t, m, down, enter, enter)
	checkExplorerRows(t, m, []string{"#other", "a", "#team", "a", "z", "#Untagged", "b"})
	m = send(t, m, key(tea.KeyTab))
	if row, _ := m.list.SelectedItem().(storedItem); row.item.ID != "a" || row.group != "team" || row.Title() != "● alpha" {
		t.Fatalf("Tab did not skip the header and show the shared mark: %+v", row)
	}
	if marked, _ := m.markedItems(); len(marked) != 1 || marked[0].ID != "a" {
		t.Fatalf("marked items = %v", marked)
	}
	m = send(t, m, tea.PasteMsg{Content: "tag:other"})
	checkExplorerRows(t, m, []string{"#other", "a", "#team", "a"})
	m = send(t, m, down)
	s := explorerSession{browser: m}
	s.complete(explorerResult{action: explorerSaveEdit, item: items[1], items: items, refreshed: true})
	m = s.browser
	checkExplorerRows(t, m, []string{"#other", "a", "#team", "a"})
	if row, _ := m.list.SelectedItem().(storedItem); row.group != "team" || row.Title() != "● alpha" {
		t.Fatalf("refresh lost selected group or mark: %+v", row)
	}
	m = send(t, m, key(tea.KeyEscape), ctrlV, enter, down, enter)
	checkExplorerRows(t, m, []string{"#file", "z", "#note", "a", "b"})
	m = send(t, m, ctrlV, up, enter)
	checkExplorerRows(t, m, []string{"a", "b", "z"})
	if item, ok := m.selectedItem(); !ok || item.ID != "a" || !m.marks["a"] {
		t.Fatalf("view changes lost selection or mark: item %q, marks %v", item.ID, m.marks)
	}
}

func TestExplorerSortMenuKeepsSettingsOnRefresh(t *testing.T) {
	date := func(day int) time.Time { return time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC) }
	items := []provider.Item{
		{ID: "a", Title: "Alpha", Kind: provider.KindDocument, Created: date(1), Updated: date(3)},
		{ID: "b", Title: "Beta", Kind: provider.KindNote, Created: date(2), Updated: date(1)},
		{ID: "c", Title: "Charlie", Kind: provider.KindDocument},
	}
	ctrlS := tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	down, enter, esc := key(tea.KeyDown), key(tea.KeyEnter), key(tea.KeyEscape)
	m := newExplorerModel("vault", items, "b", "", "")
	m = send(t, m, ctrlS)
	if view := m.View().Content; !strings.Contains(view, "Creation date") || !strings.Contains(view, "Update date") {
		t.Fatalf("sort picker is missing date choices:\n%s", view)
	}
	m = send(t, m, down, enter, down, esc, esc)
	checkExplorerRows(t, m, []string{"a", "b", "c"})
	m = send(t, m, ctrlS, down, enter, enter)
	checkExplorerRows(t, m, []string{"a", "c", "b"})
	m = send(t, m, ctrlS, down, enter, down, enter)
	checkExplorerRows(t, m, []string{"b", "a", "c"})
	m = send(t, m, ctrlS, down, enter, enter)
	checkExplorerRows(t, m, []string{"a", "b", "c"})

	s := explorerSession{browser: m}
	items[1].Updated = date(4)
	s.complete(explorerResult{action: explorerSaveEdit, item: items[1], items: items, refreshed: true})
	checkExplorerRows(t, s.browser, []string{"b", "a", "c"})
	if item, ok := s.browser.selectedItem(); !ok || item.ID != "b" {
		t.Fatalf("refresh lost selection: %q", item.ID)
	}
}

func TestExplorerSavesAndRestoresViewSettings(t *testing.T) {
	items := []provider.Item{
		{ID: "a", Title: "Alpha", Tags: []string{"store/team"}},
		{ID: "b", Title: "Beta", Tags: []string{"store/team"}, Updated: time.Unix(1, 0)},
	}
	var saved []config.TUIView
	s := explorerSession{
		browser: newExplorerModel("vault", items, "", "", ""),
		app: &App{SaveTUIView: func(view config.TUIView) error {
			saved = append(saved, view)
			return nil
		}},
	}
	ctrlV := tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl}
	ctrlS := tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	down, enter := key(tea.KeyDown), key(tea.KeyEnter)
	for _, msg := range []tea.Msg{ctrlV, down, enter, enter, ctrlS, down, down, down, enter, down, enter} {
		s.Update(msg)
	}
	want := config.TUIView{Grouping: "tag", SortBy: "updated", Descending: true}
	if !slices.Equal(saved, []config.TUIView{{Grouping: "tag"}, want}) {
		t.Fatalf("saved views = %+v", saved)
	}
	s.Update(ctrlV)
	s.Update(key(tea.KeyEscape))
	if len(saved) != 2 {
		t.Fatalf("canceling a menu saved a view: %+v", saved)
	}

	reopened := newExplorerModel("vault", items, "", "", "")
	reopened.restoreLayout(saved[1])
	checkExplorerRows(t, reopened, []string{"#team", "b", "a"})
	view := ansi.Strip(reopened.View().Content)
	for _, want := range []string{"Stored items (2)", "▦ Tag", "↕ Updated(Desc)", "▸ team"} {
		if !strings.Contains(view, want) {
			t.Fatalf("reopened view is missing %q:\n%s", want, view)
		}
	}
	reopened.resize(40, 12)
	view = ansi.Strip(reopened.View().Content)
	if lipgloss.Width(view) > 40 || lipgloss.Height(view) > 12 || !strings.Contains(view, "▦ Tag ↓ Updated") || !strings.Contains(view, "Beta") {
		t.Fatalf("short view lost the summary or selected item:\n%s", view)
	}
}

func checkExplorerRows(t *testing.T, m explorerModel, want []string) {
	t.Helper()
	var got []string
	for _, row := range m.list.Items() {
		switch row := row.(type) {
		case storedItem:
			got = append(got, row.item.ID)
		case explorerGroupLabel:
			got = append(got, "#"+string(row))
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
}
