package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	reviewCursorStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	reviewWarningStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
)

// renameReview lists an agent's proposed renames so the user can choose
// which ones to apply.
type renameReview struct {
	proposals []renameProposal
	unchanged int
	invalid   int
	cursor    int
	note      string
}

func newRenameReview(s renameSuggestions) *renameReview {
	return &renameReview{proposals: s.proposals, unchanged: s.unchanged, invalid: s.invalid}
}

func (r *renameReview) selectedCount() int {
	n := 0
	for _, p := range r.proposals {
		if p.selected {
			n++
		}
	}
	return n
}

type reviewOutcome int

const (
	reviewContinue reviewOutcome = iota
	reviewCancel
	reviewApply
)

func (r *renameReview) update(key tea.KeyPressMsg) reviewOutcome {
	r.note = ""
	switch key.String() {
	case "up", "k":
		if r.cursor > 0 {
			r.cursor--
		}
	case "down", "j":
		if r.cursor < len(r.proposals)-1 {
			r.cursor++
		}
	case "home":
		r.cursor = 0
	case "end":
		r.cursor = len(r.proposals) - 1
	case "space", " ", "x":
		r.proposals[r.cursor].selected = !r.proposals[r.cursor].selected
	case "a":
		all := r.selectedCount() == len(r.proposals)
		for i := range r.proposals {
			r.proposals[i].selected = !all
		}
	case "enter":
		if r.selectedCount() == 0 {
			r.note = "Check at least one rename, or press Esc to cancel."
			return reviewContinue
		}
		return reviewApply
	case "esc":
		return reviewCancel
	}
	return reviewContinue
}

// selected returns the checked proposals.
func (r *renameReview) selected() []renameProposal {
	var out []renameProposal
	for _, p := range r.proposals {
		if p.selected {
			out = append(out, p)
		}
	}
	return out
}

func (r *renameReview) rows(width, height int) []string {
	lines := []string{
		explorerHeaderStyle.Render(ansi.Truncate(fmt.Sprintf("Rename %d of %d suggested", r.selectedCount(), len(r.proposals)), width, "…")),
	}
	var skipped []string
	if r.unchanged > 0 {
		skipped = append(skipped, fmt.Sprintf("%d kept their name", r.unchanged))
	}
	if r.invalid > 0 {
		skipped = append(skipped, fmt.Sprintf("%d invalid suggestion(s) skipped", r.invalid))
	}
	if len(skipped) > 0 {
		lines = append(lines, explorerHintStyle.Render(ansi.Truncate(strings.Join(skipped, " • "), width, "…")))
	}

	// Fit the list between the header and the detail and hint lines.
	visible := max(1, min(len(r.proposals), height-len(lines)-6))
	start := min(max(0, r.cursor-visible/2), len(r.proposals)-visible)
	nameWidth := max(4, (width-9)/2)
	for i := start; i < start+visible; i++ {
		p := r.proposals[i]
		box := "[ ]"
		if p.selected {
			box = "[x]"
		}
		pointer := "  "
		if i == r.cursor {
			pointer = "› "
		}
		warn := " "
		if p.warning != "" {
			warn = "!"
		}
		from := ansi.Truncate(p.item.Title, nameWidth, "…")
		from += strings.Repeat(" ", max(0, nameWidth-ansi.StringWidth(from)))
		line := ansi.Truncate(pointer+box+warn+from+" → "+p.name, width, "…")
		switch {
		case i == r.cursor:
			line = reviewCursorStyle.Render(line)
		case p.warning != "":
			line = reviewWarningStyle.Render(line)
		}
		lines = append(lines, line)
	}

	current := r.proposals[r.cursor]
	detail := explorerHintStyle.Render(ansi.Truncate("To: "+current.name, width, "…"))
	if current.warning != "" {
		detail = reviewWarningStyle.Render(ansi.Truncate("! "+current.warning, width, "…"))
	}
	if r.note != "" {
		detail = ansi.Truncate(r.note, width, "…")
	}
	hint := "↑↓ move • Space toggle • a all • Enter rename • Esc cancel"
	if ansi.StringWidth(hint) > width {
		hint = "Space toggle • Enter rename • Esc cancel"
	}
	return append(lines, "", detail, explorerHintStyle.Render(ansi.Truncate(hint, width, "…")))
}
