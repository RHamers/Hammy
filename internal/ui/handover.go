package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/RHamers/claudenator/internal/handover"
	"github.com/RHamers/claudenator/internal/resume"
)

// beginHandover lists the handover files available in the directory
// currently being browsed. If there are none, it skips straight to the
// prompt step with no file picked; otherwise it enters the pick mode so the
// user can choose one (or "(none)").
func (m Model) beginHandover() (tea.Model, tea.Cmd) {
	entries, err := handover.List(m.browseCurrent)
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	if len(entries) == 0 {
		return m.beginHandoverPrompt("")
	}
	m.err = ""
	m.handoverEntries = entries
	m.handoverCursor = 0
	m.mode = modeHandoverPick
	return m, nil
}

func (m Model) updateHandoverPickMode(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch keyMsg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = modeBrowse
		return m, nil
	case "j", "down":
		if m.handoverCursor < len(m.handoverEntries) {
			m.handoverCursor++
		}
	case "k", "up":
		if m.handoverCursor > 0 {
			m.handoverCursor--
		}
	case "enter":
		picked := ""
		if m.handoverCursor > 0 {
			picked = m.handoverEntries[m.handoverCursor-1]
		}
		return m.beginHandoverPrompt(picked)
	}
	return m, nil
}

func (m Model) handoverPickView() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Pick a handover file in: %s\n\n", m.browseCurrent)
	for i := 0; i <= len(m.handoverEntries); i++ {
		cursor := "  "
		if i == m.handoverCursor {
			cursor = "> "
		}
		if i == 0 {
			fmt.Fprintf(&b, "%s(none)\n", cursor)
			continue
		}
		fmt.Fprintf(&b, "%s%s\n", cursor, m.handoverEntries[i-1])
	}
	b.WriteString("\nenter: pick   j/k: move   esc: cancel\n")
	if m.err != "" {
		b.WriteString("\n" + m.err)
	}
	return b.String()
}

// beginHandoverPrompt enters the prompt-composing step, remembering which
// handover file (if any) was picked.
func (m Model) beginHandoverPrompt(picked string) (tea.Model, tea.Cmd) {
	m.err = ""
	m.handoverPicked = picked
	m.handoverPromptErr = ""
	m.handoverPromptInput.SetValue("")
	m.handoverPromptInput.Focus()
	m.mode = modeHandoverPrompt
	return m, nil
}

func (m Model) updateHandoverPromptMode(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch keyMsg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		m.mode = modeBrowse
		m.handoverPromptInput.SetValue("")
		m.handoverPromptErr = ""
		return m, nil
	case tea.KeyEnter:
		typed := strings.TrimSpace(m.handoverPromptInput.Value())
		if typed == "" {
			m.handoverPromptErr = "prompt is required"
			return m, nil
		}
		m.pendingResume = &resume.Plan{
			// "--" stops a leading "-" in the prompt from being parsed as
			// a claude CLI flag. The trailing space on the prompt ensures
			// the argv value can never be byte-identical to a registered
			// claude subcommand name (e.g. "mcp", "update"), which "--"
			// alone does not prevent; a trailing space is invisible to
			// Claude reading it as a chat message.
			Argv: []string{"claude", "--", composeHandoverPrompt(typed, m.handoverPicked) + " "},
			Dir:  m.browseCurrent,
		}
		return m, tea.Quit
	}
	var cmd tea.Cmd
	m.handoverPromptInput, cmd = m.handoverPromptInput.Update(keyMsg)
	return m, cmd
}

func (m Model) handoverPromptView() string {
	body := "New session with handover\n\n" + m.handoverPromptInput.View()
	if m.handoverPromptErr != "" {
		body += "\n" + m.handoverPromptErr
	}
	body += "\n\nenter: confirm   esc: cancel"
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render(body)
}

// composeHandoverPrompt builds the seeded first prompt for a new session
// from the typed opening line and, if one was picked, a reference to the
// handover file.
func composeHandoverPrompt(typed, picked string) string {
	typed = strings.TrimSpace(typed)
	if picked == "" {
		return typed
	}
	return typed + " - " + picked
}
