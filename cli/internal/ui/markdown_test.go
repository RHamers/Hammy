package ui

import (
	"strings"
	"testing"
)

func TestRenderMarkdownKeepsHeadingAndBodyText(t *testing.T) {
	out := renderMarkdown("# Title\n\nBody text", 40)
	if !strings.Contains(out, "Title") || !strings.Contains(out, "Body text") {
		t.Fatalf("expected rendered output to contain the heading and body text, got %q", out)
	}
}

func TestRenderMarkdownOnEmptyContentDoesNotPanic(t *testing.T) {
	_ = renderMarkdown("", 40)
}

func TestRenderMarkdownOnNarrowOrZeroWidthDoesNotPanic(t *testing.T) {
	_ = renderMarkdown("some text", 0)
	_ = renderMarkdown("some text", -5)
}
