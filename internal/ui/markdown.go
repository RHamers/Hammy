package ui

import (
	"os"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
)

// minMarkdownWidth is the floor renderMarkdown clamps width to, so glamour
// never gets asked to wrap to zero or negative columns.
const minMarkdownWidth = 10

// markdownStyleName picks glamour's standard style name from signals that
// are already cheap/cached by the time this runs, instead of calling
// glamour.WithAutoStyle(). WithAutoStyle makes glamour perform its own
// uncached terminal background query via termenv (an OSC 11 escape
// sequence), independent of anything bubbletea/lipgloss already did — once
// Bubble Tea owns stdin, that query races it for the reply, which can
// freeze the UI for several seconds and leak raw escape-sequence bytes into
// whatever text input happens to be focused.
//
// lipgloss.HasDarkBackground() is safe to call here: bubbletea's tea_init.go
// already calls it once during tea.Program startup, before taking over
// stdin, which populates a sync.Once-guarded cache in lipgloss's default
// renderer. Calling it again here just reads that cached value.
func markdownStyleName() string {
	if !term.IsTerminal(os.Stdout.Fd()) {
		return styles.NoTTYStyle
	}
	if lipgloss.HasDarkBackground() {
		return styles.DarkStyle
	}
	return styles.LightStyle
}

func renderMarkdown(content string, width int) string {
	if width < minMarkdownWidth {
		width = minMarkdownWidth
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle(markdownStyleName()),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return content
	}
	out, err := renderer.Render(content)
	if err != nil {
		return content
	}
	return out
}
