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
