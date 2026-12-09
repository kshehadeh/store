package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"

	"github.com/kshehadeh/store/internal/config"
	"github.com/kshehadeh/store/internal/provider"
)

// explorerSession intercepts action and prompt completion instead of letting
// their Quit commands release the terminal.
type explorerSession struct {
	browser  explorerModel
	app      *App
	ctx      context.Context
	send     func(tea.Msg)
	busy     bool
	prompt   *explorerPrompt
	result   *explorerResultModal
	review   *renameReview
	copyText func(string) error
	// cancelAction stops a running action that can be canceled with Esc.
	cancelAction context.CancelFunc
}

// explorerStatus updates the status line while an action runs.
type explorerStatus string

type explorerResultModal struct {
	viewport.Model
	text    *string
	status  string
	copying bool
}

type explorerCopyResult struct {
	modal *explorerResultModal
	err   error
}

type explorerPrompt struct {
	model tea.Model
	reply chan tea.Model
}

type explorerResult struct {
	action     explorerAction
	item       provider.Item
	items      []provider.Item
	refreshed  bool
	clearQuery bool
	detail     provider.Detail
	created    keepResult
	status     string
	output     string
	text       *string
	renames    renameSuggestions
	err        error
}

func (s *explorerSession) Init() tea.Cmd { return s.browser.Init() }

func (s *explorerSession) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case explorerCopyResult:
		// A copy may finish after the user closes or replaces its modal.
		if s.result == msg.modal {
			s.result.copying = false
			s.result.status = "Copied to clipboard."
			if msg.err != nil {
				s.result.status = "Copy failed. Try again."
			}
		}
		return s, nil
	case explorerStatus:
		if s.busy {
			s.browser.status = string(msg)
		}
		return s, nil
	case explorerPrompt:
		s.prompt = &msg
		s.sizePrompt()
		return s, s.prompt.model.Init()
	case explorerResult:
		s.complete(msg)
		return s, s.browser.Init()
	case tea.WindowSizeMsg:
		s.browser.resize(msg.Width, msg.Height)
		s.sizePrompt()
		s.sizeResult()
		return s, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return s, tea.Quit
		}
	}
	if s.prompt != nil {
		next, cmd := s.prompt.model.Update(msg)
		s.prompt.model = next
		done := false
		switch m := next.(type) {
		case inputModel:
			done = m.done
		case choiceModel:
			done = m.done
		}
		if done {
			s.prompt.reply <- next
			s.prompt = nil
			return s, nil
		}
		return s, cmd
	}
	if s.result != nil {
		if key, ok := msg.(tea.KeyPressMsg); ok {
			switch key.String() {
			case "c":
				if s.result.text == nil || s.result.copying {
					return s, nil
				}
				modal, text := s.result, *s.result.text
				write := s.copyText
				if write == nil {
					write = clipboard.WriteAll
				}
				modal.copying, modal.status = true, "Copying…"
				return s, func() tea.Msg {
					return explorerCopyResult{modal: modal, err: write(text)}
				}
			case "enter", "esc":
				s.result = nil
				return s, s.browser.Init()
			}
		}
		var cmd tea.Cmd
		s.result.Model, cmd = s.result.Model.Update(msg)
		return s, cmd
	}
	if s.review != nil {
		key, ok := msg.(tea.KeyPressMsg)
		if !ok {
			return s, nil
		}
		switch s.review.update(key) {
		case reviewCancel:
			s.review = nil
			s.browser.status = "Batch rename canceled."
			return s, s.browser.Init()
		case reviewApply:
			proposals := s.review.selected()
			s.review = nil
			s.busy = true
			s.browser.status = fmt.Sprintf("Renaming %d items…", len(proposals))
			return s, s.applyRenamesCommand(proposals)
		}
		return s, nil
	}
	if s.busy {
		if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" && s.cancelAction != nil {
			s.cancelAction()
			s.browser.status = "Canceling…"
		}
		return s, nil
	}
	status, layout := s.browser.status, s.browser.layout
	next, cmd := s.browser.Update(msg)
	s.browser = next.(explorerModel)
	if s.browser.layout != layout && s.app.SaveTUIView != nil {
		if err := s.app.SaveTUIView(config.TUIView(s.browser.layout)); err != nil {
			s.browser.status = "Could not save view settings: " + err.Error()
		}
	}
	if s.browser.status != status {
		s.browser.resize(s.browser.width, s.browser.height)
	}
	if !s.browser.done || s.browser.action == explorerQuit {
		return s, cmd
	}
	s.browser.done = false
	s.busy = true
	s.browser.status = "Working…"
	s.browser.resize(s.browser.width, s.browser.height)
	return s, s.actionCommand()
}

func (s *explorerSession) sizePrompt() {
	if s.prompt == nil {
		return
	}
	w := editModalInnerWidth(s.browser.width)
	next, _ := s.prompt.model.Update(tea.WindowSizeMsg{Width: w, Height: max(1, s.browser.height-6)})
	s.prompt.model = next
}

func (s *explorerSession) sizeResult() {
	if s.result == nil {
		return
	}
	s.result.SetWidth(editModalInnerWidth(s.browser.width))
	s.result.SetHeight(max(1, min(14, s.browser.height-7)))
}

func (s *explorerSession) View() tea.View {
	view := s.browser.View()
	if s.browser.width < 40 || s.browser.height < 12 {
		return view
	}
	var modal string
	if s.prompt != nil {
		// Wrap long prompt labels without losing the input or bottom border.
		content := ansi.Wrap(s.prompt.model.View().Content, editModalInnerWidth(s.browser.width), "")
		rows := strings.Split(content, "\n")
		if len(rows) > s.browser.height-4 {
			// Keep the input and hint visible; the full label is normally short.
			rows = append(rows[:s.browser.height-6], rows[len(rows)-2:]...)
		}
		modal = s.browser.modalFrame(rows)
	} else if s.review != nil {
		modal = s.browser.modalFrame(s.review.rows(editModalInnerWidth(s.browser.width), s.browser.height-4))
	} else if s.result != nil {
		header := "Command result"
		if s.result.status != "" {
			header = s.result.status
		}
		hint := "↑↓ scroll • Enter/Esc close"
		if s.result.text != nil {
			hint = "c copy • " + hint
			if ansi.StringWidth(hint) > editModalInnerWidth(s.browser.width) {
				hint = "c copy • ↑↓ scroll • Esc close"
			}
		}
		modal = s.browser.modalFrame([]string{
			explorerHeaderStyle.Render(header),
			s.result.View(),
			explorerHintStyle.Render(hint),
		})
	}
	if modal != "" {
		view.Content = overlayContent(view.Content, modal, s.browser.width, s.browser.height)
	}
	return view
}

func (s *explorerSession) actionCommand() tea.Cmd {
	// Read form values before starting the worker. The worker never accesses
	// mutable browser models, which may be resized while it runs.
	action, item := s.browser.action, s.browser.actionItem
	description, userTags := s.browser.editedDescription, s.browser.editedTags
	var keepOptions KeepOptions
	if action == explorerCreate {
		keepOptions = s.browser.addKeepOptions()
	} else if action == explorerReplace {
		keepOptions = s.browser.replaceKeepOptions()
	}
	marked, others := s.browser.markedItems()
	actionCtx := s.ctx
	if action == explorerBatchRename {
		var cancel context.CancelFunc
		actionCtx, cancel = context.WithCancel(s.ctx)
		s.cancelAction = cancel
	}
	return func() tea.Msg {
		var output, info bytes.Buffer
		a := *s.app
		a.Stdout = &output
		a.Console = &Console{Out: &info, Interactive: true, tty: true}
		a.Console.runModel = func(model tea.Model) (tea.Model, error) {
			reply := make(chan tea.Model, 1)
			s.send(explorerPrompt{model: model, reply: reply})
			select {
			case next := <-reply:
				return next, nil
			case <-s.ctx.Done():
				return nil, s.ctx.Err()
			}
		}
		r := explorerResult{action: action, item: item}
		refresh := false
		switch action {
		case explorerPull:
			r.err = a.Pull(s.ctx, PullOptions{ID: item.ID})
			r.status = fmt.Sprintf("Pulled %q.", item.Title)
		case explorerOpen:
			r.err = a.openProviderItem(s.ctx, item.ID)
			r.status = fmt.Sprintf("Opened %q in its provider.", item.Title)
		case explorerRename:
			var title string
			title, r.err = a.Console.Ask("Rename item", item.Title)
			if r.err == nil {
				r.err = a.Rename(s.ctx, item.ID, title)
				refresh, r.clearQuery = r.err == nil, r.err == nil
				r.status = fmt.Sprintf("Renamed %q.", strings.TrimSpace(title))
			}
		case explorerBatchRename:
			if a.Agent == nil {
				r.err = a.noAgentError()
				break
			}
			saved := ""
			if a.RenameGuidance != nil {
				saved = a.RenameGuidance()
			}
			var guidance string
			guidance, r.err = a.Console.Edit(fmt.Sprintf("Naming guidance for %d items (optional; remembered for next time)", len(marked)), saved)
			if r.err == nil && guidance != saved && a.SaveRenameGuidance != nil {
				// Remembering guidance is a convenience; never block the rename.
				_ = a.SaveRenameGuidance(guidance)
			}
			if r.err == nil {
				r.renames, r.err = a.suggestRenames(actionCtx, marked, others, guidance, func(status string) {
					s.send(explorerStatus(status))
				})
			}
		case explorerDelete:
			var title string
			var deleted bool
			title, deleted, r.err = a.Delete(s.ctx, "", item.ID)
			refresh = deleted
			r.status = "Delete canceled."
			if deleted {
				r.status = fmt.Sprintf("Deleted %q.", title)
			}
		case explorerEdit:
			r.detail, r.err = a.Provider.GetItem(s.ctx, item.ID)
		case explorerSaveEdit:
			r.err = a.EditItem(s.ctx, item.ID, description, userTags)
			refresh = r.err == nil
			r.status = fmt.Sprintf("Updated %q.", item.Title)
		case explorerCreate:
			r.created, r.err = a.keep(s.ctx, keepOptions)
			refresh, r.clearQuery = r.created.created, r.created.created
			r.status = fmt.Sprintf("Added %q (%s, %s).", r.created.name, r.created.kind, humanSize(r.created.size))
		case explorerReplace:
			r.created, r.err = a.keep(s.ctx, keepOptions)
			refresh = r.err == nil
			r.status = fmt.Sprintf("Replaced content of %q (%s, %s).", item.Title, r.created.kind, humanSize(r.created.size))
		}
		if refresh {
			var err error
			r.items, err = a.discover(s.ctx, nil)
			r.refreshed = err == nil
			// A successful mutation must not be retried if only refresh failed.
			if err != nil {
				r.output = fmt.Sprintf("%s\nCould not refresh items: %s", r.status, err)
			}
		}
		if action == explorerPull {
			r.output = output.String()
			// Only successful text pulls write to stdout. File/folder pulls
			// report saved paths through Console instead.
			if r.err == nil && info.Len() == 0 {
				text := r.output
				r.text = &text
			}
			if info.Len() > 0 {
				if r.output != "" {
					r.output += "\n"
				}
				r.output += strings.TrimSpace(info.String())
			}
		}
		return r
	}
}

// applyRenamesCommand renames the reviewed items, then refreshes the list.
func (s *explorerSession) applyRenamesCommand(proposals []renameProposal) tea.Cmd {
	return func() tea.Msg {
		a := *s.app
		r := explorerResult{action: explorerApplyRenames}
		renamed, failures := a.applyRenames(s.ctx, proposals)
		r.status = fmt.Sprintf("Renamed %d of %d items.", renamed, len(proposals))
		if len(failures) > 0 {
			r.output = r.status + " These failed:\n\n" + strings.Join(failures, "\n")
		}
		var err error
		r.items, err = a.discover(s.ctx, nil)
		r.refreshed = err == nil
		if err != nil {
			r.output = strings.TrimSpace(r.output + "\nCould not refresh items: " + err.Error())
		}
		return r
	}
}

func (s *explorerSession) complete(r explorerResult) {
	defer func() { s.browser.resize(s.browser.width, s.browser.height) }()
	description, userTags := s.browser.editedDescription, s.browser.editedTags
	s.busy = false
	if s.cancelAction != nil {
		s.cancelAction()
		s.cancelAction = nil
	}
	s.browser.action = explorerNoAction
	s.browser.status = r.status
	if errors.Is(r.err, errCancelled) || r.action == explorerBatchRename && errors.Is(r.err, context.Canceled) {
		s.browser.status = "Command canceled."
		return
	}
	if r.action == explorerBatchRename && r.err == nil {
		if len(r.renames.proposals) == 0 {
			s.browser.status = fmt.Sprintf("The agent suggested no new names (%d kept, %d invalid).", r.renames.unchanged, r.renames.invalid)
			return
		}
		s.browser.status = ""
		s.review = newRenameReview(r.renames)
		return
	}
	if r.err != nil && r.action == explorerReplace {
		s.browser.add.err = r.err.Error()
		s.browser.add.confirm = newInputModel("Type yes to replace the content", "", false)
		s.browser.status = "Replacement failed."
		return
	}
	if r.err != nil && (r.action == explorerSaveEdit || r.action == explorerCreate && !r.created.created) {
		s.browser.resumeEdit(r.err)
		return
	}
	if r.refreshed {
		selected, _ := s.browser.list.SelectedItem().(storedItem)
		selectedID := r.item.ID
		if r.action == explorerCreate {
			selectedID = r.created.id
		}
		if selected.item.ID != selectedID {
			selected = storedItem{item: provider.Item{ID: selectedID}}
		}
		if r.clearQuery {
			s.browser.filter.Reset()
			s.browser.query = ""
		}
		s.browser.items = r.items
		// A batch rename finishes the marked work; other actions keep marks.
		marks := s.browser.marks
		s.browser.marks = map[string]bool{}
		if r.action == explorerApplyRenames {
			marks = nil
		}
		s.browser.restoreMarks(marks)
		s.browser.rebuildRows(selected)
	}
	if r.refreshed || r.err == nil && (r.action == explorerSaveEdit || r.action == explorerCreate || r.action == explorerReplace) {
		s.browser.editing = false
		s.browser.closeAdd()
	}
	if r.err == nil && r.action == explorerEdit {
		s.browser.status = ""
		s.browser.openEdit(r.detail.Item, r.detail.Description)
		return
	}
	if r.err != nil {
		s.browser.status = "Command failed."
		r.output = r.err.Error()
		if r.action == explorerCreate && r.created.id != "" {
			s.browser.add = addFlow{}
			s.browser.editCreatedItem(r.created, description, userTags, r.err)
			return
		}
	}
	if r.output != "" || r.text != nil {
		v := viewport.New()
		v.SoftWrap = true
		// Pulled secrets may contain terminal controls. Show text, not escape
		// sequences, and keep it only in the dismissible result modal.
		v.SetContent(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return -1
			}
			return r
		}, ansi.Strip(r.output)))
		s.result = &explorerResultModal{Model: v}
		if r.err == nil && r.action == explorerPull {
			s.result.text = r.text
		}
		s.sizeResult()
	}
}
