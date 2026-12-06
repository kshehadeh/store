package app

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kshehadeh/store/internal/provider"
)

func TestExplorerTagFilters(t *testing.T) {
	items := []provider.Item{
		{ID: "a", Title: "Alpha env", Tags: []string{"store/project/api", "store/meta/type/file"}},
		{ID: "b", Title: "Beta", Tags: []string{"store/project/web", "store/meta/type/text"}},
		{ID: "c", Title: "project/api env", Tags: []string{"store/projectile", "store/meta/type/file"}},
		{ID: "d", Title: "Unrelated", Tags: []string{"store/other", "project/api"}},
	}
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"tag:project", []string{"a", "b"}},
		{"tag:store/project/api", []string{"a"}},
		{"tag:project tag:meta/type/file", []string{"a"}},
		{"tag:project tag:project", []string{"a", "b"}},
		{"env tag:project", []string{"a"}},
		{"tag:meta/type/file", []string{"a", "c"}},
		{"tag:missing", nil},
		{"tag:", nil},
		{"tag:project//api", nil},
	} {
		t.Run(tc.query, func(t *testing.T) {
			m := newExplorerModel("vault", items, "", "", "")
			next, _ := m.Update(tea.PasteMsg{Content: tc.query})
			m = next.(explorerModel)
			var got []string
			for _, item := range m.list.VisibleItems() {
				got = append(got, item.(storedItem).item.ID)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("visible IDs = %v, want %v", got, tc.want)
			}
			if len(tc.want) == 0 && !strings.Contains(m.details.View(), "No stored items match") {
				t.Fatal("empty filter retained item details")
			}
			// Rebuilding after an action keeps the same tag filter.
			m = newExplorerModel("vault", items, "", m.query, "Refreshed")
			if len(m.list.VisibleItems()) != len(tc.want) {
				t.Fatal("refresh lost the tag filter")
			}
			next, _ = m.Update(key(tea.KeyEscape))
			m = next.(explorerModel)
			if m.query != "" || len(m.list.VisibleItems()) != len(items) || m.done {
				t.Fatal("Escape did not clear the tag filter")
			}
		})
	}
}
