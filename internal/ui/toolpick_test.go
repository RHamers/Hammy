package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RHamers/claudenator/internal/session"
)

// stubOpenCodeProvider is the opencode-flavored fake this task registers
// alongside stubProvider (claude-code-flavored, internal/ui/resume_test.go)
// so tests can prove the picker launches whichever provider was actually
// selected, not just whatever happens to be in the map.
type stubOpenCodeProvider struct{}

func (stubOpenCodeProvider) List() ([]session.Session, error) { return nil, nil }
func (stubOpenCodeProvider) ResumeArgv(s session.Session, fork bool, name string) []string {
	return []string{"opencode", "--session", s.ID}
}
func (stubOpenCodeProvider) Delete(s session.Session) error                     { return nil }
func (stubOpenCodeProvider) Restore(s session.Session) (session.Session, error) { return s, nil }
func (stubOpenCodeProvider) NewArgv(prompt string) []string {
	if prompt == "" {
		return []string{"opencode"}
	}
	return []string{"opencode", "--prompt=" + prompt}
}

// newBrowseTestModelWithProviders is newBrowseTestModel's body (see
// browse_test.go), factored out to take an explicit providers map.
func newBrowseTestModelWithProviders(t *testing.T, providers map[string]session.Provider) (Model, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	findRunning := func(session.Session) (int, bool) { return 0, false }
	m := New(nil, providers, findRunning, root)
	return m, root
}

func TestSortedProviderNamesIsAlphabetical(t *testing.T) {
	providers := map[string]session.Provider{
		"opencode":    stubOpenCodeProvider{},
		"claude-code": stubProvider{},
	}
	got := sortedProviderNames(providers)
	want := []string{"claude-code", "opencode"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestToolPickEnterWithEmptyProviderMapDoesNothing(t *testing.T) {
	m, _ := newBrowseTestModelWithProviders(t, map[string]session.Provider{})
	updatedModel, _ := m.beginToolPick(toolPickPlain)
	m = updatedModel.(Model)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd != nil {
		t.Fatalf("expected no command, got %v", cmd)
	}
	if m.PendingResume() != nil {
		t.Fatalf("expected no pending resume")
	}
}

func TestCancellingToolPickDoesNotLeakIntoNextAttempt(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick the handover file -> modeToolPick
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc}) // cancel
	m = updated.(Model)

	// Start a completely fresh plain new-session attempt.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.toolPickKind != toolPickPlain {
		t.Fatalf("expected a fresh toolPickPlain attempt, got %v", m.toolPickKind)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code
	m = updated.(Model)
	plan := m.PendingResume()
	if plan == nil || len(plan.Argv) != 1 || plan.Argv[0] != "claude" {
		t.Fatalf("expected a plain claude launch with no leftover prompt, got %+v", plan)
	}
}
