package ui

import (
	"github.com/RHamers/claudenator/internal/session/claudecode"
	"github.com/RHamers/claudenator/internal/session/opencode"
)

var toolLabels = map[string]string{
	claudecode.ProviderName: "CC",
	opencode.ProviderName:   "OC",
}

// toolCell renders the Tool column's cell for provider as plain, unstyled
// text. It must not apply lipgloss (or any other ANSI) styling to the
// returned string: bubbles' table component truncates each cell by
// counting raw bytes/runes, which doesn't understand ANSI escape
// sequences — in a real color terminal that would corrupt or truncate the
// cell instead of showing a clean "CC"/"OC". An unrecognized provider
// renders a plain "?" rather than crashing on a map miss — that's the
// entire story for a future provider not yet wired into toolLabels.
func toolCell(provider string) string {
	label, ok := toolLabels[provider]
	if !ok {
		return "?"
	}
	return label
}
