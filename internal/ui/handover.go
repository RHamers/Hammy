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
// currently being browsed. If there are none, it skips straight to the tool
// picker (and from there to the prompt step) with no file picked; otherwise
// it enters the pick mode so the user can choose one (or "(none)").
func (m Model) beginHandover() (tea.Model, tea.Cmd) {
	entries, err := handover.List(m.browseCurrent)
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	if len(entries) == 0 {
		m.handoverPicked = ""
		return m.beginToolPick(toolPickHandover)
	}
	m.err = ""
	m.handoverEntries = entries
	m.handoverCursor = 0
	m.mode = modeHandoverPick
	m.handoverContents = loadHandoverContents(m.browseCurrent, entries)
	m.resizeHandoverPanes()
	m.refreshHandoverPreviewContent()
	return m, nil
}

// loadHandoverContents reads every entry's file content up front — there
// are only ever a handful of handover files — so moving the picker's
// cursor never touches disk. An entry whose file can no longer be read
// (e.g. deleted between List and Read) maps to "" rather than failing the
// whole picker.
func loadHandoverContents(dir string, entries []string) map[string]string {
	contents := make(map[string]string, len(entries))
	for _, e := range entries {
		content, err := handover.Read(dir, e)
		if err != nil {
			content = ""
		}
		contents[e] = content
	}
	return contents
}

// longestEntryLabelLen returns the length of the longest label
// handoverPickView renders in its list column, "(none)" included, so the
// list column is never narrower than its own longest row.
func longestEntryLabelLen(entries []string) int {
	longest := len("(none)")
	for _, e := range entries {
		if n := len(e); n > longest {
			longest = n
		}
	}
	return longest
}

// resizeHandoverPanes sizes the panes used by the current handover mode to
// fit m.width/m.height. It is a no-op outside handover modes, so calling it
// unconditionally from Update's resize handler is always safe.
func (m *Model) resizeHandoverPanes() {
	switch m.mode {
	case modeHandoverPick:
		_, previewWidth := handoverPickLayout(m.width, longestEntryLabelLen(m.handoverEntries))
		m.handoverPreview.Width = previewWidth
		m.handoverPreview.Height = handoverPaneHeight(m.height)
	case modeHandoverPrompt:
		promptWidth, previewWidth := handoverPromptLayout(m.width)
		m.handoverPromptInput.SetWidth(promptWidth)
		m.handoverPreview.Width = previewWidth
		m.handoverPreview.Height = handoverPaneHeight(m.height)
	}
}

// refreshHandoverPreviewContent sets the preview pane's content for the
// current handover mode. It is a no-op outside handover modes.
func (m *Model) refreshHandoverPreviewContent() {
	switch m.mode {
	case modeHandoverPick:
		if m.handoverCursor == 0 {
			m.handoverPreview.SetContent("")
			return
		}
		entry := m.handoverEntries[m.handoverCursor-1]
		m.handoverPreview.SetContent(renderMarkdown(m.handoverContents[entry], m.handoverPreview.Width))
	case modeHandoverPrompt:
		if m.handoverPicked == "" {
			return
		}
		m.handoverPreview.SetContent(renderMarkdown(m.handoverContents[m.handoverPicked], m.handoverPreview.Width))
	}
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
		m.handoverPicked = picked
		return m.beginToolPick(toolPickHandover)
	}
	m.refreshHandoverPreviewContent()
	return m, nil
}

func (m Model) handoverPickView() string {
	var list strings.Builder
	fmt.Fprintf(&list, "Pick a handover file in: %s\n\n", m.browseCurrent)
	for i := 0; i <= len(m.handoverEntries); i++ {
		cursor := "  "
		if i == m.handoverCursor {
			cursor = "> "
		}
		if i == 0 {
			fmt.Fprintf(&list, "%s(none)\n", cursor)
			continue
		}
		fmt.Fprintf(&list, "%s%s\n", cursor, m.handoverEntries[i-1])
	}
	list.WriteString("\nenter: pick   j/k: move   esc: cancel\n")
	if m.err != "" {
		list.WriteString("\n" + m.err)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, list.String(), "  ", m.handoverPreview.View())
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
	m.resizeHandoverPanes()
	m.refreshHandoverPreviewContent()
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
	case tea.KeyPgUp:
		if m.handoverPicked != "" {
			m.handoverPreview.PageUp()
		}
		return m, nil
	case tea.KeyPgDown:
		if m.handoverPicked != "" {
			m.handoverPreview.PageDown()
		}
		return m, nil
	case tea.KeyEnter:
		typed := strings.TrimSpace(m.handoverPromptInput.Value())
		if typed == "" {
			m.handoverPromptErr = "prompt is required"
			return m, nil
		}
		provider, ok := m.providers[m.newSessionTool]
		if !ok {
			m.handoverPromptErr = fmt.Sprintf("no provider registered for %q", m.newSessionTool)
			return m, nil
		}
		m.pendingResume = &resume.Plan{
			Argv: provider.NewArgv(composeHandoverPrompt(typed, m.handoverPicked)),
			Dir:  m.browseCurrent,
		}
		return m, tea.Quit
	}
	var cmd tea.Cmd
	m.handoverPromptInput, cmd = m.handoverPromptInput.Update(keyMsg)
	return m, cmd
}

func (m Model) handoverPromptView() string {
	hint := "enter: confirm   esc: cancel"
	if m.handoverPicked != "" {
		hint += "   pgup/pgdn: scroll preview"
	}
	body := "New session with handover\n\nPrompt:\n" + m.handoverPromptInput.View()
	if m.handoverPromptErr != "" {
		body += "\n" + m.handoverPromptErr
	}
	body += "\n\n" + hint
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render(body)
	if m.handoverPicked == "" {
		return box
	}
	preview := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render(m.handoverPreview.View())
	return lipgloss.JoinHorizontal(lipgloss.Top, box, "  ", preview)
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
