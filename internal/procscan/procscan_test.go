package procscan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/RHamers/claudenator/internal/session"
)

type fakeProvider struct{ flag string }

func (f fakeProvider) List() ([]session.Session, error) { return nil, nil }
func (f fakeProvider) ResumeArgv(s session.Session, fork bool, name string) []string {
	return []string{"bin", f.flag, s.ID}
}
func (f fakeProvider) Delete(s session.Session) error                     { return nil }
func (f fakeProvider) Restore(s session.Session) (session.Session, error) { return s, nil }
func (f fakeProvider) NewArgv(prompt string) []string                     { return []string{"claude"} }

func writeCmdline(t *testing.T, procRoot, pid string, argv []string) {
	t.Helper()
	dir := filepath.Join(procRoot, pid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	content := ""
	for _, a := range argv {
		content += a + "\x00"
	}
	if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(content), 0o644); err != nil {
		t.Fatalf("write cmdline: %v", err)
	}
}

func TestFindRunningSessionFoundWithResumeFlag(t *testing.T) {
	root := t.TempDir()
	writeCmdline(t, root, "123", []string{"claude", "--resume", "abc-123"})
	writeCmdline(t, root, "456", []string{"some-other-process"})

	pid, found := FindRunningSession(root, fakeProvider{flag: "--resume"}, session.Session{ID: "abc-123"})
	if !found || pid != 123 {
		t.Fatalf("expected pid=123 found=true, got pid=%d found=%v", pid, found)
	}
}

func TestFindRunningSessionFoundWithSessionFlag(t *testing.T) {
	root := t.TempDir()
	writeCmdline(t, root, "789", []string{"opencode", "--session", "ses_abc"})

	pid, found := FindRunningSession(root, fakeProvider{flag: "--session"}, session.Session{ID: "ses_abc"})
	if !found || pid != 789 {
		t.Fatalf("expected pid=789 found=true, got pid=%d found=%v", pid, found)
	}
}

func TestFindRunningSessionFlagsDoNotCrossMatch(t *testing.T) {
	root := t.TempDir()
	// Running process is a Claude Code resume, but we're checking for an
	// OpenCode-shaped match against the same ID — must not match.
	writeCmdline(t, root, "123", []string{"claude", "--resume", "shared-id"})

	_, found := FindRunningSession(root, fakeProvider{flag: "--session"}, session.Session{ID: "shared-id"})
	if found {
		t.Fatalf("expected no match: process has --resume, provider expects --session")
	}
}

func TestFindRunningSessionNotFound(t *testing.T) {
	root := t.TempDir()
	writeCmdline(t, root, "456", []string{"some-other-process"})

	_, found := FindRunningSession(root, fakeProvider{flag: "--resume"}, session.Session{ID: "abc-123"})
	if found {
		t.Fatalf("expected found=false")
	}
}

func TestFindRunningSessionEmptyProcRoot(t *testing.T) {
	root := t.TempDir()
	_, found := FindRunningSession(root, fakeProvider{flag: "--resume"}, session.Session{ID: "abc-123"})
	if found {
		t.Fatalf("expected found=false on empty procfs")
	}
}
