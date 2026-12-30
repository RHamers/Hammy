# Handover filename uses session name + start time Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When the user has renamed the Claude Code session (via `/rename`), name the handover file after that name and the session's start time instead of the raw session id, so claudenator's `H` picker (which lists raw filenames) is readable; unrenamed sessions keep today's `<session-id>.md` behavior exactly.

**Architecture:** Extend `internal/skills/handover/resolve-path.sh` to read `$CLAUDE_PID`, look up Claude Code's own session-state file at `$HOME/.claude/sessions/$CLAUDE_PID.json`, and — only when that file's `nameSource` field is `"user"` — slugify its `name` field and append its `startedAt` field (epoch milliseconds) formatted as `YYYYMMDDTHHMMSSZ`. The basename becomes `<slug>-<timestamp>`. Any missing file, missing/empty field, or `nameSource` other than `"user"` falls back silently to the current `<session-id>` basename. Parsing stays grep/sed only (no `jq`, no `python3`), tolerant of optional whitespace after `:`, since this script ships embedded in the `claudenator` binary and runs on machines whose toolchain we don't control. No Go code changes — only the two embedded skill files (`resolve-path.sh`, `SKILL.md`) and their test.

**Tech Stack:** bash (portable across GNU and BSD `date`), the existing Go test harness in `internal/skills/resolvepath_test.go` that shells out to the real script.

**Spec:** no separate design doc — this plan implements the brainstorming exchange earlier in this session. Recap of what was decided there:
- Session name is only available via the internal, undocumented `$HOME/.claude/sessions/<pid>.json`; there is no public env var.
- Only trust the name when `nameSource == "user"` (an actual rename), never the default auto-generated title.
- Filename = `<slug-of-name>-<startedAt formatted as YYYYMMDDTHHMMSSZ>.md`, chosen (over a plain slug, or slug+short-id) so the user can tell *when* a renamed session happened, and so collisions between same-named sessions are practically avoided without bolting an id fragment onto an otherwise-readable name.
- Use `startedAt` (session start), not "now" (handover write time), so re-running the skill within one session (e.g. regenerating a handover) produces the *same* filename and overwrites in place, matching today's one-file-per-session invariant.

## Global Constraints

- No new external dependency: grep, sed, tr, date, git, bash only — matches `resolve-path.sh` today.
- Must work with both GNU `date -d @SEC` (Linux) and BSD `date -r SEC` (macOS) — CI builds release binaries for both (`release-binaries (linux, amd64)`, `release-binaries (darwin, arm64)`).
- All existing tests in `internal/skills/resolvepath_test.go` must keep passing unchanged — they exercise the fallback path (no `CLAUDE_PID` set), which must remain byte-identical to today's output.
- `go build ./...`, `go vet ./...`, `go test -count=1 ./...` must pass.

## Review Focus

- Session JSON file missing or unreadable (no `CLAUDE_PID`, file doesn't exist, older Claude Code without the naming feature) → falls back to plain `<session-id>.md`, unchanged from today.
- `nameSource` present but not `"user"` (default/auto-generated session title) → must NOT use the name; falls back to id.
- `name` or `startedAt` missing entirely → falls back to id rather than emitting a garbled or half-built filename. JSON formatted with spaces after `:` (pretty-printed instead of compact) is still parsed correctly, not treated as "missing."
- A name that slugifies to nothing (e.g. all punctuation/emoji) → falls back to id rather than producing an empty or malformed basename.
- Running the script twice in the same session with no rename in between (e.g. regenerating a handover, as happened earlier this session) → identical filename both times, so the file is overwritten in place rather than duplicated.

---

### Task 1: Name-aware filename in `resolve-path.sh`

**Files:**
- Modify: `internal/skills/handover/resolve-path.sh`
- Modify: `internal/skills/handover/SKILL.md` (one line noting the filename may be name-based)
- Test: `internal/skills/resolvepath_test.go`

**Interfaces:**
- Consumes: nothing from other tasks (this plan has one task).
- Produces: `resolve-path.sh`'s stdout contract is unchanged in shape — always `.claudenator/handovers/<basename>.md` — only `<basename>` gains a second possible form. `internal/skills/install.go`'s `Install` function (already embeds both files via `go:embed`) needs no change.

- [ ] **Step 1: Add a full-environment test helper and write the failing tests**

In `internal/skills/resolvepath_test.go`, add:

```go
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
```

Rewrite the existing `runResolvePath` to call `runResolvePathFull`:

```go
func runResolvePath(t *testing.T, dir, sessionID string) string {
	t.Helper()
	return runResolvePathFull(t, dir, []string{"CLAUDE_CODE_SESSION_ID=" + sessionID})
}
```

Then add these test functions (use `dir := t.TempDir()`, `home := t.TempDir()` for each; `startedAt` `1798644074590` corresponds to `20261230T110754Z` — confirm with `date -u -d @1798644074 +%Y%m%dT%H%M%SZ` when implementing, and use whatever it actually prints):

```go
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

func TestResolvePathToleratesPrettyPrintedJSON(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	writeSessionJSON(t, home, "4242", "{\n  \"name\": \"handover-picker-test\",\n  \"nameSource\": \"user\",\n  \"startedAt\": 1798644074590\n}\n")
	out := runResolvePathFull(t, dir, []string{"HOME=" + home, "CLAUDE_PID=4242", "CLAUDE_CODE_SESSION_ID=sess1"})
	if !strings.HasPrefix(out, ".claudenator/handovers/handover-picker-test-") {
		t.Fatalf("got %q", out)
	}
}
```

- [ ] **Step 2: Run the new tests to verify they fail**

Run: `go test ./internal/skills/... -run TestResolvePath -v`
Expected: the five new tests FAIL (script doesn't read `CLAUDE_PID`/session JSON yet); the pre-existing tests still PASS.

- [ ] **Step 3: Implement the name-slug logic in `resolve-path.sh`**

Insert this after the existing exclude-file block and before the final `echo "$dir/$session_id.md"` line (which becomes `echo "$dir/$basename.md"`):

```bash
basename="$session_id"
session_json="${HOME:-}/.claude/sessions/${CLAUDE_PID:-}.json"
if [ -n "${CLAUDE_PID:-}" ] && [ -f "$session_json" ]; then
  json_field() { # $1=field name, string value
    grep -o "\"$1\"[[:space:]]*:[[:space:]]*\"[^\"]*\"" "$session_json" | head -n1 \
      | sed -E "s/^\"$1\"[[:space:]]*:[[:space:]]*\"//; s/\"\$//"
  }
  json_num_field() { # $1=field name, numeric value
    grep -o "\"$1\"[[:space:]]*:[[:space:]]*[0-9][0-9]*" "$session_json" | head -n1 \
      | sed -E "s/^\"$1\"[[:space:]]*:[[:space:]]*//"
  }
  name=$(json_field name)
  name_source=$(json_field nameSource)
  started_at=$(json_num_field startedAt)
  if [ "$name_source" = "user" ] && [ -n "$name" ] && [ -n "$started_at" ]; then
    slug=$(printf '%s' "$name" | tr '[:upper:]' '[:lower:]' | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//')
    secs=$((started_at / 1000))
    when=$(date -u -d "@$secs" +%Y%m%dT%H%M%SZ 2>/dev/null || date -u -r "$secs" +%Y%m%dT%H%M%SZ 2>/dev/null || true)
    if [ -n "$slug" ] && [ -n "$when" ]; then
      basename="${slug}-${when}"
    fi
  fi
fi
```

Then update the SKILL.md line that currently reads:
> The path printed looks like `.claudenator/handovers/<session-id>.md`, relative to the current working directory.

to also mention that a renamed session instead gets a name-based filename, e.g.:
> The path printed looks like `.claudenator/handovers/<session-id>.md` — or, if you've renamed the session, `.claudenator/handovers/<name>-<started-at>.md` — relative to the current working directory.

- [ ] **Step 4: Run the full test suite to verify everything passes**

Run: `go build ./... && go vet ./... && go test -count=1 ./... -v -run TestResolvePath`
Expected: all tests in `internal/skills/resolvepath_test.go` (old and new) PASS. Then run `go test -count=1 ./...` with no filter to confirm nothing elsewhere broke.

- [ ] **Step 5: Commit**

```bash
git add internal/skills/handover/resolve-path.sh internal/skills/handover/SKILL.md internal/skills/resolvepath_test.go
git commit -m "feat: name handover file after a renamed session, not just its id"
```
