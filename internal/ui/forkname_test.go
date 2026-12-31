package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RHamers/claudenator/internal/session"
)

func typeString(m Model, s string) Model {
	for _, r := range s {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	return m
}

func TestFKeyOpensForkNameModalWithoutForkingYet(t *testing.T) {
	m := newResumeTestModel(t, func(session.Session) (int, bool) { return 0, false })

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)

	if m.mode != modeForkName {
		t.Fatalf("expected modeForkName, got %v", m.mode)
	}
	if m.PendingResume() != nil {
		t.Fatalf("expected no pending resume before a name is submitted")
	}
	if cmd != nil {
		t.Fatalf("expected no quit command when opening the modal")
	}
}

func TestForkNameEmptySubmitShowsErrorAndStaysOpen(t *testing.T) {
	m := newResumeTestModel(t, func(session.Session) (int, bool) { return 0, false })
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if m.mode != modeForkName {
		t.Fatalf("expected to stay in modeForkName, got %v", m.mode)
	}
	if m.forkNameErr == "" {
		t.Fatalf("expected a non-empty error")
	}
	if m.PendingResume() != nil || cmd != nil {
		t.Fatalf("expected no pending resume and no quit on empty submit")
	}
}

func TestForkNameWhitespaceOnlySubmitIsTreatedAsEmpty(t *testing.T) {
	m := newResumeTestModel(t, func(session.Session) (int, bool) { return 0, false })
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)
	m = typeString(m, "   ")

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if m.forkNameErr == "" {
		t.Fatalf("expected whitespace-only input to be rejected")
	}
	if m.PendingResume() != nil || cmd != nil {
		t.Fatalf("expected no pending resume and no quit")
	}
}

func TestForkNameValidSubmitSetsPendingResumeWithNameFlag(t *testing.T) {
	m := newResumeTestModel(t, func(session.Session) (int, bool) { return 0, false })
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)
	m = typeString(m, "my-fork")

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	plan := m.PendingResume()
	if plan == nil {
		t.Fatalf("expected a pending resume plan")
	}
	if cmd == nil {
		t.Fatalf("expected tea.Quit command")
	}
	joined := strings.Join(plan.Argv, " ")
	if !strings.Contains(joined, "--name my-fork") {
		t.Fatalf("expected argv to contain --name my-fork, got %v", plan.Argv)
	}
}

func TestForkNameSkipsConflictDialogEvenWhenSessionRunning(t *testing.T) {
	m := newResumeTestModel(t, func(session.Session) (int, bool) { return 555, true })
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)
	m = typeString(m, "my-fork")

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if m.confirm != nil {
		t.Fatalf("expected no confirm dialog when forking, got %v", m.confirm)
	}
	if m.PendingResume() == nil || cmd == nil {
		t.Fatalf("expected pending resume and quit")
	}
}

func TestForkNameEscCancelsAndClearsState(t *testing.T) {
	m := newResumeTestModel(t, func(session.Session) (int, bool) { return 0, false })
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)
	m = typeString(m, "partial")

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)

	if m.mode != modeNormal {
		t.Fatalf("expected modeNormal after esc, got %v", m.mode)
	}
	if m.PendingResume() != nil || cmd != nil {
		t.Fatalf("expected no pending resume and no quit after cancel")
	}

	// Reopening must not see the previous attempt's leftovers.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)
	if m.forkNameInput.Value() != "" {
		t.Fatalf("expected a blank input on reopen, got %q", m.forkNameInput.Value())
	}
	if m.forkNameErr != "" {
		t.Fatalf("expected no leftover error on reopen, got %q", m.forkNameErr)
	}
}

func TestForkNameMissingDirShowsErrorNotQuit(t *testing.T) {
	missing := "/this/path/does/not/exist/claudenator-test"
	sessions := []session.Session{{ID: "abc", Provider: "stub", Dir: missing}}
	providers := map[string]session.Provider{"stub": stubProvider{}}
	m := New(sessions, providers, func(session.Session) (int, bool) { return 0, false }, "/tmp")

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)
	m = typeString(m, "my-fork")

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if m.err == "" {
		t.Fatalf("expected inline error for missing directory")
	}
	if m.mode != modeNormal {
		t.Fatalf("expected to fall back to modeNormal, got %v", m.mode)
	}
	if cmd != nil {
		t.Fatalf("expected no quit command when directory is missing")
	}
}

type noForkStubProvider struct{}

func (noForkStubProvider) List() ([]session.Session, error) { return nil, nil }
func (noForkStubProvider) ResumeArgv(s session.Session, fork bool, name string) []string {
	if fork {
		return nil
	}
	return []string{"opencode", "--session", s.ID}
}
func (noForkStubProvider) Delete(s session.Session) error                     { return nil }
func (noForkStubProvider) Restore(s session.Session) (session.Session, error) { return s, nil }
func (noForkStubProvider) NewArgv(prompt string) []string                     { return []string{"claude"} }

func TestForkWithUnsupportedProviderShowsErrorNotQuit(t *testing.T) {
	dir := t.TempDir()
	sessions := []session.Session{{ID: "ses_1", Provider: "noforktool", Dir: dir}}
	providers := map[string]session.Provider{"noforktool": noForkStubProvider{}}
	findRunning := func(session.Session) (int, bool) { return 0, false }
	m := New(sessions, providers, findRunning, dir)

	m = pressRune(m, 'F')
	m = pressRunes(m, "my-fork")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if m.err == "" {
		t.Fatalf("expected an inline error for a provider that doesn't support forking")
	}
	if cmd != nil {
		t.Fatalf("expected no quit command when fork is unsupported")
	}
}

func TestFKeyOnEmptyListDoesNothing(t *testing.T) {
	providers := map[string]session.Provider{}
	findRunning := func(session.Session) (int, bool) { return 0, false }
	m := New(nil, providers, findRunning, "/tmp")

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)

	if m.mode != modeNormal {
		t.Fatalf("expected to stay in modeNormal with nothing selected, got %v", m.mode)
	}
	if cmd != nil {
		t.Fatalf("expected no command")
	}
}
