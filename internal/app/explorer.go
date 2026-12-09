package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kshehadeh/store/internal/provider"
)

type explorerAction int

const (
	explorerNoAction explorerAction = iota
	explorerQuit
	explorerPull
	explorerRename
	explorerDelete
	explorerEdit
	explorerSaveEdit
	explorerCreate
	explorerReplace
	explorerBatchRename
	explorerApplyRenames
	explorerOpen
)

type storedItem struct {
	item  provider.Item
	group string
	// marks is shared by every item in the browser, keyed by item ID.
	marks map[string]bool
}

func (i storedItem) Title() string {
	if i.marks[i.item.ID] {
		return "● " + i.item.Title
	}
	return i.item.Title
}
func (i storedItem) Description() string { return "" }
func (i storedItem) FilterValue() string {
	return strings.Join([]string{
		i.item.Title,
		i.item.Category,
		typeLabel(i.item),
		displayTags(i.item.Tags),
		hostOf(i.item.Tags),
		sourceOf(i.item.Tags),
	}, " ")
}

type explorerGroupLabel string

func (label explorerGroupLabel) FilterValue() string { return string(label) }

type explorerDelegate struct{ list.DefaultDelegate }

func (d explorerDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	if label, ok := item.(explorerGroupLabel); ok {
		title := ansi.Truncate("▸ "+singleLine(string(label)), m.Width(), "…")
		fmt.Fprint(w, explorerGroupStyle.Render(title))
		return
	}
	d.DefaultDelegate.Render(w, m, index, item)
}

type explorerModel struct {
	location string
	list     list.Model
	filter   textinput.Model
	details  viewport.Model

	width  int
	height int
	status string
	query  string

	action     explorerAction
	actionItem provider.Item
	done       bool

	// items are every listed item; marks holds the IDs marked for a batch
	// action.
	items []provider.Item
	marks map[string]bool

	layout explorerLayout
	menu   explorerLayoutMenu

	editing              bool
	editItem             provider.Item
	editNameInput        textinput.Model
	editDescriptionInput textinput.Model
	editTagsInput        textinput.Model
	editFocus            int
	editError            string
	editedDescription    string
	editedTags           []string

	add addFlow
}

var (
	explorerHeaderStyle = lipgloss.NewStyle().Bold(true)
	explorerGroupStyle  = explorerHeaderStyle.Foreground(lipgloss.Color("81"))
	explorerHintStyle   = lipgloss.NewStyle().Faint(true)
	explorerDetailLabel = lipgloss.NewStyle().Bold(true)
	explorerPaneStyle   = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("62"))
)

func newExplorerModel(location string, items []provider.Item, selectedID, query, status string) explorerModel {
	delegate := list.NewDefaultDelegate()
	delegate.ShowDescription = false
	delegate.SetSpacing(0)
	itemList := list.New(nil, explorerDelegate{delegate}, 30, 12)
	itemList.SetShowTitle(false)
	itemList.SetShowStatusBar(false)
	itemList.SetShowHelp(false)
	itemList.SetShowPagination(false)
	itemList.SetShowFilter(false)
	itemList.SetFilteringEnabled(false)
	itemList.DisableQuitKeybindings()
	filter := textinput.New()
	filter.Prompt = "Filter: "
	filter.Placeholder = "Search text or tag:project/api"
	filter.Focus()
	filter.SetWidth(76)
	if query != "" {
		filter.SetValue(query)
		filter.CursorEnd()
	}

	model := explorerModel{
		location: location,
		list:     itemList,
		filter:   filter,
		details:  viewport.New(),
		query:    query,
		status:   status,
		items:    items,
		marks:    map[string]bool{},
	}
	model.details.SoftWrap = true
	model.resize(80, 24)
	model.rebuildRows(storedItem{item: provider.Item{ID: selectedID}})
	return model
}

func (m explorerModel) Init() tea.Cmd { return textinput.Blink }

func (m explorerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.editing {
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			m.resize(size.Width, size.Height)
			return m, nil
		}
		return m.updateEdit(msg)
	}
	if m.add.step != addInactive {
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			m.resize(size.Width, size.Height)
			return m, nil
		}
		return m.updateAdd(msg)
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			m.finish(explorerQuit)
			return m, tea.Quit
		}
		if m.menu.step != layoutMenuClosed {
			m.updateLayoutMenu(msg.String())
			if m.menu.step == layoutMenuClosed {
				return m, textinput.Blink
			}
			return m, nil
		}
		switch msg.String() {
		case "ctrl+v":
			m.openViewMenu()
			return m, nil
		case "ctrl+s":
			m.openSortMenu()
			return m, nil
		case "ctrl+n":
			m.openAdd()
			return m, nil
		case "ctrl+u":
			m.openReplace()
			return m, nil
		case "ctrl+e":
			if !m.finish(explorerEdit) {
				return m, nil
			}
			return m, tea.Quit
		case "ctrl+o":
			if !m.finish(explorerOpen) {
				return m, nil
			}
			return m, tea.Quit
		case "ctrl+d":
			if !m.finish(explorerDelete) {
				return m, nil
			}
			return m, tea.Quit
		case "tab":
			m.toggleMark()
			return m, nil
		case "ctrl+a":
			m.toggleVisibleMarks()
			return m, nil
		case "ctrl+r":
			if len(m.marks) > 0 {
				m.action, m.done = explorerBatchRename, true
				return m, tea.Quit
			}
			if !m.finish(explorerRename) {
				return m, nil
			}
			return m, tea.Quit
		case "enter":
			if !m.finish(explorerPull) {
				return m, nil
			}
			return m, tea.Quit
		case "esc":
			if m.filter.Value() != "" {
				m.filter.Reset()
				m.query = ""
				m.rebuildRows(storedItem{})
				return m, nil
			}
			if len(m.marks) > 0 {
				m.clearMarks()
				m.status = "Marks cleared."
				return m, nil
			}
			m.finish(explorerQuit)
			return m, tea.Quit
		case "up":
			m.moveSelection(-1)
			return m, nil
		case "down":
			m.moveSelection(1)
			return m, nil
		case "pgup", "pgdown":
			var cmd tea.Cmd
			m.details, cmd = m.details.Update(msg)
			return m, cmd
		}
	}
	if m.menu.step != layoutMenuClosed {
		return m, nil
	}

	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	if query := m.filter.Value(); query != m.query {
		m.query = query
		m.rebuildRows(storedItem{})
	}
	return m, cmd
}

func (m explorerModel) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	if m.done {
		return view
	}
	if m.width < 40 || m.height < 12 {
		view.Content = ansi.Truncate("Resize terminal to at least 40×12. Ctrl+C quits.", m.width, "")
		return view
	}

	header, footer, bodyHeight := m.frameParts()
	view.Content = lipgloss.JoinVertical(lipgloss.Left, header, m.panes(bodyHeight), footer)
	if m.editing {
		view.Content = overlayContent(view.Content, m.editModalView(), m.width, m.height)
	} else if m.add.step != addInactive {
		view.Content = overlayContent(view.Content, m.addModalView(), m.width, m.height)
	} else if m.menu.step != layoutMenuClosed {
		view.Content = overlayContent(view.Content, m.layoutMenuView(), m.width, m.height)
	}
	return view
}

func (m explorerModel) frameParts() (header, footer string, bodyHeight int) {
	width := max(1, m.width)
	header = lipgloss.JoinVertical(
		lipgloss.Left,
		explorerHeaderStyle.Width(width).Render(ansi.Truncate("store tui  •  "+m.location, width, "…")),
		ansi.Truncate(m.filter.View(), width, ""),
	)
	status := singleLine(m.status)
	hints := m.hints(width)
	// The status row is always reserved so status changes never shift the
	// panes; shifting frames leaves stale cells in some terminals.
	footerLines := []string{
		explorerHintStyle.Width(width).Render(hints),
		lipgloss.NewStyle().Width(width).Render(ansi.Truncate(status, width, "…")),
	}
	footer = lipgloss.JoinVertical(lipgloss.Left, footerLines...)
	return header, footer, max(1, m.height-lipgloss.Height(header)-lipgloss.Height(footer))
}

// explorerHint is one key hint. Lower priority hints are dropped first when
// the footer would need more than two lines.
type explorerHint struct {
	text     string
	priority int
}

func (m explorerModel) hints(width int) string {
	rename := "Ctrl+R rename"
	if n := len(m.marks); n > 0 {
		rename = fmt.Sprintf("Ctrl+R rename %d marked", n)
	}
	esc := "Esc clear/quit"
	if len(m.marks) > 0 && m.filter.Value() == "" {
		esc = "Esc unmark"
	}
	all := []explorerHint{
		{"↑↓ select", 2}, {"Tab mark", 6}, {"Ctrl+A mark all", 1}, {"Enter pull", 9}, {"Ctrl+O open", 9},
		{"Ctrl+N add", 5}, {"Ctrl+U replace", 4}, {"Ctrl+E edit", 7}, {rename, 8},
		{"Ctrl+D delete", 4}, {esc, 3},
		{"Ctrl+V view", 7}, {"Ctrl+S sort", 7},
	}
	sep := "  "
	if width < 64 {
		sep = " "
	}
	for minPriority := 0; ; minPriority++ {
		var lines []string
		line := ""
		for _, h := range all {
			if h.priority < minPriority {
				continue
			}
			switch {
			case line == "":
				line = h.text
			case ansi.StringWidth(line+sep+h.text) <= width:
				line += sep + h.text
			default:
				lines = append(lines, line)
				line = h.text
			}
		}
		lines = append(lines, line)
		if len(lines) <= 2 || minPriority >= 9 {
			return strings.Join(lines, "\n")
		}
	}
}

func (m *explorerModel) finish(action explorerAction) bool {
	if action != explorerQuit {
		item, ok := m.selectedItem()
		if !ok {
			return false
		}
		m.actionItem = item
	}
	m.action = action
	m.done = true
	return true
}

// toggleMark marks or unmarks the selected item and moves to the next one.
func (m *explorerModel) toggleMark() {
	item, ok := m.selectedItem()
	if !ok {
		return
	}
	if m.marks[item.ID] {
		delete(m.marks, item.ID)
	} else {
		m.marks[item.ID] = true
	}
	m.moveSelection(1)
}

// toggleVisibleMarks marks every item the filter shows, or unmarks them all
// when they are already marked.
func (m *explorerModel) toggleVisibleMarks() {
	visible := m.list.VisibleItems()
	all := len(visible) > 0
	for _, v := range visible {
		if item, ok := v.(storedItem); ok && !m.marks[item.item.ID] {
			all = false
			break
		}
	}
	for _, v := range visible {
		if item, ok := v.(storedItem); ok {
			if all {
				delete(m.marks, item.item.ID)
			} else {
				m.marks[item.item.ID] = true
			}
		}
	}
}

func (m *explorerModel) clearMarks() {
	clear(m.marks)
}

// restoreMarks keeps marks for items that still exist after a refresh.
func (m *explorerModel) restoreMarks(previous map[string]bool) {
	for _, item := range m.items {
		if previous[item.ID] {
			m.marks[item.ID] = true
		}
	}
}

func (m *explorerModel) moveSelection(step int) {
	rows := m.list.Items()
	for i := m.list.Index() + step; i >= 0 && i < len(rows); i += step {
		if _, ok := rows[i].(storedItem); ok {
			m.list.Select(i)
			m.syncDetails()
			return
		}
	}
}

// markedItems returns the marked items and every other item, in list order.
func (m explorerModel) markedItems() (marked, others []provider.Item) {
	for _, item := range m.items {
		if m.marks[item.ID] {
			marked = append(marked, item)
		} else {
			others = append(others, item)
		}
	}
	return marked, others
}

func (m explorerModel) selectedItem() (provider.Item, bool) {
	selected, ok := m.list.SelectedItem().(storedItem)
	if !ok {
		return provider.Item{}, false
	}
	return selected.item, true
}

func (m *explorerModel) syncDetails() {
	selected, ok := m.list.SelectedItem().(storedItem)
	if !ok {
		m.details.SetContent("No stored items match this filter.")
		return
	}

	item := selected.item
	content := []string{explorerHeaderStyle.Render(item.Title)}
	if m.layout.Grouping != groupFlat {
		content = append(content, detailRow("Group", m.layout.groupTitle(selected.group)))
	}
	content = append(content, "",
		detailRow("Type", typeLabel(item)),
		detailRow("Category", orDash(item.Category)),
		detailRow("Host", orDash(hostOf(item.Tags))),
		detailRow("Source", orDash(sourceOf(item.Tags))),
		detailRow("Tags", orDash(displayTags(item.Tags))),
		detailRow("Created", formatExplorerDate(item.Created)),
		detailRow("Updated", formatExplorerDate(item.Updated)),
		detailRow("ID", item.ID),
	)
	m.details.SetContent(strings.Join(content, "\n"))
	m.details.GotoTop()
}

func singleLine(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

func detailRow(label, value string) string {
	return explorerDetailLabel.Render(label+": ") + value
}

func (m *explorerModel) resize(width, height int) {
	m.width = max(1, width)
	m.height = max(1, height)
	m.filter.SetWidth(max(1, m.width-lipgloss.Width(m.filter.Prompt)-1))
	m.resizeAdd()

	_, _, bodyHeight := m.frameParts()
	if m.width >= 76 {
		leftWidth := max(24, (m.width-1)*34/100)
		rightWidth := max(1, m.width-leftWidth-1)
		m.resizeList(leftWidth, bodyHeight)
		m.details.SetWidth(max(1, rightWidth-2))
		m.details.SetHeight(max(1, bodyHeight-2))
		if m.editing {
			m.resizeEdit()
		}
		return
	}

	leftHeight := max(4, bodyHeight/2)
	rightHeight := max(3, bodyHeight-leftHeight)
	m.resizeList(m.width, leftHeight)
	m.details.SetWidth(max(1, m.width-2))
	m.details.SetHeight(max(1, rightHeight-2))
	if m.editing {
		m.resizeEdit()
	}
}

func (m explorerModel) listHeader(width, height int) string {
	title := fmt.Sprintf("Stored items (%d)", len(m.items))
	marks := ""
	if n := len(m.marks); n > 0 {
		marks = fmt.Sprintf(" • %d marked", n)
	}
	if height <= 2 {
		// Keep one row available for the list in short terminals.
		return ansi.Truncate(explorerHeaderStyle.Render(title)+" "+m.layout.summary(true)+marks, width, "…")
	}
	if width >= 58 {
		return ansi.Truncate(explorerHeaderStyle.Render(title+marks)+"  "+m.layout.summary(false), width, "…")
	}
	return explorerHeaderStyle.Render(ansi.Truncate(title+marks, width, "…")) + "\n" +
		ansi.Truncate(m.layout.summary(false), width, "…")
}

func (m *explorerModel) resizeList(width, height int) {
	width, height = max(1, width-2), max(1, height-2)
	headerHeight := lipgloss.Height(m.listHeader(width, height))
	m.list.SetSize(width, max(1, height-headerHeight))
}

func (m explorerModel) listPane(width, height int) string {
	header := m.listHeader(max(1, width-2), max(1, height-2))
	return explorerPaneStyle.Width(width).Height(height).Render(header + "\n" + m.list.View())
}

func (m explorerModel) panes(bodyHeight int) string {
	width := max(1, m.width)
	if width >= 76 {
		leftWidth := max(24, (width-1)*34/100)
		rightWidth := max(1, width-leftWidth-1)
		left := m.listPane(leftWidth, bodyHeight)
		right := explorerPaneStyle.
			Width(rightWidth).
			Height(bodyHeight).
			Render(m.details.View())
		return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	}

	leftHeight := max(4, bodyHeight/2)
	rightHeight := max(3, bodyHeight-leftHeight)
	left := m.listPane(width, leftHeight)
	right := explorerPaneStyle.
		Width(width).
		Height(rightHeight).
		Render(m.details.View())
	return lipgloss.JoinVertical(lipgloss.Left, left, right)
}

// TUI keeps one terminal program running while actions and prompts are handled
// inside the browser.
func (a *App) TUI(ctx context.Context) error {
	if a.Console == nil || !a.Console.tty {
		return errors.New("store tui requires an interactive terminal")
	}
	items, err := a.discover(ctx, nil)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	model := &explorerSession{
		browser: newExplorerModel(a.Location, items, "", "", ""),
		app:     a,
		ctx:     ctx,
	}
	model.browser.restoreLayout(a.TUIView)
	program := tea.NewProgram(model, tea.WithContext(ctx), tea.WithInput(a.Console.input), tea.WithOutput(a.Console.Out))
	model.send = program.Send
	_, err = program.Run()
	return err
}
