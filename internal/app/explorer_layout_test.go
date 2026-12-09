package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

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
