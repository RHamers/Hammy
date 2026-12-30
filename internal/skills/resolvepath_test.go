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

// runResolvePathFull runs resolve-path.sh in dir with exactly the given
// environment (PATH is added automatically), and returns trimmed stdout.
func runResolvePathFull(t *testing.T, dir string, env []string) string {
	t.Helper()
	cmd := exec.Command("bash", scriptPath)
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, env...)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("resolve-path.sh failed: %v, stderr: %s", err, ee.Stderr)
		}
		t.Fatalf("resolve-path.sh failed: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// writeSessionJSON writes a fake ~/.claude/sessions/<pid>.json under a
// fake $HOME in home, for resolve-path.sh to read.
func writeSessionJSON(t *testing.T, home, pid, body string) {
	t.Helper()
	dir := filepath.Join(home, ".claude", "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, pid+".json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runResolvePath runs resolve-path.sh in dir with the given session id set,
// fails the test on a non-zero exit, and returns the trimmed stdout path.
func runResolvePath(t *testing.T, dir, sessionID string) string {
	t.Helper()
	return runResolvePathFull(t, dir, []string{"CLAUDE_CODE_SESSION_ID=" + sessionID})
}

func TestResolvePathUsesNameSlugWhenSessionWasRenamed(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"name":"handover-picker-test","nameSource":"user","startedAt":1798644074590}`)
	out := runResolvePathFull(t, dir, []string{
		"HOME=" + home,
		"CLAUDE_PID=4242",
		"CLAUDE_CODE_SESSION_ID=sess1",
	})
	if !strings.HasPrefix(out, ".claudenator/handovers/handover-picker-test-") || !strings.HasSuffix(out, ".md") {
		t.Fatalf("got %q", out)
	}
	if strings.Contains(out, "sess1") {
		t.Fatalf("expected session id not to appear in renamed-session filename, got %q", out)
	}
}

func TestResolvePathIsStableAcrossRepeatedCallsSameSession(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"name":"handover-picker-test","nameSource":"user","startedAt":1798644074590}`)
	env := []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"}
	out1 := runResolvePathFull(t, dir, env)
	out2 := runResolvePathFull(t, dir, env)
	if out1 != out2 {
		t.Fatalf("expected same filename on repeated calls, got %q then %q", out1, out2)
	}
}

func TestResolvePathFallsBackToIdWhenNameSourceIsNotUser(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"name":"Some Default Title","nameSource":"default","startedAt":1798644074590}`)
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
}

func TestResolvePathFallsBackToIdWhenSessionJSONMissing(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir() // no .claude/sessions/4242.json written
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
}

func TestResolvePathFallsBackToIdWhenNameSlugifiesToNothing(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"name":"!!!","nameSource":"user","startedAt":1798644074590}`)
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
}

func TestResolvePathFallsBackToIdWhenNameMissing(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"nameSource":"user","startedAt":1798644074590}`)
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
}

func TestResolvePathFallsBackToIdWhenStartedAtMissing(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"name":"handover-picker-test","nameSource":"user"}`)
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
}

func TestResolvePathFallsBackToIdWhenSessionJSONHasNoHandoverFields(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"pid":4242,"cwd":"/home/user/project"}`)
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
}

func TestResolvePathToleratesPrettyPrintedJSON(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", "{\n  \"name\": \"handover-picker-test\",\n  \"nameSource\": \"user\",\n  \"startedAt\": 1798644074590\n}\n")
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if !strings.HasPrefix(out, ".claudenator/handovers/handover-picker-test-") {
		t.Fatalf("got %q", out)
	}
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

func TestResolvePathPreservesExcludeFileWithNoTrailingNewline(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	excludePath := filepath.Join(dir, ".git", "info", "exclude")
	if err := os.WriteFile(excludePath, []byte("secret.env"), 0o644); err != nil {
		t.Fatal(err)
	}
	runResolvePath(t, dir, "sess1")
	excludeContent, err := os.ReadFile(excludePath)
	if err != nil {
		t.Fatal(err)
	}
	want := "secret.env\n.claudenator/\n"
	if string(excludeContent) != want {
		t.Fatalf("expected %q, got %q", want, excludeContent)
	}
}

func TestResolvePathSucceedsWhenGitInfoDirMissing(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	if err := os.RemoveAll(filepath.Join(dir, ".git", "info")); err != nil {
		t.Fatal(err)
	}
	out := runResolvePath(t, dir, "sess1")
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
	excludeContent, err := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("expected exclude file to be created: %v", err)
	}
	if strings.TrimSpace(string(excludeContent)) != ".claudenator/" {
		t.Fatalf("expected exclude entry, got %q", excludeContent)
	}
}

func TestResolvePathUsesRepoRootEvenFromSubdirectory(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	sub := filepath.Join(dir, "sub", "nested")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	out := runResolvePath(t, sub, "sess1")
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
	if info, err := os.Stat(filepath.Join(dir, ".claudenator", "handovers")); err != nil || !info.IsDir() {
		t.Fatalf("expected handovers dir at repo root, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(sub, ".claudenator")); err == nil {
		t.Fatal("did not expect .claudenator inside the subdirectory")
	}
	excludeContent, err := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(excludeContent), ".claudenator/") {
		t.Fatal("expected exclude entry at repo root")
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
