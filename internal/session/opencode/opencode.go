package opencode

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/RHamers/claudenator/internal/session"
)

const ProviderName = "opencode"
const Label = "OpenCode"

// opTimeout bounds every shell-out to the opencode CLI in Delete/Restore, so
// a hung `opencode serve`/background service can't freeze the whole TUI
// (Update runs these synchronously on the UI goroutine).
const opTimeout = 30 * time.Second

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
	if _, err := os.Stat(p.DBPath); os.IsNotExist(err) {
		// No OpenCode installed on this machine — not an error, just no
		// sessions to show. A real error (corrupt DB, permission denied,
		// unexpected schema) still surfaces below.
		return nil, nil
	}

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

func (p *Provider) ResumeArgv(s session.Session, fork bool, name string) []string {
	if fork {
		return nil
	}
	return []string{"opencode", "--session", s.ID}
}

func (p *Provider) NewArgv(prompt string) []string {
	if prompt == "" {
		return []string{"opencode"}
	}
	return []string{"opencode", "--prompt=" + prompt}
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

// sessionByID looks up one session_v2 row directly by id, applying the same
// top-level/non-archived filters List() uses. ok is false if no such row
// exists (not an error — the caller falls back to another lookup strategy).
func sessionByID(db *sql.DB, id string) (s session.Session, ok bool, err error) {
	var directory string
	var title sql.NullString
	var timeUpdated int64
	err = db.QueryRow(
		`SELECT directory, title, time_updated FROM session_v2 WHERE id = ? AND parent_id IS NULL AND time_archived IS NULL`,
		id,
	).Scan(&directory, &title, &timeUpdated)
	if err == sql.ErrNoRows {
		return session.Session{}, false, nil
	}
	if err != nil {
		return session.Session{}, false, err
	}
	built, err := buildSession(db, id, directory, title.String, timeUpdated)
	if err != nil {
		return session.Session{}, false, err
	}
	return built, true, nil
}

// latestSessionByDirAndTitle finds the most recently updated session_v2 row
// matching dir and title exactly — the fallback Restore uses to locate the
// session OpenCode's import just created when it did not preserve the
// pre-delete ID. The COALESCE(title, empty string) comparison lets this
// match a genuine SQL NULL title when the pre-delete Session's Name was ""
// (buildSession maps NULL -> "", but the literal "" never equals NULL in
// SQL). The parent_id/time_archived filters mirror List() so this can't
// accidentally match a child or archived session sharing the same
// dir/title.
func latestSessionByDirAndTitle(db *sql.DB, dir, title string) (session.Session, error) {
	var id string
	var timeUpdated int64
	err := db.QueryRow(
		`SELECT id, time_updated FROM session_v2
		 WHERE directory = ? AND COALESCE(title, '') = ? AND parent_id IS NULL AND time_archived IS NULL
		 ORDER BY time_updated DESC LIMIT 1`,
		dir, title,
	).Scan(&id, &timeUpdated)
	if err != nil {
		return session.Session{}, fmt.Errorf("opencode: no session found for dir=%q title=%q: %w", dir, title, err)
	}
	return buildSession(db, id, dir, title, timeUpdated)
}

// lookupRestoredSession finds the session OpenCode's import just created.
// It tries s.ID directly first — opencode session import appears to
// preserve the original session ID — and only falls back to the
// dir+title heuristic if that direct lookup finds nothing.
func lookupRestoredSession(db *sql.DB, s session.Session) (session.Session, error) {
	found, ok, err := sessionByID(db, s.ID)
	if err != nil {
		return session.Session{}, fmt.Errorf("opencode: lookup restored session %s: %w", s.ID, err)
	}
	if ok {
		return found, nil
	}
	return latestSessionByDirAndTitle(db, s.Dir, s.Name)
}

// runOpenCode runs `opencode <args...>`, bounded by opTimeout, and returns
// its stdout. On failure the returned error includes stderr (when any was
// captured), since an *exec.ExitError alone only says "exit status 1".
func runOpenCode(ctx context.Context, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "opencode", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, fmt.Errorf("%w: %s", err, msg)
		}
		return out, err
	}
	return out, nil
}

// exportedSession is the shape of `opencode session export`'s stdout:
// {"info": {...}, "messages": [...]}.
type exportedSession struct {
	Info struct {
		ID string `json:"id"`
	} `json:"info"`
	Messages []json.RawMessage `json:"messages"`
}

// Delete exports s's full session content (no --sanitize: a sanitized
// export redacts the title and every message's text, which would make the
// trash file a content-free husk and Restore's dir+title fallback unable
// to ever find a match), validates that the export really is s before
// trashing it, then asks opencode to delete the live session.
//
// opencode session delete also cascades to s's child/sub-agent sessions —
// that is opencode's own documented behavior and is intentional here, not
// an oversight; claudenator does not attempt to detect, warn about, or
// separately export/restore child sessions.
func (p *Provider) Delete(s session.Session) error {
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	out, err := runOpenCode(ctx, "session", "export", s.ID)
	if err != nil {
		return fmt.Errorf("opencode: export %s: %w", s.ID, err)
	}

	var exported exportedSession
	if jsonErr := json.Unmarshal(out, &exported); jsonErr != nil {
		return fmt.Errorf("opencode: export %s: could not parse export output: %w", s.ID, jsonErr)
	}
	if exported.Info.ID != s.ID {
		return fmt.Errorf("opencode: export %s: exported session id %q does not match requested id — refusing to delete the live session", s.ID, exported.Info.ID)
	}

	// The trash file now holds full plaintext conversation content, so it
	// gets tighter permissions than the rest of this codebase's trash
	// writes (0755/0644).
	if err := os.MkdirAll(p.TrashDir, 0o700); err != nil {
		return fmt.Errorf("opencode: create trash dir %s: %w", p.TrashDir, err)
	}
	if err := os.WriteFile(filepath.Join(p.TrashDir, s.ID+".json"), out, 0o600); err != nil {
		return fmt.Errorf("opencode: write trash file for %s: %w", s.ID, err)
	}

	if _, err := runOpenCode(ctx, "session", "delete", s.ID); err != nil {
		return fmt.Errorf("opencode: delete %s: %w", s.ID, err)
	}
	return nil
}

func (p *Provider) Restore(s session.Session) (session.Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	path := filepath.Join(p.TrashDir, s.ID+".json")
	if _, err := runOpenCode(ctx, "session", "import", path, "--directory", s.Dir); err != nil {
		return session.Session{}, fmt.Errorf("opencode: import %s: %w", s.ID, err)
	}

	db, err := p.openReadOnly()
	if err != nil {
		return session.Session{}, fmt.Errorf("opencode: open %s: %w", p.DBPath, err)
	}
	defer db.Close()

	restored, err := lookupRestoredSession(db, s)
	if err != nil {
		return session.Session{}, err
	}

	os.Remove(path)
	return restored, nil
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
