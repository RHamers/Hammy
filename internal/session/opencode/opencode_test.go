package opencode

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/RHamers/claudenator/internal/session"
)

type fixtureSession struct {
	id, directory, title string
	timeUpdated           int64
	timeArchived          *int64
	parentID              *string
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
