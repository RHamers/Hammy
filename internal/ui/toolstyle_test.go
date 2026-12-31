package ui

import (
	"strings"
	"testing"

	"github.com/RHamers/claudenator/internal/session/claudecode"
	"github.com/RHamers/claudenator/internal/session/opencode"
)

func TestToolCellKnownProviders(t *testing.T) {
	if !strings.Contains(toolCell(claudecode.ProviderName), "CC") {
		t.Fatalf("expected claude-code cell to contain CC")
	}
	if !strings.Contains(toolCell(opencode.ProviderName), "OC") {
		t.Fatalf("expected opencode cell to contain OC")
	}
}

func TestToolCellUnknownProviderFallsBackToQuestionMark(t *testing.T) {
	got := toolCell("some-future-tool")
	if !strings.Contains(got, "?") {
		t.Fatalf("expected fallback %q to contain ?, got %q", "?", got)
	}
}
