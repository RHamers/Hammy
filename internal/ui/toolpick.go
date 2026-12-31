package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RHamers/claudenator/internal/resume"
	"github.com/RHamers/claudenator/internal/session"
)

type toolPickKind int

const (
	toolPickPlain toolPickKind = iota
	toolPickHandover
)

// sortedProviderNames returns providers' keys in alphabetical order, so the
// tool picker's list (and its cursor positions) are deterministic.
func sortedProviderNames(providers map[string]session.Provider) []string {
	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// beginToolPick enters the tool-picker step. kind says which flow to
// resume once a tool is chosen: toolPickPlain launches immediately,
// toolPickHandover proceeds to the handover prompt step.
func (m Model) beginToolPick(kind toolPickKind) (tea.Model, tea.Cmd) {
	m.err = ""
	m.toolPickKind = kind
	m.toolPickCursor = 0
	m.mode = modeToolPick
	return m, nil
}

func (m Model) updateToolPickMode(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd) {
	names := sortedProviderNames(m.providers)
	switch keyMsg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = modeBrowse
		return m, nil
	case "j", "down":
		if m.toolPickCursor < len(names)-1 {
			m.toolPickCursor++
		}
	case "k", "up":
		if m.toolPickCursor > 0 {
			m.toolPickCursor--
		}
	case "enter":
		if len(names) == 0 {
			return m, nil
		}
		chosen := names[m.toolPickCursor]
		provider, ok := m.providers[chosen]
		if !ok {
			return m, nil
		}
		switch m.toolPickKind {
		case toolPickPlain:
			m.pendingResume = &resume.Plan{Argv: provider.NewArgv(""), Dir: m.browseCurrent}
			return m, tea.Quit
		case toolPickHandover:
			m.newSessionTool = chosen
			return m.beginHandoverPrompt(m.handoverPicked)
		}
	}
	return m, nil
}

func (m Model) toolPickView() string {
	names := sortedProviderNames(m.providers)
	var b strings.Builder
	b.WriteString("Pick a tool\n\n")
	for i, name := range names {
		cursor := "  "
		if i == m.toolPickCursor {
			cursor = "> "
		}
		display := toolDisplayNames[name]
		if display == "" {
			display = "?"
		}
		fmt.Fprintf(&b, "%s%s\n", cursor, display)
	}
	if len(names) == 0 {
		b.WriteString("(no tools available)\n")
	}
	b.WriteString("\nenter: pick   j/k: move   esc: cancel\n")
	if m.err != "" {
		b.WriteString("\n" + m.err)
	}
	return b.String()
}
