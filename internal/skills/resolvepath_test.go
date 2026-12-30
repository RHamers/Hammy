package skills_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// scriptPath points at the source resolve-path.sh directly, since this
// test lives in the same module as the embedded file.
var scriptPath = func() string {
	abs, err := filepath.Abs(filepath.Join("handover", "resolve-path.sh"))
	if err != nil {
		panic(err)
	}
	return abs
}()

// runResolvePath runs resolve-path.sh in dir with the given session id set,
// fails the test on a non-zero exit, and returns the trimmed stdout path.
func runResolvePath(t *testing.T, dir, sessionID string) string {
	t.Helper()
	cmd := exec.Command("bash", scriptPath)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"CLAUDE_CODE_SESSION_ID=" + sessionID,
	}
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("resolve-path.sh failed: %v, stderr: %s", err, ee.Stderr)
		}
		t.Fatalf("resolve-path.sh failed: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// runGit runs a git command in dir, failing the test on error.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func TestResolvePathFailsLoudlyWithoutSessionID(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("bash", scriptPath)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")} // no CLAUDE_CODE_SESSION_ID
	if err := cmd.Run(); err == nil {
		t.Fatal("expected non-zero exit when session id is unset")
	}
}

func TestResolvePathSkipsExcludeOutsideGitRepo(t *testing.T) {
	dir := t.TempDir() // no git init
	out := runResolvePath(t, dir, "sess1")
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
	if info, err := os.Stat(filepath.Join(dir, ".claudenator", "handovers")); err != nil || !info.IsDir() {
		t.Fatalf("expected .claudenator/handovers to exist, err=%v", err)
	}
}

func TestResolvePathAddsExcludeEntryIdempotently(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	runResolvePath(t, dir, "sess1")
	runResolvePath(t, dir, "sess1") // run twice
	excludeContent, _ := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
	if strings.Count(string(excludeContent), ".claudenator/") != 1 {
		t.Fatalf("expected exactly one exclude entry, got: %q", excludeContent)
	}
}

func TestResolvePathPathIsUniquePerSessionID(t *testing.T) {
	dir := t.TempDir()
	outA := runResolvePath(t, dir, "sessA")
	outB := runResolvePath(t, dir, "sessB")
	if outA == outB {
		t.Fatalf("expected distinct paths per session, got %q for both", outA)
	}
}

func TestResolvePathWorksFromInsideAWorktree(t *testing.T) {
	main := t.TempDir()
	runGit(t, main, "init")
	runGit(t, main, "commit", "--allow-empty", "-m", "init")
	wt := t.TempDir()
	// t.TempDir() creates the directory already; `git worktree add` wants
	// to create its own target, so point it at a not-yet-existing child.
	wt = filepath.Join(wt, "wt")
	runGit(t, main, "worktree", "add", wt, "-b", "wt-branch")
	runResolvePath(t, wt, "sess1")
	excludeContent, _ := os.ReadFile(filepath.Join(main, ".git", "info", "exclude"))
	if !strings.Contains(string(excludeContent), ".claudenator/") {
		t.Fatal("expected exclude entry in the main repo's shared info/exclude")
	}
}
