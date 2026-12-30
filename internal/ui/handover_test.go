package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// mustWriteHandoverFile creates dir/.claudenator/handovers/name containing
// placeholder content, for tests that need a handover file present.
func mustWriteHandoverFile(t *testing.T, dir, name string) {
	t.Helper()
	handoversDir := filepath.Join(dir, ".claudenator", "handovers")
	if err := os.MkdirAll(handoversDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(handoversDir, name), []byte("# handover\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// enterHandoverPromptMode presses 'H' on a model whose browseCurrent has no
// handover files, landing directly in modeHandoverPrompt.
func enterHandoverPromptMode(m Model) (Model, tea.Cmd) {
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	return updated.(Model), cmd
}

func TestHKeyWithNoHandoverFilesGoesStraightToPrompt(t *testing.T) {
	m, _ := newBrowseTestModel(t) // no .claudenator/handovers present
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	if m.mode != modeHandoverPrompt {
		t.Fatalf("expected modeHandoverPrompt, got %v", m.mode)
	}
	if m.handoverPicked != "" {
		t.Fatalf("expected no file picked, got %q", m.handoverPicked)
	}
}

func TestHKeyWithHandoverFilesEntersPickMode(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	if m.mode != modeHandoverPick {
		t.Fatalf("expected modeHandoverPick, got %v", m.mode)
	}
	if len(m.handoverEntries) != 1 {
		t.Fatalf("expected 1 entry, got %v", m.handoverEntries)
	}
}

func TestEscInHandoverPickModeReturnsToBrowse(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != modeBrowse {
		t.Fatalf("expected modeBrowse, got %v", m.mode)
	}
}

func TestPlainEnterInBrowseModeIsUnaffectedByHandoverFiles(t *testing.T) {
	// regression: existing TestEnterInBrowseModeSetsPendingResumeAndQuits
	// behavior must hold even when handover files exist in the directory.
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	plan := m.PendingResume()
	if plan == nil || len(plan.Argv) != 1 || plan.Argv[0] != "claude" {
		t.Fatalf("expected unchanged bare-launch argv, got %v", plan)
	}
}

func TestComposeHandoverPromptWithNoFilePicked(t *testing.T) {
	if got := composeHandoverPrompt("hey continue", ""); got != "hey continue" {
		t.Fatalf("got %q", got)
	}
}

func TestComposeHandoverPromptWithFilePicked(t *testing.T) {
	want := "hey continue - .claudenator/handovers/abc123.md"
	if got := composeHandoverPrompt("hey continue", ".claudenator/handovers/abc123.md"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEnterInHandoverPromptModeSetsPendingResumeAndQuits(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m) // helper: press 'H' with no handover files present
	m = pressRunes(m, "hey continue")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected tea.Quit")
	}
	plan := m.PendingResume()
	if plan == nil || plan.Argv[1] != "hey continue" || plan.Dir != root {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestEmptyPromptShowsRequiredError(t *testing.T) {
	m, _ := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.handoverPromptErr == "" {
		t.Fatal("expected a required-prompt error")
	}
}

func TestEscInHandoverPromptModeReturnsToBrowse(t *testing.T) {
	m, _ := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != modeBrowse {
		t.Fatalf("expected modeBrowse, got %v", m.mode)
	}
}
