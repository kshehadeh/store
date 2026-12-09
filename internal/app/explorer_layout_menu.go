package app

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
	sortBy explorerSort
}

func (m *explorerModel) openViewMenu() {
	m.menu = explorerLayoutMenu{step: layoutMenuView}
	if m.layout.grouping != groupFlat {
		m.menu.cursor = 1
	}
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
			m.menu.step, m.menu.cursor = layoutMenuSort, int(m.menu.sortBy)
		default:
			m.menu = explorerLayoutMenu{}
		}
	case "enter":
		switch m.menu.step {
		case layoutMenuView:
			if m.menu.cursor == 1 {
				m.menu.step, m.menu.cursor = layoutMenuGroup, 0
				if m.layout.grouping == groupByType {
					m.menu.cursor = 1
				}
				return
			}
			m.layout.grouping = groupFlat
		case layoutMenuGroup:
			m.layout.grouping = groupByTag + explorerGrouping(m.menu.cursor)
		case layoutMenuSort:
			m.menu.sortBy = explorerSort(m.menu.cursor)
			m.menu.step, m.menu.cursor = layoutMenuDirection, 0
			if m.layout.descending {
				m.menu.cursor = 1
			}
			return
		case layoutMenuDirection:
			m.layout.sortBy = m.menu.sortBy
			m.layout.descending = m.menu.cursor == 1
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
