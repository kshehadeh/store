package app

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/list"
)

type explorerGrouping int

const (
	groupFlat explorerGrouping = iota
	groupByTag
	groupByType
)

type explorerSort int

const (
	sortByName explorerSort = iota
	sortByType
	sortByCreated
	sortByUpdated
)

type explorerLayout struct {
	grouping   explorerGrouping
	sortBy     explorerSort
	descending bool
}

func (m *explorerModel) rebuildRows(previous storedItem) {
	rows := m.layout.rows(m.matchingItems())
	m.list.SetItems(rows)
	m.list.ResetSelected()

	first, sameItem := -1, -1
	for i, row := range rows {
		item, ok := row.(storedItem)
		if !ok {
			continue
		}
		if first < 0 {
			first = i
		}
		if previous.item.ID != "" && item.item.ID == previous.item.ID {
			if sameItem < 0 {
				sameItem = i
			}
			if item.group == previous.group {
				sameItem = i
				break
			}
		}
	}
	if sameItem >= 0 {
		m.list.Select(sameItem)
	} else if first >= 0 {
		m.list.Select(first)
	}
	m.syncDetails()
}

// Filter items before creating group headers and repeated rows. Search chooses
// which items are visible; the chosen sort determines their order.
func (m explorerModel) matchingItems() []storedItem {
	items := make([]storedItem, len(m.items))
	for i, item := range m.items {
		items[i] = storedItem{item: item, marks: m.marks}
	}
	if m.query == "" {
		return items
	}
	targets := make([]string, len(items))
	for i, item := range items {
		targets[i] = item.FilterValue()
	}
	ranks := explorerFilter(m.items)(m.query, targets)
	matches := make([]storedItem, 0, len(ranks))
	for _, rank := range ranks {
		matches = append(matches, items[rank.Index])
	}
	return matches
}

func (layout explorerLayout) rows(items []storedItem) []list.Item {
	slices.SortFunc(items, layout.compareItems)
	rows := make([]list.Item, 0, len(items))
	if layout.grouping == groupFlat {
		for _, item := range items {
			rows = append(rows, item)
		}
		return rows
	}

	groups := make(map[string][]storedItem)
	for _, item := range items {
		var labels []string
		if layout.grouping == groupByType {
			labels = []string{typeLabel(item.item)}
		} else {
			labels = editableStoreTags(item.item.Tags)
		}
		if len(labels) == 0 {
			labels = []string{""}
		}
		for _, label := range labels {
			group := groups[label]
			if len(group) > 0 && group[len(group)-1].item.ID == item.item.ID {
				continue
			}
			item.group = label
			groups[label] = append(group, item)
		}
	}

	labels := slices.SortedFunc(maps.Keys(groups), func(a, b string) int {
		return cmp.Or(compareExplorerText(layout.groupTitle(a), layout.groupTitle(b)), strings.Compare(a, b))
	})
	if layout.grouping == groupByType && layout.sortBy == sortByType && layout.descending {
		slices.Reverse(labels)
	}
	for _, label := range labels {
		rows = append(rows, explorerGroupLabel(layout.groupTitle(label)))
		for _, item := range groups[label] {
			rows = append(rows, item)
		}
	}
	return rows
}

func (layout explorerLayout) groupTitle(label string) string {
	if label != "" {
		return label
	}
	if layout.grouping == groupByType {
		return "Unknown type"
	}
	return "Untagged"
}

func compareExplorerText(a, b string) int {
	return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
}

func (layout explorerLayout) compareItems(a, b storedItem) int {
	var primary int
	switch layout.sortBy {
	case sortByName:
		primary = compareExplorerText(a.item.Title, b.item.Title)
	case sortByType:
		primary = compareExplorerText(typeLabel(a.item), typeLabel(b.item))
	case sortByCreated, sortByUpdated:
		left, right := a.item.Created, b.item.Created
		if layout.sortBy == sortByUpdated {
			left, right = a.item.Updated, b.item.Updated
		}
		// Items without a timestamp stay at the end in either direction.
		switch {
		case left.IsZero() && !right.IsZero():
			return 1
		case right.IsZero() && !left.IsZero():
			return -1
		}
		primary = left.Compare(right)
	}
	if layout.descending {
		primary = -primary
	}
	if primary != 0 {
		return primary
	}
	return cmp.Or(compareExplorerText(a.item.Title, b.item.Title), strings.Compare(a.item.ID, b.item.ID))
}

func formatExplorerDate(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.Local().Format("2006-01-02 15:04")
}
