package opencode

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/RHamers/claudenator/internal/session"
)

type fixtureSession struct {
	id, directory, title string
	// titleNull, when true, binds a genuine SQL NULL for title instead of
	// the string field above (which is ignored in that case).
	titleNull    bool
	timeUpdated  int64
	timeArchived *int64
	parentID     *string
}

type fixtureMessage struct {
	id, sessionID, msgType, text string
	seq                          int64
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
		var title interface{} = s.title
		if s.titleNull {
			title = nil
		}
		if _, err := db.Exec(`INSERT INTO session_v2 (id, directory, title, time_updated, time_archived, parent_id) VALUES (?, ?, ?, ?, ?, ?)`,
			s.id, s.directory, title, s.timeUpdated, s.timeArchived, s.parentID); err != nil {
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
	dbPath := newFixtureDB(t, []fixtureSession{{id: "ses_1", directory: "/d", titleNull: true, timeUpdated: 1}}, nil)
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

func TestListReturnsNoSessionsWhenDBFileMissing(t *testing.T) {
	sessions, err := New(filepath.Join(t.TempDir(), "does-not-exist.db"), t.TempDir()).List()
	if err != nil {
		t.Fatalf("expected no error when OpenCode isn't installed (no db file), got %v", err)
	}
	if sessions != nil {
		t.Fatalf("expected nil sessions, got %+v", sessions)
	}
}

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

// --- I3: Restore's session-matching (ID-first lookup, NULL-title fallback) ---

func TestSessionByIDFindsDirectMatch(t *testing.T) {
	dbPath := newFixtureDB(t, []fixtureSession{
		{id: "ses_1", directory: "/proj", title: "Hello", timeUpdated: 100},
	}, nil)
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	got, ok, err := sessionByID(db, "ses_1")
	if err != nil {
		t.Fatalf("sessionByID: %v", err)
	}
	if !ok {
		t.Fatalf("expected a direct match for ses_1")
	}
	if got.ID != "ses_1" || got.Dir != "/proj" || got.Name != "Hello" {
		t.Fatalf("unexpected session: %+v", got)
	}
}

func TestSessionByIDNoMatchReturnsNotOKWithoutError(t *testing.T) {
	dbPath := newFixtureDB(t, nil, nil)
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	_, ok, err := sessionByID(db, "missing")
	if err != nil {
		t.Fatalf("sessionByID: %v", err)
	}
	if ok {
		t.Fatalf("expected ok=false for a missing id")
	}
}

func TestSessionByIDExcludesChildAndArchivedRows(t *testing.T) {
	parent := "ses_parent"
	archived := int64(1700000000000)
	dbPath := newFixtureDB(t, []fixtureSession{
		{id: "ses_child", directory: "/proj", timeUpdated: 1, parentID: &parent},
		{id: "ses_archived", directory: "/proj", timeUpdated: 1, timeArchived: &archived},
	}, nil)
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if _, ok, err := sessionByID(db, "ses_child"); err != nil || ok {
		t.Fatalf("expected child session excluded, ok=%v err=%v", ok, err)
	}
	if _, ok, err := sessionByID(db, "ses_archived"); err != nil || ok {
		t.Fatalf("expected archived session excluded, ok=%v err=%v", ok, err)
	}
}

func TestLookupRestoredSessionPrefersDirectIDMatch(t *testing.T) {
	// Two sessions share dir+title, but the restored session's ID matches
	// the pre-delete one directly (import preserved the ID) — the ID-first
	// lookup must win over the dir+title heuristic, which would otherwise
	// pick ses_decoy (newer time_updated).
	dbPath := newFixtureDB(t, []fixtureSession{
		{id: "ses_original", directory: "/proj", title: "Fix bug", timeUpdated: 100},
		{id: "ses_decoy", directory: "/proj", title: "Fix bug", timeUpdated: 999},
	}, nil)
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	got, err := lookupRestoredSession(db, session.Session{ID: "ses_original", Dir: "/proj", Name: "Fix bug"})
	if err != nil {
		t.Fatalf("lookupRestoredSession: %v", err)
	}
	if got.ID != "ses_original" {
		t.Fatalf("expected ID-first match to win, got %q", got.ID)
	}
}

func TestLookupRestoredSessionFallsBackToDirAndTitleWhenIDNotFound(t *testing.T) {
	// Simulates import assigning a new ID: the pre-delete session's ID is
	// gone, so lookupRestoredSession must fall back to the newest dir+title
	// match.
	dbPath := newFixtureDB(t, []fixtureSession{
		{id: "ses_new", directory: "/proj", title: "Fix bug", timeUpdated: 200},
	}, nil)
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	got, err := lookupRestoredSession(db, session.Session{ID: "ses_gone", Dir: "/proj", Name: "Fix bug"})
	if err != nil {
		t.Fatalf("lookupRestoredSession: %v", err)
	}
	if got.ID != "ses_new" {
		t.Fatalf("expected fallback to find ses_new, got %q", got.ID)
	}
}

func TestLatestSessionByDirAndTitleMatchesNullTitleWhenNameEmpty(t *testing.T) {
	dbPath := newFixtureDB(t, []fixtureSession{
		{id: "ses_1", directory: "/proj", titleNull: true, timeUpdated: 100},
	}, nil)
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	got, err := latestSessionByDirAndTitle(db, "/proj", "")
	if err != nil {
		t.Fatalf("latestSessionByDirAndTitle: %v", err)
	}
	if got.ID != "ses_1" {
		t.Fatalf("expected NULL-title row to match empty-string title, got %q", got.ID)
	}
}

func TestLatestSessionByDirAndTitleExcludesChildAndArchivedRows(t *testing.T) {
	parent := "ses_parent"
	archived := int64(1700000000000)
	dbPath := newFixtureDB(t, []fixtureSession{
		{id: "ses_child", directory: "/proj", title: "Fix bug", timeUpdated: 999, parentID: &parent},
		{id: "ses_archived", directory: "/proj", title: "Fix bug", timeUpdated: 998, timeArchived: &archived},
		{id: "ses_valid", directory: "/proj", title: "Fix bug", timeUpdated: 1},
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
	if got.ID != "ses_valid" {
		t.Fatalf("expected child/archived rows excluded despite higher time_updated, got %q", got.ID)
	}
}

// --- C1: Delete must validate the export before deleting the live session ---

// writeFakeOpenCode writes a fake `opencode` executable to a new temp dir
// that logs every invocation's argv (one line per call) to argvLog, and,
// for `session export`, prints exportJSON and exits with exportExit. For
// `session delete`, it exits 0. It never invokes a real opencode binary.
func writeFakeOpenCode(t *testing.T, exportJSON string, exportExit int) (binDir, argvLog string) {
	t.Helper()
	dir := t.TempDir()
	argvLog = filepath.Join(dir, "argv.log")
	script := "#!/bin/sh\n" +
		"echo \"$@\" >> " + shellQuote(argvLog) + "\n" +
		"if [ \"$1\" = \"session\" ] && [ \"$2\" = \"export\" ]; then\n" +
		"  cat <<'FAKE_OPENCODE_EOF'\n" +
		exportJSON + "\n" +
		"FAKE_OPENCODE_EOF\n" +
		"  exit " + itoa(exportExit) + "\n" +
		"fi\n" +
		"if [ \"$1\" = \"session\" ] && [ \"$2\" = \"delete\" ]; then\n" +
		"  exit 0\n" +
		"fi\n" +
		"exit 1\n"
	path := filepath.Join(dir, "opencode")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake opencode: %v", err)
	}
	return dir, argvLog
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf []byte
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		return "-" + string(buf)
	}
	return string(buf)
}

// putFakeOpenCodeOnPATH prepends binDir to PATH for the duration of the
// test, restoring the previous PATH afterward via t.Cleanup (t.Setenv
// already does this, but we spell it out here since PATH matters for every
// exec.Command call this test touches).
func putFakeOpenCodeOnPATH(t *testing.T, binDir string) {
	t.Helper()
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDeleteRejectsExportWithMismatchedSessionIDAndNeverDeletes(t *testing.T) {
	binDir, argvLog := writeFakeOpenCode(t, `{"info":{"id":"bad-id"},"messages":[]}`, 0)
	putFakeOpenCodeOnPATH(t, binDir)

	p := New("", t.TempDir())
	err := p.Delete(session.Session{ID: "ses_1", Dir: "/proj"})
	if err == nil {
		t.Fatalf("expected an error for an export whose info.id doesn't match the requested session")
	}

	logged, readErr := os.ReadFile(argvLog)
	if readErr != nil {
		t.Fatalf("read argv log: %v", readErr)
	}
	if strings.Contains(string(logged), "delete") {
		t.Fatalf("expected `opencode session delete` to never be invoked, log = %q", logged)
	}
	if !strings.Contains(string(logged), "export") {
		t.Fatalf("expected `opencode session export` to have been invoked, log = %q", logged)
	}
}

func TestDeleteRejectsMalformedExportJSONAndNeverDeletes(t *testing.T) {
	binDir, argvLog := writeFakeOpenCode(t, `not valid json`, 0)
	putFakeOpenCodeOnPATH(t, binDir)

	p := New("", t.TempDir())
	err := p.Delete(session.Session{ID: "ses_1", Dir: "/proj"})
	if err == nil {
		t.Fatalf("expected an error for malformed export output")
	}

	logged, readErr := os.ReadFile(argvLog)
	if readErr != nil {
		t.Fatalf("read argv log: %v", readErr)
	}
	if strings.Contains(string(logged), "delete") {
		t.Fatalf("expected `opencode session delete` to never be invoked, log = %q", logged)
	}
}

func TestDeleteExportsThenDeletesOnMatchingID(t *testing.T) {
	binDir, argvLog := writeFakeOpenCode(t, `{"info":{"id":"ses_1"},"messages":[{"text":"hello"}]}`, 0)
	putFakeOpenCodeOnPATH(t, binDir)

	// A path that does not exist yet: t.TempDir() itself is pre-created by
	// the testing package with a looser mode (subject to umask) than
	// Delete would ever create a trash dir with, so asserting the 0700 dir
	// permission needs a fresh path for Delete's MkdirAll to actually
	// create.
	trashDir := filepath.Join(t.TempDir(), "opencode-trash")
	p := New("", trashDir)
	if err := p.Delete(session.Session{ID: "ses_1", Dir: "/proj"}); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	logged, err := os.ReadFile(argvLog)
	if err != nil {
		t.Fatalf("read argv log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(logged)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected exactly 2 invocations (export, delete), got %d: %q", len(lines), logged)
	}
	if !strings.HasPrefix(lines[0], "session export") {
		t.Fatalf("expected export invoked first, got %q", lines[0])
	}
	if !strings.Contains(lines[0], "ses_1") {
		t.Fatalf("expected export invoked with the session id, got %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "session delete") {
		t.Fatalf("expected delete invoked second, got %q", lines[1])
	}
	if !strings.Contains(lines[1], "ses_1") {
		t.Fatalf("expected delete invoked with the session id, got %q", lines[1])
	}

	trashFile := filepath.Join(trashDir, "ses_1.json")
	data, err := os.ReadFile(trashFile)
	if err != nil {
		t.Fatalf("expected trash file written: %v", err)
	}
	if !strings.Contains(string(data), "hello") {
		t.Fatalf("expected trash file to hold the full unsanitized export, got %q", data)
	}

	info, err := os.Stat(trashFile)
	if err != nil {
		t.Fatalf("stat trash file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected trash file mode 0600, got %o", perm)
	}
	dirInfo, err := os.Stat(trashDir)
	if err != nil {
		t.Fatalf("stat trash dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("expected trash dir mode 0700, got %o", perm)
	}
}

func TestNewArgvWithNoPromptLaunchesPlainOpenCode(t *testing.T) {
	p := New("", "")
	got := p.NewArgv("")
	want := []string{"opencode"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNewArgvWithPromptSeedsItAsOneArgvElement(t *testing.T) {
	p := New("", "")
	got := p.NewArgv("-weird prompt=with stuff")
	want := []string{"opencode", "--prompt=-weird prompt=with stuff"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
