package ui

import "github.com/charmbracelet/glamour"

// minMarkdownWidth is the floor renderMarkdown clamps width to, so glamour
// never gets asked to wrap to zero or negative columns.
const minMarkdownWidth = 10

func renderMarkdown(content string, width int) string {
	if width < minMarkdownWidth {
		width = minMarkdownWidth
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithAutoStyle(),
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
