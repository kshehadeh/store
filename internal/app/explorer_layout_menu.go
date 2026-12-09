package app

import "slices"

type layoutMenuStep int

const (
	layoutMenuClosed layoutMenuStep = iota
	layoutMenuView
	layoutMenuGroup
	layoutMenuSort
	layoutMenuDirection
)

type explorerLayoutMenu struct {
	step   layoutMenuStep
	cursor int
	sortBy int
}

// The keys are in the same order as their menu labels.
var groupingOptions = []string{groupByTag, groupByType}
var sortOptions = []string{sortByName, sortByType, sortByCreated, sortByUpdated}

func (m *explorerModel) openViewMenu() {
	m.menu = explorerLayoutMenu{step: layoutMenuView}
	if m.layout.Grouping != groupFlat {
		m.menu.cursor = 1
	}
}

func (m *explorerModel) openSortMenu() {
	m.menu = explorerLayoutMenu{step: layoutMenuSort, cursor: max(0, slices.Index(sortOptions, m.layout.SortBy))}
}

func (menu explorerLayoutMenu) options() (string, []string, string) {
	switch menu.step {
	case layoutMenuView:
		return "View type", []string{"Flat List", "Group By"}, "Esc cancel"
	case layoutMenuGroup:
		return "Group By", []string{"By Tag", "By Type"}, "Esc back"
	case layoutMenuSort:
		return "Sort by", []string{"Name", "Type", "Creation date", "Update date"}, "Esc cancel"
	case layoutMenuDirection:
		return "Sort order", []string{"Ascending", "Descending"}, "Esc back"
	default:
		return "", nil, ""
	}
}

func (m *explorerModel) updateLayoutMenu(key string) {
	switch key {
	case "up":
		m.menu.cursor = max(0, m.menu.cursor-1)
	case "down":
		_, options, _ := m.menu.options()
		m.menu.cursor = min(len(options)-1, m.menu.cursor+1)
	case "esc":
		switch m.menu.step {
		case layoutMenuGroup:
			m.menu.step, m.menu.cursor = layoutMenuView, 1
		case layoutMenuDirection:
			m.menu.step, m.menu.cursor = layoutMenuSort, m.menu.sortBy
		default:
			m.menu = explorerLayoutMenu{}
		}
	case "enter":
		switch m.menu.step {
		case layoutMenuView:
			if m.menu.cursor == 1 {
				m.menu.step = layoutMenuGroup
				m.menu.cursor = max(0, slices.Index(groupingOptions, m.layout.Grouping))
				return
			}
			m.layout.Grouping = groupFlat
		case layoutMenuGroup:
			m.layout.Grouping = groupingOptions[m.menu.cursor]
		case layoutMenuSort:
			m.menu.sortBy = m.menu.cursor
			m.menu.step, m.menu.cursor = layoutMenuDirection, 0
			if m.layout.Descending {
				m.menu.cursor = 1
			}
			return
		case layoutMenuDirection:
			m.layout.SortBy = sortOptions[m.menu.sortBy]
			m.layout.Descending = m.menu.cursor == 1
		}
		m.menu = explorerLayoutMenu{}
		selected, _ := m.list.SelectedItem().(storedItem)
		m.rebuildRows(selected)
	}
}

func (m explorerModel) layoutMenuView() string {
	title, options, cancel := m.menu.options()
	rows := []string{explorerHeaderStyle.Render(title)}
	for i, option := range options {
		if i == m.menu.cursor {
			rows = append(rows, explorerHeaderStyle.Render("› "+option))
		} else {
			rows = append(rows, "  "+option)
		}
	}
	rows = append(rows, explorerHintStyle.Render("↑↓ select • Enter • "+cancel))
	return m.modalFrame(rows)
}
