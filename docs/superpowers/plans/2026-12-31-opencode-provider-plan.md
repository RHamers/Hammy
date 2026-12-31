# OpenCode Provider & Pluggable Multi-Tool Sessions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** claudenator lists, resumes, deletes and undoes OpenCode sessions alongside Claude Code ones, in the same table, through a second `session.Provider` implementation — with the shared infrastructure (`procscan`, `resume`, `trash`-backed undo, the UI) generalized so a third provider is a self-contained addition.

**Architecture:** Add `Restore` to `session.Provider` so delete/undo dispatch through the owning provider instead of a single hardcoded `trash.Store`. Generalize `procscan`'s process-matching to derive its match flag from each provider's own `ResumeArgv`, instead of hardcoding `--resume`. Add `internal/session/opencode`, a new `Provider` that reads OpenCode's SQLite database read-only for listing and shells out to the `opencode` CLI for delete/restore. Wire it into `main.go` and give the UI table a colored "Tool" column with a safe fallback for unknown providers.

**Tech Stack:** Go 1.24.5, Bubble Tea/Bubbles/Lipgloss (existing), `modernc.org/sqlite` (new, pure-Go/no-CGO SQLite driver).

**Spec:** `docs/superpowers/specs/2026-12-30-opencode-provider-design.md`

> **Post-implementation correction:** the final whole-branch review found
> that this plan's own `Delete` snippet (`opencode session export
> --sanitize <id>`) and `toolCell` snippet (ANSI-styled via `lipgloss`)
> were both defects, not just implementation risk. `--sanitize` redacts
> the title and every message's text, which made the trash file
> content-free and `Restore`'s lookup unsatisfiable; the ANSI-styled Tool
> column got corrupted by bubbles' table truncation in any real color
> terminal. Both were fixed in a post-review fix wave rather than by
> re-running this plan; see the spec doc's corrected `Delete`/`Restore`
> and Tool-column sections for what actually shipped.

## Global Constraints

- No CGO — the static-binary goal rules out `mattn/go-sqlite3`; use `modernc.org/sqlite` (pure Go).
- Never write to OpenCode's own SQLite file directly; all mutation (delete/restore) goes through the `opencode` CLI's own subcommands (`session export|delete|import`).
- `List()` opens OpenCode's database **read-only** (`mode=ro` in the DSN) and holds no persistent connection, so claudenator never contends with OpenCode's own background service for the file.
- OpenCode's schema/CLI flags are confirmed against this machine's real install (`opencode v2.6.6`, `~/.local/share/opencode/opencode.db`) — not guessed from docs.
- Adding a future provider must require only: one new package implementing `session.Provider`, one line in `buildProviders`, one line in `ui`'s style/label maps. No changes to `procscan`, `resume`, `trash`, or `ui/model.go`'s non-lookup logic.

## Review Focus

- OpenCode not installed (no db file, no `opencode` on PATH): `List()` must return an error that `aggregateSessions` can fold into its existing partial-failure handling, not panic — tested in Task 4.
- A session row with a NULL/empty `title`: must map to `Name == ""` (UI falls back to `FirstMessage`) without a scan error — tested in Task 4.
- The read-only DSN flag on every `List()` open: a future edit must not accidentally drop `mode=ro` and risk writing to OpenCode's live, WAL-backed database — tested in Task 4.
- Two sessions sharing one directory (common in the real data) when `Restore`'s heuristic looks for the just-imported session: must pick the newest `time_updated` match, not an arbitrary one — tested in Task 5.
- A provider name the UI's style/label maps don't know about (a future third provider, or a stale value): must render a plain `?`, never panic on the map miss — tested in Task 7.

---

### Task 1: `session.Provider.Restore` + Claude Code implementation

**Files:**
- Modify: `internal/session/provider.go`
- Modify: `internal/session/claudecode/claudecode.go`
- Modify: `internal/session/claudecode/claudecode_test.go`
- Modify: `internal/resume/resume_test.go` (fake provider gains `Restore`)
- Modify: `internal/ui/resume_test.go` (fake provider gains `Restore`)
- Modify: `main_test.go` (fake provider gains `Restore`)

**Interfaces:**
- Produces: `session.Provider` interface now includes `Restore(s Session) (Session, error)`.
- Produces: `(*claudecode.Provider).Restore(s session.Session) (session.Session, error)` — restores via `trash.Store.Restore`, returns `s` unchanged on success.
- Produces: `(*claudecode.Provider).Prune(maxAge time.Duration, now time.Time) error` — forwards to `p.Trash.Prune(maxAge, now)`.

- [ ] **Step 1: Add `Restore` to the `session.Provider` interface**

In `internal/session/provider.go`, add to the interface, after `Delete`:

```go
// Restore reverses a prior Delete, returning the session as it now
// exists (which may differ from the pre-delete Session — e.g. a new
// provider-assigned ID). Callers must use the returned Session, not
// the one they passed to Delete.
Restore(s Session) (Session, error)
```

- [ ] **Step 2: Write the failing tests for `claudecode.Provider.Restore` and `.Prune`**

In `internal/session/claudecode/claudecode_test.go`:

```go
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
```

- [ ] **Step 3: Run the new tests to verify they fail**

Run: `go test ./internal/session/claudecode/... -run 'TestRestoreReturnsSessionUnchangedAfterRestoringFile|TestPruneForwardsToTrashStore' -v`
Expected: FAIL (compile error: `p.Restore`/`p.Prune` undefined)

- [ ] **Step 4: Implement `Restore` and `Prune` on `*claudecode.Provider`**

In `internal/session/claudecode/claudecode.go`, after `Delete`:

```go
func (p *Provider) Restore(s session.Session) (session.Session, error) {
	if err := p.Trash.Restore(s.ID); err != nil {
		return session.Session{}, err
	}
	return s, nil
}

func (p *Provider) Prune(maxAge time.Duration, now time.Time) error {
	return p.Trash.Prune(maxAge, now)
}
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./internal/session/claudecode/... -v`
Expected: PASS

- [ ] **Step 6: Add `Restore` to every existing fake `session.Provider` so the module still builds**

`internal/resume/resume_test.go`'s `fakeProvider`, `internal/ui/resume_test.go`'s `stubProvider`, and `main_test.go`'s `fakeAggregateProvider` each need:

```go
func (fakeProvider) Restore(s session.Session) (session.Session, error) { return s, nil }
```
(adjust the receiver type name per file: `fakeProvider`, `stubProvider`, `fakeAggregateProvider`).

- [ ] **Step 7: Verify the whole module still builds and tests pass**

Run: `go build ./... && go test ./...`
Expected: PASS (no compile errors from the interface change)

- [ ] **Step 8: Commit**

```bash
git add internal/session/provider.go internal/session/claudecode/claudecode.go internal/session/claudecode/claudecode_test.go internal/resume/resume_test.go internal/ui/resume_test.go main_test.go
git commit -m "feat: add Provider.Restore, implement it for Claude Code"
```

---

### Task 2: Generalize `procscan` to `FindRunningSession`

**Files:**
- Modify: `internal/procscan/procscan.go`
- Modify: `internal/procscan/procscan_test.go`

**Interfaces:**
- Consumes: `session.Provider.ResumeArgv(s Session, fork bool, name string) []string` (Task 1's unchanged signature), `session.Session`.
- Produces: `procscan.FindRunningSession(procRoot string, provider session.Provider, s session.Session) (pid int, found bool)` — replaces `FindResumeProcess`, which is removed.

- [ ] **Step 1: Write the failing tests**

Replace the contents of `internal/procscan/procscan_test.go`'s three existing tests with versions against the new signature, plus two new ones proving the match flag is derived from the provider, not hardcoded:

```go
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
func (f fakeProvider) Delete(s session.Session) error                        { return nil }
func (f fakeProvider) Restore(s session.Session) (session.Session, error)    { return s, nil }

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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/procscan/... -v`
Expected: FAIL (compile error: `FindRunningSession` undefined)

- [ ] **Step 3: Implement `FindRunningSession` in `internal/procscan/procscan.go`**

Replace `FindResumeProcess` with:

```go
// FindRunningSession scans procRoot (normally "/proc") for a process whose
// argv contains, anywhere, both s.ID and the argv token that immediately
// precedes it in provider's plain (non-fork) resume invocation — e.g.
// "--resume" for Claude Code, "--session" for OpenCode. It returns
// found=false, rather than an error, if procRoot can't be read or the
// provider's resume argv doesn't contain s.ID at all — the guard is a
// best-effort safety check, not a hard dependency.
func FindRunningSession(procRoot string, provider session.Provider, s session.Session) (pid int, found bool) {
	flag := tokenBefore(provider.ResumeArgv(s, false, ""), s.ID)
	if flag == "" {
		return 0, false
	}
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return 0, false
	}
	for _, e := range entries {
		candidatePID, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(procRoot, e.Name(), "cmdline"))
		if err != nil {
			continue
		}
		args := strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
		hasFlag, hasID := false, false
		for _, a := range args {
			if a == flag {
				hasFlag = true
			}
			if a == s.ID {
				hasID = true
			}
		}
		if hasFlag && hasID {
			return candidatePID, true
		}
	}
	return 0, false
}

// tokenBefore returns the element of argv immediately preceding the first
// occurrence of target, or "" if target isn't found or is argv[0].
func tokenBefore(argv []string, target string) string {
	for i, a := range argv {
		if a == target && i > 0 {
			return argv[i-1]
		}
	}
	return ""
}
```

Add `"github.com/RHamers/claudenator/internal/session"` to the imports.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/procscan/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/procscan/procscan.go internal/procscan/procscan_test.go
git commit -m "feat: generalize procscan to derive its match flag from the provider"
```

---

### Task 3: `resume.Prepare` ripple + unsupported-fork guard

**Files:**
- Modify: `internal/resume/resume.go`
- Modify: `internal/resume/resume_test.go`

**Interfaces:**
- Consumes: `session.Provider.ResumeArgv` (Task 1).
- Produces: `resume.Prepare(s session.Session, provider session.Provider, findRunning func(session.Session) (pid int, found bool), fork bool, name string) (*Plan, error)` — `findRunning`'s parameter type changes from `string` to `session.Session`; `Prepare` now returns an error if `provider.ResumeArgv` comes back empty.

- [ ] **Step 1: Write the failing tests**

Add to `internal/resume/resume_test.go` (and update every existing `findRunning := func(string) (int, bool) {...}` in this file to `func(session.Session) (int, bool) {...}`, matching on `s.ID` inside):

```go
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

func TestPrepareForkReturnsErrorWhenProviderDoesNotSupportFork(t *testing.T) {
	s := session.Session{ID: "abc", Dir: t.TempDir()}
	findRunning := func(session.Session) (int, bool) { return 0, false }

	_, err := Prepare(s, noForkProvider{}, findRunning, true, "")
	if err == nil {
		t.Fatalf("expected an error when ResumeArgv returns no argv for fork")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/resume/... -v`
Expected: FAIL (compile errors from the `findRunning` signature mismatch, and the new test failing since no guard exists yet)

- [ ] **Step 3: Update `Prepare`'s signature and add the empty-argv guard**

In `internal/resume/resume.go`:

```go
func Prepare(s session.Session, provider session.Provider, findRunning func(session.Session) (pid int, found bool), fork bool, name string) (*Plan, error) {
	if _, err := os.Stat(s.Dir); err != nil {
		return nil, fmt.Errorf("claudenator: directory no longer exists: %s", s.Dir)
	}
	argv := provider.ResumeArgv(s, fork, name)
	if len(argv) == 0 {
		if fork {
			return nil, fmt.Errorf("claudenator: this provider does not support forking a session")
		}
		return nil, fmt.Errorf("claudenator: provider returned no resume command")
	}
	plan := &Plan{Argv: argv, Dir: s.Dir}
	if fork {
		return plan, nil
	}
	if pid, found := findRunning(s); found {
		plan.ConflictPID = pid
	}
	return plan, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/resume/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/resume/resume.go internal/resume/resume_test.go
git commit -m "feat: resume.Prepare takes a Session-based findRunning, errors on unsupported fork"
```

---

### Task 4: `internal/session/opencode` — `List()`

**Files:**
- Create: `internal/session/opencode/opencode.go`
- Create: `internal/session/opencode/opencode_test.go`
- Modify: `go.mod`, `go.sum` (via `go get`)

**Interfaces:**
- Consumes: `session.Session` (existing struct).
- Produces: `opencode.ProviderName = "opencode"`, `opencode.Label = "OpenCode"`, `opencode.Provider{DBPath, TrashDir string}`, `opencode.New(dbPath, trashDir string) *Provider`, `(*Provider).List() ([]session.Session, error)`.
- Produces (for Task 5 to reuse): `buildSession(db *sql.DB, id, directory, title string, timeUpdatedMillis int64) (session.Session, error)` — package-private helper that fills in `FirstMessage`/`LastMessage` by querying `session_message` and returns a fully-populated `session.Session`.

- [ ] **Step 1: Add the `modernc.org/sqlite` dependency**

Run: `go get modernc.org/sqlite`
Expected: `go.mod`/`go.sum` updated, no error.

- [ ] **Step 2: Write the failing tests against a fixture database**

Create `internal/session/opencode/opencode_test.go`. Use a shared fixture helper that creates a temp SQLite file with a minimal `session_v2`/`session_message` schema (the columns `List()` reads) and inserts the given rows:

```go
package opencode

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

type fixtureSession struct {
	id, directory, title string
	timeUpdated           int64
	timeArchived          *int64
	parentID              *string
}

type fixtureMessage struct {
	id, sessionID, msgType, text string
	seq                           int64
}

func newFixtureDB(t *testing.T, sessions []fixtureSession, messages []fixtureMessage) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opencode.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	schema := `
	CREATE TABLE session_v2 (
		id TEXT PRIMARY KEY, directory TEXT NOT NULL, title TEXT,
		time_updated INTEGER NOT NULL, time_archived INTEGER, parent_id TEXT
	);
	CREATE TABLE session_message (
		id TEXT PRIMARY KEY, session_id TEXT NOT NULL, type TEXT NOT NULL,
		seq INTEGER NOT NULL, data TEXT NOT NULL
	);`
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("schema: %v", err)
	}
	for _, s := range sessions {
		if _, err := db.Exec(`INSERT INTO session_v2 (id, directory, title, time_updated, time_archived, parent_id) VALUES (?, ?, ?, ?, ?, ?)`,
			s.id, s.directory, s.title, s.timeUpdated, s.timeArchived, s.parentID); err != nil {
			t.Fatalf("insert session: %v", err)
		}
	}
	for _, m := range messages {
		data := `{"text":"` + m.text + `"}`
		if _, err := db.Exec(`INSERT INTO session_message (id, session_id, type, seq, data) VALUES (?, ?, ?, ?, ?)`,
			m.id, m.sessionID, m.msgType, m.seq, data); err != nil {
			t.Fatalf("insert message: %v", err)
		}
	}
	return path
}

func TestListHappyPath(t *testing.T) {
	dbPath := newFixtureDB(t,
		[]fixtureSession{{id: "ses_1", directory: "/home/user/proj", title: "My session", timeUpdated: 1700000000000}},
		[]fixtureMessage{
			{id: "msg_1", sessionID: "ses_1", msgType: "user", seq: 1, text: "first prompt"},
			{id: "msg_2", sessionID: "ses_1", msgType: "assistant", seq: 2, text: "ignored, not type=user"},
			{id: "msg_3", sessionID: "ses_1", msgType: "user", seq: 3, text: "last prompt"},
		})
	p := New(dbPath, t.TempDir())
	sessions, err := p.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}
	s := sessions[0]
	if s.ID != "ses_1" || s.Provider != ProviderName || s.Dir != "/home/user/proj" || s.Name != "My session" {
		t.Fatalf("unexpected session: %+v", s)
	}
	if s.FirstMessage != "first prompt" || s.LastMessage != "last prompt" {
		t.Fatalf("FirstMessage/LastMessage = %q/%q", s.FirstMessage, s.LastMessage)
	}
	if !s.LastActive.Equal(time.UnixMilli(1700000000000)) {
		t.Fatalf("LastActive = %v", s.LastActive)
	}
}

func TestListExcludesArchivedSession(t *testing.T) {
	archived := int64(1700000000000)
	dbPath := newFixtureDB(t, []fixtureSession{{id: "ses_1", directory: "/d", timeUpdated: 1, timeArchived: &archived}}, nil)
	sessions, err := New(dbPath, t.TempDir()).List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("expected archived session excluded, got %d", len(sessions))
	}
}

func TestListExcludesChildSession(t *testing.T) {
	parent := "ses_parent"
	dbPath := newFixtureDB(t, []fixtureSession{{id: "ses_child", directory: "/d", timeUpdated: 1, parentID: &parent}}, nil)
	sessions, err := New(dbPath, t.TempDir()).List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("expected child session excluded, got %d", len(sessions))
	}
}

func TestListHandlesSessionWithNoUserMessagesYet(t *testing.T) {
	dbPath := newFixtureDB(t, []fixtureSession{{id: "ses_1", directory: "/d", timeUpdated: 1}}, nil)
	sessions, err := New(dbPath, t.TempDir()).List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 || sessions[0].FirstMessage != "" || sessions[0].LastMessage != "" {
		t.Fatalf("expected 1 session with empty first/last message, got %+v", sessions)
	}
}

func TestListHandlesNullTitle(t *testing.T) {
	dbPath := newFixtureDB(t, []fixtureSession{{id: "ses_1", directory: "/d", title: "", timeUpdated: 1}}, nil)
	sessions, err := New(dbPath, t.TempDir()).List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 || sessions[0].Name != "" {
		t.Fatalf("expected empty Name, got %+v", sessions)
	}
}

func TestListSkipsSessionWithEmptyDirectory(t *testing.T) {
	dbPath := newFixtureDB(t, []fixtureSession{{id: "ses_1", directory: "", timeUpdated: 1}}, nil)
	sessions, err := New(dbPath, t.TempDir()).List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("expected session with empty directory skipped, got %d", len(sessions))
	}
}

func TestListReturnsErrorWhenDBFileMissing(t *testing.T) {
	_, err := New(filepath.Join(t.TempDir(), "does-not-exist.db"), t.TempDir()).List()
	if err == nil {
		t.Fatalf("expected an error, not a panic, for a missing database file")
	}
}

func TestOpenReadOnlyRejectsWrites(t *testing.T) {
	dbPath := newFixtureDB(t, []fixtureSession{{id: "ses_1", directory: "/d", timeUpdated: 1}}, nil)
	p := New(dbPath, t.TempDir())
	db, err := p.openReadOnly()
	if err != nil {
		t.Fatalf("openReadOnly: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE session_v2 SET title = 'tampered' WHERE id = 'ses_1'`); err == nil {
		t.Fatalf("expected a write through openReadOnly's connection to fail")
	}
}
```

- [ ] **Step 3: Run tests to verify they fail**

Run: `go test ./internal/session/opencode/... -v`
Expected: FAIL (package doesn't exist yet)

- [ ] **Step 4: Implement `internal/session/opencode/opencode.go`**

```go
package opencode

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"github.com/RHamers/claudenator/internal/session"
)

const ProviderName = "opencode"
const Label = "OpenCode"

type Provider struct {
	DBPath   string
	TrashDir string
}

func New(dbPath, trashDir string) *Provider {
	return &Provider{DBPath: dbPath, TrashDir: trashDir}
}

func (p *Provider) openReadOnly() (*sql.DB, error) {
	return sql.Open("sqlite", "file:"+p.DBPath+"?mode=ro")
}

func (p *Provider) List() ([]session.Session, error) {
	db, err := p.openReadOnly()
	if err != nil {
		return nil, fmt.Errorf("opencode: open %s: %w", p.DBPath, err)
	}
	defer db.Close()

	rows, err := db.Query(`SELECT id, directory, title, time_updated FROM session_v2 WHERE time_archived IS NULL AND parent_id IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("opencode: query session_v2: %w", err)
	}
	defer rows.Close()

	var sessions []session.Session
	for rows.Next() {
		var id, directory string
		var title sql.NullString
		var timeUpdated int64
		if err := rows.Scan(&id, &directory, &title, &timeUpdated); err != nil {
			continue // unreadable row — not listable
		}
		if directory == "" {
			continue // no usable working directory, same spirit as claudecode's sawCWD check
		}
		s, err := buildSession(db, id, directory, title.String, timeUpdated)
		if err != nil {
			continue
		}
		sessions = append(sessions, s)
	}
	return sessions, rows.Err()
}

// buildSession fills in FirstMessage/LastMessage for one session_v2 row and
// returns the completed session.Session. db is used for the follow-up
// session_message queries.
func buildSession(db *sql.DB, id, directory, title string, timeUpdatedMillis int64) (session.Session, error) {
	first, err := firstOrLastUserMessageText(db, id, "ASC")
	if err != nil {
		return session.Session{}, err
	}
	last, err := firstOrLastUserMessageText(db, id, "DESC")
	if err != nil {
		return session.Session{}, err
	}
	return session.Session{
		ID:           id,
		Provider:     ProviderName,
		Dir:          directory,
		LastActive:   time.UnixMilli(timeUpdatedMillis),
		Name:         title,
		FirstMessage: first,
		LastMessage:  last,
	}, nil
}

type messageData struct {
	Text string `json:"text"`
}

func firstOrLastUserMessageText(db *sql.DB, sessionID, order string) (string, error) {
	query := fmt.Sprintf(`SELECT data FROM session_message WHERE session_id = ? AND type = 'user' ORDER BY seq %s LIMIT 1`, order)
	var data string
	err := db.QueryRow(query, sessionID).Scan(&data)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var parsed messageData
	if err := json.Unmarshal([]byte(data), &parsed); err != nil {
		return "", nil
	}
	return parsed.Text, nil
}
```

`order` is restricted to the two literal strings `"ASC"`/`"DESC"` passed by `buildSession` itself, never external input, so building that one clause with `Sprintf` does not introduce SQL injection.

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/session/opencode/... -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/session/opencode/opencode.go internal/session/opencode/opencode_test.go
git commit -m "feat: add opencode.Provider.List backed by OpenCode's SQLite database"
```

---

### Task 5: `internal/session/opencode` — `ResumeArgv`, `Delete`, `Restore`, `Prune`

**Files:**
- Modify: `internal/session/opencode/opencode.go`
- Modify: `internal/session/opencode/opencode_test.go`

**Interfaces:**
- Consumes: `buildSession` (Task 4).
- Produces: `(*Provider).ResumeArgv(s session.Session, fork bool, name string) []string`, `(*Provider).Delete(s session.Session) error`, `(*Provider).Restore(s session.Session) (session.Session, error)`, `(*Provider).Prune(maxAge time.Duration, now time.Time) error` — completes `session.Provider` for this package.

- [ ] **Step 1: Write the failing tests for the pure/testable parts**

Add to `internal/session/opencode/opencode_test.go`:

```go
func TestResumeArgvPlainResume(t *testing.T) {
	p := New("", "")
	got := p.ResumeArgv(session.Session{ID: "ses_1"}, false, "")
	want := []string{"opencode", "--session", "ses_1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ResumeArgv = %v, want %v", got, want)
	}
}

func TestResumeArgvForkReturnsNilRegardlessOfName(t *testing.T) {
	p := New("", "")
	if got := p.ResumeArgv(session.Session{ID: "ses_1"}, true, "my-fork"); got != nil {
		t.Fatalf("ResumeArgv(fork=true) = %v, want nil (fork unsupported)", got)
	}
}

func TestPrunePrunesFilesOlderThanMaxAge(t *testing.T) {
	trashDir := t.TempDir()
	oldPath := filepath.Join(trashDir, "old.json")
	recentPath := filepath.Join(trashDir, "recent.json")
	os.WriteFile(oldPath, []byte("{}"), 0o644)
	os.WriteFile(recentPath, []byte("{}"), 0o644)
	old := time.Now().Add(-31 * 24 * time.Hour)
	os.Chtimes(oldPath, old, old)

	p := New("", trashDir)
	if err := p.Prune(30*24*time.Hour, time.Now()); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("expected old trash file pruned")
	}
	if _, err := os.Stat(recentPath); err != nil {
		t.Fatalf("expected recent trash file kept: %v", err)
	}
}

func TestLatestSessionByDirAndTitlePicksNewestMatch(t *testing.T) {
	dbPath := newFixtureDB(t, []fixtureSession{
		{id: "ses_old", directory: "/proj", title: "Fix bug", timeUpdated: 100},
		{id: "ses_new", directory: "/proj", title: "Fix bug", timeUpdated: 200},
		{id: "ses_other_dir", directory: "/other", title: "Fix bug", timeUpdated: 300},
	}, nil)
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	got, err := latestSessionByDirAndTitle(db, "/proj", "Fix bug")
	if err != nil {
		t.Fatalf("latestSessionByDirAndTitle: %v", err)
	}
	if got.ID != "ses_new" {
		t.Fatalf("expected ses_new (newest match in /proj), got %q", got.ID)
	}
}
```

Add `"database/sql"`, `"os"`, `"path/filepath"`, `"reflect"`, `"time"` to the test file's imports as needed.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/session/opencode/... -v`
Expected: FAIL (`ResumeArgv`/`Prune`/`latestSessionByDirAndTitle` undefined)

- [ ] **Step 3: Implement `ResumeArgv`, `Prune`, and `latestSessionByDirAndTitle`**

In `internal/session/opencode/opencode.go`:

```go
func (p *Provider) ResumeArgv(s session.Session, fork bool, name string) []string {
	if fork {
		return nil
	}
	return []string{"opencode", "--session", s.ID}
}

func (p *Provider) Prune(maxAge time.Duration, now time.Time) error {
	matches, err := filepath.Glob(filepath.Join(p.TrashDir, "*.json"))
	if err != nil {
		return err
	}
	for _, path := range matches {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > maxAge {
			os.Remove(path)
		}
	}
	return nil
}

// latestSessionByDirAndTitle finds the most recently updated session_v2 row
// matching dir and title exactly — used by Restore to locate the session
// OpenCode's import just created, since its ID may differ from the
// pre-delete one.
func latestSessionByDirAndTitle(db *sql.DB, dir, title string) (session.Session, error) {
	var id string
	var timeUpdated int64
	err := db.QueryRow(
		`SELECT id, time_updated FROM session_v2 WHERE directory = ? AND title = ? ORDER BY time_updated DESC LIMIT 1`,
		dir, title,
	).Scan(&id, &timeUpdated)
	if err != nil {
		return session.Session{}, fmt.Errorf("opencode: no session found for dir=%q title=%q: %w", dir, title, err)
	}
	return buildSession(db, id, dir, title, timeUpdated)
}
```

Add `"os"`, `"path/filepath"` to `opencode.go`'s imports.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/session/opencode/... -v`
Expected: PASS

- [ ] **Step 5: Implement `Delete` and `Restore` (CLI-backed, not unit tested)**

These shell out to the real `opencode` binary; per the design spec's Testing section, they are deliberately **not** unit tested (same precedent as `claude --resume` itself) — manually verify them per the design doc's Risks section before trusting undo on real data. Add to `opencode.go`:

```go
func (p *Provider) Delete(s session.Session) error {
	out, err := exec.Command("opencode", "session", "export", "--sanitize", s.ID).Output()
	if err != nil {
		return fmt.Errorf("opencode: export %s: %w", s.ID, err)
	}
	if err := os.MkdirAll(p.TrashDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(p.TrashDir, s.ID+".json"), out, 0o644); err != nil {
		return err
	}
	if err := exec.Command("opencode", "session", "delete", s.ID).Run(); err != nil {
		return fmt.Errorf("opencode: delete %s: %w", s.ID, err)
	}
	return nil
}

func (p *Provider) Restore(s session.Session) (session.Session, error) {
	path := filepath.Join(p.TrashDir, s.ID+".json")
	if err := exec.Command("opencode", "session", "import", path, "--directory", s.Dir).Run(); err != nil {
		return session.Session{}, fmt.Errorf("opencode: import %s: %w", s.ID, err)
	}
	db, err := p.openReadOnly()
	if err != nil {
		return session.Session{}, fmt.Errorf("opencode: open %s: %w", p.DBPath, err)
	}
	defer db.Close()
	restored, err := latestSessionByDirAndTitle(db, s.Dir, s.Name)
	if err != nil {
		return session.Session{}, err
	}
	os.Remove(path)
	return restored, nil
}
```

Add `"os/exec"` to `opencode.go`'s imports.

- [ ] **Step 6: Run the full package test suite and build**

Run: `go build ./... && go test ./internal/session/opencode/... -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/session/opencode/opencode.go internal/session/opencode/opencode_test.go
git commit -m "feat: implement opencode.Provider ResumeArgv/Delete/Restore/Prune"
```

---

### Task 6: Wire OpenCode into `main.go`

**Files:**
- Modify: `main.go`
- Modify: `main_test.go`

**Interfaces:**
- Consumes: `opencode.New`, `opencode.ProviderName` (Task 5); `procscan.FindRunningSession` (Task 2); `claudecode.Provider.Prune` (Task 1).
- Produces: `buildProviders(home string) map[string]session.Provider` — **signature changes from two return values to one**; the `trash.Store` it builds becomes purely local. `opencodeDBPath(home string) string`.

- [ ] **Step 1: Write the failing tests**

In `main_test.go`, update `TestBuildProvidersRegistersClaudeCode`'s call site and add:

```go
func TestBuildProvidersRegistersClaudeCode(t *testing.T) {
	providers := buildProviders(t.TempDir())
	if _, ok := providers["claude-code"]; !ok {
		t.Fatalf("expected claude-code provider registered")
	}
}

func TestBuildProvidersRegistersOpenCode(t *testing.T) {
	providers := buildProviders(t.TempDir())
	if _, ok := providers["opencode"]; !ok {
		t.Fatalf("expected opencode provider registered")
	}
}

func TestOpencodeDBPathUsesXDGDataHomeWhenSet(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/custom/xdg")
	got := opencodeDBPath("/home/user")
	want := "/custom/xdg/opencode/opencode.db"
	if got != want {
		t.Fatalf("opencodeDBPath = %q, want %q", got, want)
	}
}

func TestOpencodeDBPathFallsBackToHomeLocalShareWhenXDGUnset(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	got := opencodeDBPath("/home/user")
	want := "/home/user/.local/share/opencode/opencode.db"
	if got != want {
		t.Fatalf("opencodeDBPath = %q, want %q", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test . -run 'TestBuildProviders|TestOpencodeDBPath' -v`
Expected: FAIL (`buildProviders` still returns two values; `opencodeDBPath` undefined; `opencode` provider not registered)

- [ ] **Step 3: Implement `opencodeDBPath` and update `buildProviders` and the prune loop**

In `main.go`:

```go
func opencodeDBPath(home string) string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "opencode", "opencode.db")
	}
	return filepath.Join(home, ".local", "share", "opencode", "opencode.db")
}

func buildProviders(home string) map[string]session.Provider {
	trashStore := trash.Store{Dir: filepath.Join(home, ".claudenator", "trash")}
	projectsRoot := filepath.Join(home, ".claude", "projects")
	opencodeTrashDir := filepath.Join(home, ".claudenator", "trash", "opencode")
	return map[string]session.Provider{
		claudecode.ProviderName: claudecode.New(projectsRoot, trashStore),
		opencode.ProviderName:   opencode.New(opencodeDBPath(home), opencodeTrashDir),
	}
}
```

Add the import `"github.com/RHamers/claudenator/internal/session/opencode"`.

In `main()`, replace the `providers, trashStore := buildProviders(home)` line and the prune call:

```go
providers := buildProviders(home)

type pruner interface {
	Prune(maxAge time.Duration, now time.Time) error
}
for _, p := range providers {
	if pr, ok := p.(pruner); ok {
		if err := pr.Prune(30*24*time.Hour, time.Now()); err != nil {
			fmt.Fprintln(os.Stderr, "warning: trash prune failed:", err)
		}
	}
}
```

Update the `findRunning` closure and the `Running`-marking loop:

```go
findRunning := func(s session.Session) (int, bool) {
	p, ok := providers[s.Provider]
	if !ok {
		return 0, false
	}
	return procscan.FindRunningSession("/proc", p, s)
}

for i := range sessions {
	_, running := findRunning(sessions[i])
	sessions[i].Running = running
}
```

The `m := ui.New(...)` call site is updated in Task 7, once `ui.New`'s signature drops its `trash.Store` parameter.

- [ ] **Step 4: Run tests to verify they pass**

Note: `main.go` will not compile standalone until Task 7 also updates the `ui.New` call site (same file). Run the full suite once both are done:

Run: `go build ./... && go test . -v`
Expected: PASS

- [ ] **Step 5: Commit**

Commit together with Task 7 (see Task 7 Step 6) since both touch `main.go`'s `main()` body and the module won't build with only one applied.

---

### Task 7: UI — `undo()` rewire, Tool column, drop dead `trashStore`

**Files:**
- Modify: `internal/ui/model.go`
- Create: `internal/ui/toolstyle.go`
- Create: `internal/ui/toolstyle_test.go`
- Modify: `internal/ui/model_test.go`
- Modify: `internal/ui/delete_test.go`
- Modify: `internal/ui/resume_test.go`
- Modify: `internal/ui/forkname_test.go`
- Modify: `internal/ui/view_test.go`
- Modify: `internal/ui/browse_test.go`
- Modify: `internal/ui/preview_test.go`
- Modify: `main.go` (the `ui.New` call site, completing Task 6)

**Interfaces:**
- Consumes: `session.Provider.Restore` (Task 1), `claudecode.ProviderName`, `opencode.ProviderName` (Task 5).
- Produces: `ui.New(sessions []session.Session, providers map[string]session.Provider, findRunning func(session.Session) (int, bool), launchDir string) Model` — **drops the `trashStore trash.Store` parameter**. `toolCell(provider string) string`.

- [ ] **Step 1: Write the failing tests**

Add `internal/ui/toolstyle_test.go`:

```go
package ui

import (
	"strings"
	"testing"

	"github.com/RHamers/claudenator/internal/session/claudecode"
	"github.com/RHamers/claudenator/internal/session/opencode"
)

func TestToolCellKnownProviders(t *testing.T) {
	if !strings.Contains(toolCell(claudecode.ProviderName), "CC") {
		t.Fatalf("expected claude-code cell to contain CC")
	}
	if !strings.Contains(toolCell(opencode.ProviderName), "OC") {
		t.Fatalf("expected opencode cell to contain OC")
	}
}

func TestToolCellUnknownProviderFallsBackToQuestionMark(t *testing.T) {
	got := toolCell("some-future-tool")
	if !strings.Contains(got, "?") {
		t.Fatalf("expected fallback %q to contain ?, got %q", "?", got)
	}
}
```

Add to `internal/ui/forkname_test.go` — a provider shaped like OpenCode's fork-unsupported case (`ResumeArgv` returns `nil` when `fork` is true), proving `beginFork`'s flow surfaces `resume.Prepare`'s Task 3 error as an inline message instead of quitting or panicking:

```go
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
```

In `internal/ui/model_test.go`, update the row-index assertions for the new column (the Tool column is inserted at index 1, shifting Match/Dir/Branch/Last edited/First prompt each one index right):

- `TestRowsForShowsMatchBadge`: change `rows[0][1]`/`rows[1][1]` to `rows[0][2]`/`rows[1][2]`.
- `TestRowsForPrefersNameOverFirstMessageWhenSet`: change `rows[0][5]`/`rows[1][5]` to `rows[0][6]`/`rows[1][6]`.
- `TestRowsForShowsFirstMessageSummaryTruncated`: change `rows[0][5]`/`rows[1][5]` to `rows[0][6]`/`rows[1][6]`.

In every ui test file listed above under **Files**, mechanically:
- Change every `func(string) (int, bool) { ... }` findRunning literal to `func(session.Session) (int, bool) { ... }`, and change any body that compares against a bare `id`/the function's string parameter to compare against `s.ID` instead (e.g. `func(id string) (int, bool) { return 4242, true }` in `delete_test.go` needs no body change beyond the parameter type, since it ignores the argument; `func(id string) (int, bool) { if id == "abc" {...} }`-shaped ones compare against `s.ID`).
- Remove the `trash.Store{}` (or `trashStore`) argument from every `New(...)` call.
- In `internal/ui/model_test.go`, `internal/ui/browse_test.go`, `internal/ui/preview_test.go`, `internal/ui/view_test.go`, `internal/ui/resume_test.go`, `internal/ui/forkname_test.go`: delete the now-unused `"github.com/RHamers/claudenator/internal/trash"` import (confirmed: in each of these six files, the `trash.Store{}` argument to `New` is the import's only use). Do **not** remove it from `internal/ui/delete_test.go`, which still uses `trash.TrashPath`/`trash.Store{Dir: ...}` elsewhere.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/ui/... -v`
Expected: FAIL (compile errors: `New`'s arity, `toolCell` undefined, row-index mismatches)

- [ ] **Step 3: Update `ui.Model`, `New`, `columns`, `rowsFor`, and `undo()`**

In `internal/ui/model.go`:

```go
type Model struct {
	all           []session.Session
	visible       []session.Session
	matchKinds    map[string]matchKind
	table         table.Model
	sortCol       SortColumn
	pendingG      bool
	providers     map[string]session.Provider
	findRunning   func(session.Session) (int, bool)
	// ... (every other field unchanged; trashStore removed)
```

```go
func columns() []table.Column {
	return []table.Column{
		{Title: "", Width: 2},
		{Title: "Tool", Width: 4},
		{Title: "Match", Width: 7},
		{Title: "Dir", Width: 36},
		{Title: "Branch", Width: 16},
		{Title: "Last edited", Width: 16},
		{Title: "First prompt", Width: 40},
	}
}

func rowsFor(sessions []session.Session, kinds map[string]matchKind) []table.Row {
	rows := make([]table.Row, len(sessions))
	for i, s := range sessions {
		running := ""
		if s.Running {
			running = "●"
		}
		label := s.FirstMessage
		if s.Name != "" {
			label = s.Name
		}
		rows[i] = table.Row{running, toolCell(s.Provider), kinds[s.ID].label(), s.Dir, s.Branch, humanize(s.LastActive), summarize(label, 40)}
	}
	return rows
}

func New(sessions []session.Session, providers map[string]session.Provider, findRunning func(session.Session) (int, bool), launchDir string) Model {
	m := Model{
		all:         append([]session.Session(nil), sessions...),
		matchKinds:  nil,
		sortCol:     SortByLastActive,
		providers:   providers,
		findRunning: findRunning,
		launchDir:   launchDir,
	}
	// ... rest unchanged
```

Update `undo()`:

```go
func (m Model) undo() (tea.Model, tea.Cmd) {
	s, ok := m.undoStack.Pop()
	if !ok {
		return m, nil
	}
	provider, ok := m.providers[s.Provider]
	if !ok {
		m.err = fmt.Sprintf("no provider registered for %q", s.Provider)
		return m, nil
	}
	restored, err := provider.Restore(s)
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	m.all = append(m.all, restored)
	m.refreshVisible()
	return m, nil
}
```

Update the two remaining `m.findRunning(sel.ID)` call sites (`beginResume` via `resume.Prepare(sel, provider, m.findRunning, false, "")` — already takes `m.findRunning` as-is, no change needed there since it's passed through, not called directly; and `beginDelete`):

```go
func (m Model) beginDelete() (tea.Model, tea.Cmd) {
	sel := m.selected()
	if sel.ID == "" {
		return m, nil
	}
	if pid, running := m.findRunning(sel); running {
		m.err = fmt.Sprintf("session %s is running (pid %d) — cannot delete", sel.ID, pid)
		return m, nil
	}
	m.err = ""
	m.confirm = &confirmState{kind: confirmDelete, target: sel}
	return m, nil
}
```

Remove the now-unused `"github.com/RHamers/claudenator/internal/trash"` import from `model.go` only if nothing else in the file uses `trash.` — it still does (`trash.UndoStack` on the `Model` struct, `trash.Store` is gone but `UndoStack` stays), so **keep** the import in `model.go`.

- [ ] **Step 4: Create `internal/ui/toolstyle.go`**

```go
package ui

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/RHamers/claudenator/internal/session/claudecode"
	"github.com/RHamers/claudenator/internal/session/opencode"
)

var toolStyles = map[string]lipgloss.Style{
	claudecode.ProviderName: lipgloss.NewStyle().Foreground(lipgloss.Color("12")),
	opencode.ProviderName:   lipgloss.NewStyle().Foreground(lipgloss.Color("10")),
}

var toolLabels = map[string]string{
	claudecode.ProviderName: "CC",
	opencode.ProviderName:   "OC",
}

// toolCell renders the Tool column's cell for provider. An unrecognized
// provider renders a plain gray "?" rather than crashing on a map miss —
// that's the entire story for a future provider not yet wired into these
// maps.
func toolCell(provider string) string {
	label, ok := toolLabels[provider]
	if !ok {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("?")
	}
	return toolStyles[provider].Render(label)
}
```

- [ ] **Step 5: Update `main.go`'s `ui.New` call site**

In `main()`:

```go
m := ui.New(sessions, providers, findRunning, launchDir)
```

- [ ] **Step 6: Run the full test suite and build**

Run: `go build ./... && go test ./... -v`
Expected: PASS

- [ ] **Step 7: Commit (covers Task 6 and Task 7's shared `main.go` changes)**

```bash
git add main.go main_test.go internal/ui/model.go internal/ui/toolstyle.go internal/ui/toolstyle_test.go internal/ui/model_test.go internal/ui/delete_test.go internal/ui/resume_test.go internal/ui/forkname_test.go internal/ui/view_test.go internal/ui/browse_test.go internal/ui/preview_test.go
git commit -m "feat: wire OpenCode into main.go, add Tool column, rewire undo through providers"
```

---

## After implementation

Before trusting OpenCode delete/undo on real sessions, manually verify (per the design doc's Risks section, and noted there as blocked from automated testing during planning by this environment's permission classifier):

1. Does `opencode session import` preserve the original session ID?
2. Is `opencode session import --directory` actually required, and must it be the project root or the exact original session directory?

Use a disposable/throwaway OpenCode session for both checks.
