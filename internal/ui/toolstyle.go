package ui

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/RHamers/claudenator/internal/session/claudecode"
	"github.com/RHamers/claudenator/internal/session/opencode"
)

var toolStyles = map[string]lipgloss.Style{
	claudecode.ProviderName: lipgloss.NewStyle().Foreground(lipgloss.Color("12")),
	opencode.ProviderName:   lipgloss.NewStyle().Foreground(lipgloss.Color("10")),
}

var toolLabels = map[string]string{
	claudecode.ProviderName: "CC",
	opencode.ProviderName:   "OC",
}

// toolCell renders the Tool column's cell for provider. An unrecognized
// provider renders a plain gray "?" rather than crashing on a map miss —
// that's the entire story for a future provider not yet wired into these
// maps.
func toolCell(provider string) string {
	label, ok := toolLabels[provider]
	if !ok {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("?")
	}
	return toolStyles[provider].Render(label)
}
