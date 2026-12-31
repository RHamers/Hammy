package resume

import (
	"reflect"
	"testing"

	"github.com/RHamers/claudenator/internal/session"
)

type fakeProvider struct{}

func (fakeProvider) List() ([]session.Session, error) { return nil, nil }
func (fakeProvider) ResumeArgv(s session.Session, fork bool, name string) []string {
	argv := []string{"claude", "--resume", s.ID}
	if fork {
		argv = append(argv, "--fork-session")
		if name != "" {
			argv = append(argv, "--name", name)
		}
	}
	return argv
}
func (fakeProvider) Delete(s session.Session) error                     { return nil }
func (fakeProvider) Restore(s session.Session) (session.Session, error) { return s, nil }
func (fakeProvider) NewArgv(prompt string) []string                     { return []string{"claude"} }

func TestPrepareNoConflict(t *testing.T) {
	s := session.Session{ID: "abc", Dir: t.TempDir()}
	findRunning := func(session.Session) (int, bool) { return 0, false }

	plan, err := Prepare(s, fakeProvider{}, findRunning, false, "")
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if plan.ConflictPID != 0 {
		t.Errorf("ConflictPID = %d, want 0", plan.ConflictPID)
	}
	wantArgv := []string{"claude", "--resume", "abc"}
	if len(plan.Argv) != len(wantArgv) {
		t.Fatalf("Argv = %v", plan.Argv)
	}
	for i := range wantArgv {
		if plan.Argv[i] != wantArgv[i] {
			t.Fatalf("Argv = %v, want %v", plan.Argv, wantArgv)
		}
	}
}

func TestPrepareConflict(t *testing.T) {
	s := session.Session{ID: "abc", Dir: t.TempDir()}
	findRunning := func(s session.Session) (int, bool) {
		if s.ID == "abc" {
			return 999, true
		}
		return 0, false
	}

	plan, err := Prepare(s, fakeProvider{}, findRunning, false, "")
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if plan.ConflictPID != 999 {
		t.Errorf("ConflictPID = %d, want 999", plan.ConflictPID)
	}
}

func TestPrepareMissingDirReturnsError(t *testing.T) {
	s := session.Session{ID: "abc", Dir: "/this/path/does/not/exist/claudenator-test"}
	findRunning := func(session.Session) (int, bool) { return 0, false }

	_, err := Prepare(s, fakeProvider{}, findRunning, false, "")
	if err == nil {
		t.Fatalf("expected error for missing directory")
	}
}

func TestPrepareForkSkipsConflictCheck(t *testing.T) {
	s := session.Session{ID: "abc", Dir: t.TempDir()}
	findRunning := func(s session.Session) (int, bool) {
		if s.ID == "abc" {
			return 999, true // would be a conflict for plain resume
		}
		return 0, false
	}

	plan, err := Prepare(s, fakeProvider{}, findRunning, true, "")
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if plan.ConflictPID != 0 {
		t.Errorf("ConflictPID = %d, want 0 (fork should never conflict)", plan.ConflictPID)
	}
}

func TestPrepareForkBuildsForkArgv(t *testing.T) {
	s := session.Session{ID: "abc", Dir: t.TempDir()}
	findRunning := func(session.Session) (int, bool) { return 0, false }

	plan, err := Prepare(s, fakeProvider{}, findRunning, true, "")
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	want := []string{"claude", "--resume", "abc", "--fork-session"}
	if !reflect.DeepEqual(plan.Argv, want) {
		t.Fatalf("Argv = %v, want %v", plan.Argv, want)
	}
}

func TestPrepareForkPassesNameToProvider(t *testing.T) {
	s := session.Session{ID: "abc", Dir: t.TempDir()}
	findRunning := func(session.Session) (int, bool) { return 0, false }

	plan, err := Prepare(s, fakeProvider{}, findRunning, true, "my-fork")
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	want := []string{"claude", "--resume", "abc", "--fork-session", "--name", "my-fork"}
	if !reflect.DeepEqual(plan.Argv, want) {
		t.Fatalf("Argv = %v, want %v", plan.Argv, want)
	}
}

type noForkProvider struct{}

func (noForkProvider) List() ([]session.Session, error) { return nil, nil }
func (noForkProvider) ResumeArgv(s session.Session, fork bool, name string) []string {
	if fork {
		return nil
	}
	return []string{"bin", "--resume", s.ID}
}
func (noForkProvider) Delete(s session.Session) error                     { return nil }
func (noForkProvider) Restore(s session.Session) (session.Session, error) { return s, nil }
func (noForkProvider) NewArgv(prompt string) []string                     { return []string{"claude"} }

func TestPrepareForkReturnsErrorWhenProviderDoesNotSupportFork(t *testing.T) {
	s := session.Session{ID: "abc", Dir: t.TempDir()}
	findRunning := func(session.Session) (int, bool) { return 0, false }

	_, err := Prepare(s, noForkProvider{}, findRunning, true, "")
	if err == nil {
		t.Fatalf("expected an error when ResumeArgv returns no argv for fork")
	}
}
