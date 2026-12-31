package ui

import (
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RHamers/claudenator/internal/session"
	"github.com/RHamers/claudenator/internal/session/claudecode"
	"github.com/RHamers/claudenator/internal/session/opencode"
)

// newBrowseTestModel builds a model rooted (for browsing purposes) at a
// temp directory containing a child "sub" which itself contains "nested".
func newBrowseTestModel(t *testing.T) (Model, string) {
	t.Helper()
	return newBrowseTestModelWithProviders(t, map[string]session.Provider{
		claudecode.ProviderName: stubProvider{},
		opencode.ProviderName:   stubOpenCodeProvider{},
	})
}

func TestNKeyEntersBrowseModeAtLaunchDir(t *testing.T) {
	m, root := newBrowseTestModel(t)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated.(Model)

	if m.mode != modeBrowse {
		t.Fatalf("expected modeBrowse, got %v", m.mode)
	}
	if m.browseCurrent != root {
		t.Fatalf("expected browseCurrent %q, got %q", root, m.browseCurrent)
	}
	if len(m.browseEntries) != 1 || m.browseEntries[0] != "sub" {
		t.Fatalf("expected entries [sub], got %v", m.browseEntries)
	}
}

func TestLDescendsIntoHighlightedSubdir(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m = pressRune(m, 'l')

	want := filepath.Join(root, "sub")
	if m.browseCurrent != want {
		t.Fatalf("expected browseCurrent %q, got %q", want, m.browseCurrent)
	}
	if len(m.browseEntries) != 1 || m.browseEntries[0] != "nested" {
		t.Fatalf("expected entries [nested], got %v", m.browseEntries)
	}
}

func TestHGoesBackUpOneLevel(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m = pressRune(m, 'l')
	m = pressRune(m, 'h')

	if m.browseCurrent != root {
		t.Fatalf("expected browseCurrent back at root %q, got %q", root, m.browseCurrent)
	}
}

func TestHAtRootDoesNotGoAboveLaunchDir(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m = pressRune(m, 'h')

	if m.browseCurrent != root {
		t.Fatalf("expected browseCurrent to stay at root %q, got %q", root, m.browseCurrent)
	}
}

func TestEnterInBrowseModeSetsPendingResumeAndQuits(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m = pressRune(m, 'l') // descend into "sub"

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeToolPick || m.toolPickKind != toolPickPlain {
		t.Fatalf("expected modeToolPick/toolPickPlain, got mode=%v kind=%v", m.mode, m.toolPickKind)
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code (cursor 0, alphabetical)
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("expected tea.Quit command")
	}
	plan := m.PendingResume()
	if plan == nil {
		t.Fatalf("expected pending resume plan")
	}
	wantDir := filepath.Join(root, "sub")
	if plan.Dir != wantDir {
		t.Fatalf("expected plan.Dir %q, got %q", wantDir, plan.Dir)
	}
	if len(plan.Argv) == 0 || plan.Argv[0] != "claude" {
		t.Fatalf("expected argv to start with claude, got %v", plan.Argv)
	}
}

func TestToolPickPlainFlowSelectsOpenCode(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m = pressRune(m, 'l') // descend into "sub"

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeToolPick || m.toolPickKind != toolPickPlain {
		t.Fatalf("expected modeToolPick/toolPickPlain, got mode=%v kind=%v", m.mode, m.toolPickKind)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}) // move from claude-code to opencode
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("expected tea.Quit command")
	}
	plan := m.PendingResume()
	if plan == nil || len(plan.Argv) == 0 || plan.Argv[0] != "opencode" {
		t.Fatalf("expected an opencode launch, got %+v", plan)
	}
	wantDir := filepath.Join(root, "sub")
	if plan.Dir != wantDir {
		t.Fatalf("expected plan.Dir %q, got %q", wantDir, plan.Dir)
	}
}

func TestEscCancelsBrowseModeBackToNormal(t *testing.T) {
	m, _ := newBrowseTestModel(t)
	m = pressRune(m, 'n')

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)

	if m.mode != modeNormal {
		t.Fatalf("expected modeNormal after esc, got %v", m.mode)
	}
	if m.PendingResume() != nil {
		t.Fatalf("expected no pending resume after cancelling")
	}
}
