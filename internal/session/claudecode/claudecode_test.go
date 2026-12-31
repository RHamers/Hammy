package claudecode

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/RHamers/claudenator/internal/session"
	"github.com/RHamers/claudenator/internal/trash"
)

func TestResumeArgvPlainResume(t *testing.T) {
	p := New("", trash.Store{})
	got := p.ResumeArgv(session.Session{ID: "abc"}, false, "")
	want := []string{"claude", "--resume", "abc"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ResumeArgv(fork=false) = %v, want %v", got, want)
	}
}

func TestResumeArgvForkAppendsForkSessionFlag(t *testing.T) {
	p := New("", trash.Store{})
	got := p.ResumeArgv(session.Session{ID: "abc"}, true, "")
	want := []string{"claude", "--resume", "abc", "--fork-session"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ResumeArgv(fork=true) = %v, want %v", got, want)
	}
}

func TestResumeArgvForkWithNameAppendsNameFlag(t *testing.T) {
	p := New("", trash.Store{})
	got := p.ResumeArgv(session.Session{ID: "abc"}, true, "my-fork")
	want := []string{"claude", "--resume", "abc", "--fork-session", "--name", "my-fork"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ResumeArgv(fork=true, name set) = %v, want %v", got, want)
	}
}

func TestResumeArgvForkWithEmptyNameOmitsNameFlag(t *testing.T) {
	p := New("", trash.Store{})
	got := p.ResumeArgv(session.Session{ID: "abc"}, true, "")
	want := []string{"claude", "--resume", "abc", "--fork-session"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ResumeArgv(fork=true, name empty) = %v, want %v", got, want)
	}
}

func TestResumeArgvPlainResumeIgnoresName(t *testing.T) {
	p := New("", trash.Store{})
	got := p.ResumeArgv(session.Session{ID: "abc"}, false, "should-be-ignored")
	want := []string{"claude", "--resume", "abc"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ResumeArgv(fork=false, name set) = %v, want %v", got, want)
	}
}

func TestListParsesHappyPath(t *testing.T) {
	p := New("testdata/happy", trash.Store{Dir: t.TempDir()})
	sessions, err := p.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}
	s := sessions[0]
	if s.ID != "11111111-1111-1111-1111-111111111111" {
		t.Errorf("ID = %q", s.ID)
	}
	if s.Dir != "/home/user/proj" {
		t.Errorf("Dir = %q", s.Dir)
	}
	if s.Branch != "main" {
		t.Errorf("Branch = %q", s.Branch)
	}
	if s.LastMessage != "now add tests for it" {
		t.Errorf("LastMessage = %q", s.LastMessage)
	}
	if s.FirstMessage != "refactor the auth middleware" {
		t.Errorf("FirstMessage = %q", s.FirstMessage)
	}
	if s.Provider != ProviderName {
		t.Errorf("Provider = %q", s.Provider)
	}
}

func TestListParsesCustomTitleAsNameIgnoringAITitle(t *testing.T) {
	p := New("testdata/custom-title", trash.Store{Dir: t.TempDir()})
	sessions, err := p.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}
	if sessions[0].Name != "auth-refactor" {
		t.Errorf("Name = %q, want the custom-title value, not the ai-title", sessions[0].Name)
	}
}

func TestListSkipsSessionWithNoCWD(t *testing.T) {
	p := New("testdata/missing-cwd", trash.Store{Dir: t.TempDir()})
	sessions, err := p.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("expected 0 sessions, got %d", len(sessions))
	}
}

func TestListToleratesCorruptLastLine(t *testing.T) {
	p := New("testdata/corrupt-last-line", trash.Store{Dir: t.TempDir()})
	sessions, err := p.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session despite corrupt last line, got %d", len(sessions))
	}
	if sessions[0].LastMessage != "last good message" {
		t.Errorf("LastMessage = %q, want last good line before the corrupt one", sessions[0].LastMessage)
	}
}

func TestListSkipsEmptyFile(t *testing.T) {
	p := New("testdata/empty", trash.Store{Dir: t.TempDir()})
	sessions, err := p.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("expected 0 sessions for empty file, got %d", len(sessions))
	}
}

func TestListIgnoresNonJSONLSiblings(t *testing.T) {
	p := New("testdata/with-nonjsonl-sibling", trash.Store{Dir: t.TempDir()})
	sessions, err := p.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}
}

func TestListSkipsMetaAndCommandMarkupLines(t *testing.T) {
	p := New("testdata/skip-meta-lines", trash.Store{Dir: t.TempDir()})
	sessions, err := p.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}
	if sessions[0].LastMessage != "please refactor this function" {
		t.Errorf("LastMessage = %q, want the earlier normal human message", sessions[0].LastMessage)
	}
}

func TestDeleteMovesFileToTrash(t *testing.T) {
	root := t.TempDir()
	projDir := filepath.Join(root, "-home-user-proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	srcPath := filepath.Join(projDir, "66666666-6666-6666-6666-666666666666.jsonl")
	if err := os.WriteFile(srcPath, []byte(`{"type":"system","cwd":"/home/user/proj","sessionId":"66666666-6666-6666-6666-666666666666","timestamp":"2026-10-01T10:00:00Z"}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	trashDir := t.TempDir()
	p := New(root, trash.Store{Dir: trashDir})
	sessions, err := p.List()
	if err != nil || len(sessions) != 1 {
		t.Fatalf("List: %v, %d sessions", err, len(sessions))
	}

	if err := p.Delete(sessions[0]); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(srcPath); !os.IsNotExist(err) {
		t.Fatalf("expected original file gone, stat err = %v", err)
	}
	if _, err := os.Stat(trash.TrashPath(trashDir, sessions[0].ID)); err != nil {
		t.Fatalf("expected file in trash: %v", err)
	}
}

func TestRestoreReturnsSessionUnchangedAfterRestoringFile(t *testing.T) {
	root := t.TempDir()
	projDir := filepath.Join(root, "-home-user-proj")
	os.MkdirAll(projDir, 0o755)
	srcPath := filepath.Join(projDir, "88888888-8888-8888-8888-888888888888.jsonl")
	os.WriteFile(srcPath, []byte(`{"type":"system","cwd":"/home/user/proj","sessionId":"88888888-8888-8888-8888-888888888888","timestamp":"2026-10-01T10:00:00Z"}`), 0o644)

	trashDir := t.TempDir()
	p := New(root, trash.Store{Dir: trashDir})
	sessions, _ := p.List()
	orig := sessions[0]

	if err := p.Delete(orig); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	restored, err := p.Restore(orig)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if !reflect.DeepEqual(restored, orig) {
		t.Fatalf("Restore = %+v, want unchanged %+v", restored, orig)
	}
	if _, err := os.Stat(srcPath); err != nil {
		t.Fatalf("expected file restored to original path: %v", err)
	}
}

func TestPruneForwardsToTrashStore(t *testing.T) {
	trashDir := t.TempDir()
	p := New("", trash.Store{Dir: trashDir})
	sess := session.Session{ID: "old", FilePath: filepath.Join(t.TempDir(), "old.jsonl")}
	os.WriteFile(sess.FilePath, []byte("{}"), 0o644)
	if err := p.Trash.Move(sess); err != nil {
		t.Fatalf("Move: %v", err)
	}

	future := time.Now().Add(31 * 24 * time.Hour)
	if err := p.Prune(30*24*time.Hour, future); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := os.Stat(trash.TrashPath(trashDir, "old")); !os.IsNotExist(err) {
		t.Fatalf("expected pruned file gone")
	}
}

func TestNewArgvWithNoPromptLaunchesPlainClaude(t *testing.T) {
	p := New("", trash.Store{})
	got := p.NewArgv("")
	want := []string{"claude"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNewArgvWithPromptSeedsItGuarded(t *testing.T) {
	p := New("", trash.Store{})
	got := p.NewArgv("hey continue")
	want := []string{"claude", "--", "hey continue "}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
