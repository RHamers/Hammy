package opencode

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
