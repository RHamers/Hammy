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
	writeSessionJSON(t, home, "4242", `{"sessionId":"sess1","name":"handover-picker-test","nameSource":"user","startedAt":1798644074590}`)
	out := runResolvePathFull(t, dir, []string{
		"HOME=" + home,
		"CLAUDE_PID=4242",
		"CLAUDE_CODE_SESSION_ID=sess1",
	})
	want := ".claudenator/handovers/handover-picker-test-2026_12_30_15_21_14.md"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestResolvePathIsStableAcrossRepeatedCallsSameSession(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"sessionId":"sess1","name":"handover-picker-test","nameSource":"user","startedAt":1798644074590}`)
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
	writeSessionJSON(t, home, "4242", "{\n  \"sessionId\": \"sess1\",\n  \"name\": \"handover-picker-test\",\n  \"nameSource\": \"user\",\n  \"startedAt\": 1798644074590\n}\n")
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if !strings.HasPrefix(out, ".claudenator/handovers/handover-picker-test-") {
		t.Fatalf("got %q", out)
	}
}

func TestResolvePathFallsBackToIdWhenSessionJSONBelongsToAnotherSession(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", `{"sessionId":"some-other-session","name":"handover-picker-test","nameSource":"user","startedAt":1798644074590}`)
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if out != ".claudenator/handovers/sess1.md" {
		t.Fatalf("got %q", out)
	}
}

// The session id matches in every case here, so each fallback is caused by
// the field under test rather than by the session id check.
func TestResolvePathFallsBackToIdForOwnSessionWithUnusableFields(t *testing.T) {
	tests := map[string]string{
		"name source not user": `{"sessionId":"sess1","name":"Some Default Title","nameSource":"default","startedAt":1798644074590}`,
		"empty slug":           `{"sessionId":"sess1","name":"!!!","nameSource":"user","startedAt":1798644074590}`,
		"name missing":         `{"sessionId":"sess1","nameSource":"user","startedAt":1798644074590}`,
		"startedAt missing":    `{"sessionId":"sess1","name":"handover-picker-test","nameSource":"user"}`,
		"only session id":      `{"sessionId":"sess1","pid":4242}`,
	}
	for label, body := range tests {
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			home := t.TempDir()
			writeSessionJSON(t, home, "4242", body)
			out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
			if out != ".claudenator/handovers/sess1.md" {
				t.Fatalf("got %q", out)
			}
		})
	}
}

func TestResolvePathSlugifiesAwkwardNames(t *testing.T) {
	tests := []struct {
		label, jsonName, wantSlug string
	}{
		{"long name is truncated", strings.Repeat("a", 300), strings.Repeat("a", 60)},
		{"truncation leaves no trailing dash", strings.Repeat("a", 59) + " " + strings.Repeat("b", 200), strings.Repeat("a", 59)},
		{"escaped quotes", `fix \"login\" bug`, "fix-login-bug"},
		{"leading escaped quote", `\"login\" bug`, "login-bug"},
		{"non-ASCII", "Überprüfung café", "berpr-fung-caf"},
	}
	for _, tt := range tests {
		// An unavailable locale makes the tools fall back to C, so the
		// UTF-8 case is only a stronger check where C.UTF-8 exists.
		for _, locale := range []string{"C", "C.UTF-8", "en_US.UTF-8"} {
			t.Run(tt.label+"/"+locale, func(t *testing.T) {
				dir := t.TempDir()
				home := t.TempDir()
				writeSessionJSON(t, home, "4242", `{"sessionId":"sess1","name":"`+tt.jsonName+`","nameSource":"user","startedAt":1798644074590}`)
				out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1", "LC_ALL=" + locale})
				want := ".claudenator/handovers/" + tt.wantSlug + "-2026_12_30_15_21_14.md"
				if out != want {
					t.Fatalf("got %q, want %q", out, want)
				}
				if err := os.WriteFile(filepath.Join(dir, out), nil, 0o644); err != nil {
					t.Fatalf("resolved path is not writable: %v", err)
				}
			})
		}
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
