package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/RHamers/claudenator/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func testSessions() []session.Session {
	now := time.Now()
	return []session.Session{
		{ID: "a", Provider: "claude-code", Dir: "/z-dir", Branch: "main", LastActive: now},
		{ID: "b", Provider: "claude-code", Dir: "/a-dir", Branch: "zzz", LastActive: now.Add(-time.Hour)},
	}
}

func newTestModel() Model {
	providers := map[string]session.Provider{}
	findRunning := func(session.Session) (int, bool) { return 0, false }
	return New(testSessions(), providers, findRunning, "/tmp")
}

func pressRune(m Model, r rune) Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	return updated.(Model)
}

func TestNewSortsByLastActiveDescendingByDefault(t *testing.T) {
	m := newTestModel()
	if m.visible[0].ID != "a" {
		t.Fatalf("expected most recent session (a) first, got %q", m.visible[0].ID)
	}
}

func TestNavigationDownMovesCursor(t *testing.T) {
	m := newTestModel()
	m = pressRune(m, 'j')
	if m.table.Cursor() != 1 {
		t.Fatalf("expected cursor 1, got %d", m.table.Cursor())
	}
}

func TestNavigationUpMovesCursorBack(t *testing.T) {
	m := newTestModel()
	m = pressRune(m, 'j')
	m = pressRune(m, 'k')
	if m.table.Cursor() != 0 {
		t.Fatalf("expected cursor 0, got %d", m.table.Cursor())
	}
}

func TestGGJumpsToTop(t *testing.T) {
	m := newTestModel()
	m = pressRune(m, 'j') // move to 1
	m = pressRune(m, 'g')
	m = pressRune(m, 'g')
	if m.table.Cursor() != 0 {
		t.Fatalf("expected cursor 0 after gg, got %d", m.table.Cursor())
	}
}

func TestCapitalGJumpsToBottom(t *testing.T) {
	m := newTestModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	m = updated.(Model)
	if m.table.Cursor() != 1 {
		t.Fatalf("expected cursor 1 after G, got %d", m.table.Cursor())
	}
}

func TestSortCyclesToDirThenBranchThenBack(t *testing.T) {
	m := newTestModel()

	m = pressRune(m, 's') // Dir ascending
	if m.visible[0].Dir != "/a-dir" {
		t.Fatalf("after first sort, expected /a-dir first, got %q", m.visible[0].Dir)
	}

	m = pressRune(m, 's') // Branch ascending
	if m.visible[0].Branch != "main" {
		t.Fatalf("after second sort, expected main first, got %q", m.visible[0].Branch)
	}

	m = pressRune(m, 's') // back to LastActive descending
	if m.visible[0].ID != "a" {
		t.Fatalf("after third sort, expected a first again, got %q", m.visible[0].ID)
	}
}

func TestRowsForShowsRunningIndicatorOnlyForRunningSessions(t *testing.T) {
	sessions := []session.Session{
		{ID: "a", Dir: "/dir-a", Running: true},
		{ID: "b", Dir: "/dir-b", Running: false},
	}
	rows := rowsFor(sessions, nil)
	if rows[0][0] == "" {
		t.Fatalf("expected running session to have a non-empty indicator, got row %+v", rows[0])
	}
	if rows[1][0] != "" {
		t.Fatalf("expected non-running session to have an empty indicator, got %q", rows[1][0])
	}
}

func TestRowsForPrefersNameOverFirstMessageWhenSet(t *testing.T) {
	sessions := []session.Session{
		{ID: "a", Dir: "/dir-a", FirstMessage: "please refactor this function", Name: "auth-refactor"},
		{ID: "b", Dir: "/dir-b", FirstMessage: "short prompt"},
	}
	rows := rowsFor(sessions, nil)
	if rows[0][6] != "auth-refactor" {
		t.Fatalf("expected named session to show its name, got %q", rows[0][6])
	}
	if rows[1][6] != "short prompt" {
		t.Fatalf("expected unnamed session to fall back to first message, got %q", rows[1][6])
	}
}

func TestRowsForShowsMatchBadge(t *testing.T) {
	sessions := []session.Session{{ID: "a", Dir: "/dir-a"}, {ID: "b", Dir: "/dir-b"}}
	kinds := map[string]matchKind{"a": matchName}
	rows := rowsFor(sessions, kinds)
	if rows[0][2] != "name" || rows[1][2] != "" {
		t.Fatalf("unexpected badges: %q / %q", rows[0][2], rows[1][2])
	}
}

func TestFilterTierOrderSurvivesSortColumn(t *testing.T) {
	now := time.Now()
	sessions := []session.Session{
		{ID: "fuzzy", Dir: "/aaa-fuzzy", LastMessage: "MM /other/apps", LastActive: now},
		{ID: "name", Dir: "/zzz-name", Name: "MMOA", LastActive: now.Add(-3 * time.Hour)},
		{ID: "text", Dir: "/mmm-text", LastMessage: "MMOA notes", LastActive: now.Add(-2 * time.Hour)},
	}
	m := New(sessions, nil, func(session.Session) (int, bool) { return 0, false }, "/tmp")
	m = pressRune(m, '/')
	m = pressRunes(m, "MMOA")
	if m.visible[0].ID != "name" {
		t.Fatalf("expected name match first, got %s", m.visible[0].ID)
	}
	m = pressKey(m, tea.KeyEnter)
	m = pressRune(m, 's') // Dir ascending; tier must still win
	if m.visible[0].ID != "name" {
		t.Fatalf("expected name match to remain first after sort, got %s", m.visible[0].ID)
	}
}

func TestQKeyQuitsWithoutSettingPendingResume(t *testing.T) {
	m := newTestModel()
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = updated.(Model)

	if cmd == nil {
		t.Fatalf("expected a non-nil tea.Cmd (tea.Quit) when pressing q")
	}
	if m.PendingResume() != nil {
		t.Fatalf("expected quitting not to set a pending resume")
	}
}

func TestRowsForShowsFirstMessageSummaryTruncated(t *testing.T) {
	sessions := []session.Session{
		{ID: "a", Dir: "/dir-a", FirstMessage: "please refactor this very long function so it reads cleanly end to end"},
		{ID: "b", Dir: "/dir-b", FirstMessage: "short prompt"},
	}
	rows := rowsFor(sessions, nil)
	if got := rows[0][6]; len([]rune(got)) != 40 || got[len(got)-3:] != "…" {
		t.Fatalf("expected long first message truncated to 40 runes with ellipsis, got %q (len %d)", got, len([]rune(got)))
	}
	if rows[1][6] != "short prompt" {
		t.Fatalf("expected short first message unchanged, got %q", rows[1][6])
	}
}

func TestNewModelDefaultsToAnEightyByTwentyFourLayout(t *testing.T) {
	m := newTestModel()
	_, wantPreview := browserLayout(defaultTermHeight)
	if m.preview.Width != defaultTermWidth {
		t.Fatalf("expected default preview width %d, got %d", defaultTermWidth, m.preview.Width)
	}
	if m.preview.Height != wantPreview {
		t.Fatalf("expected default preview height %d, got %d", wantPreview, m.preview.Height)
	}
}

func TestWindowSizeMsgResizesTableAndPreview(t *testing.T) {
	m := newTestModel()
	// table.Model.Height() subtracts a constant header-row count from
	// whatever SetHeight was given, so compare the *change* in table
	// height against the change browserLayout itself reports, rather
	// than reproducing that header-height constant here.
	baselineTableHeight := m.table.Height()
	baselineWantTable, _ := browserLayout(defaultTermHeight)

	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updated.(Model)
	if m.width != 100 || m.height != 40 {
		t.Fatalf("expected width/height (100, 40), got (%d, %d)", m.width, m.height)
	}
	if m.preview.Width != 100 {
		t.Fatalf("expected preview width 100, got %d", m.preview.Width)
	}
	wantTable, wantPreview := browserLayout(40)
	if m.preview.Height != wantPreview {
		t.Fatalf("expected preview height %d, got %d", wantPreview, m.preview.Height)
	}
	gotDelta := m.table.Height() - baselineTableHeight
	wantDelta := wantTable - baselineWantTable
	if gotDelta != wantDelta {
		t.Fatalf("expected table height to grow by %d, grew by %d", wantDelta, gotDelta)
	}
}

func TestNavigationOnEmptyListDoesNotPanic(t *testing.T) {
	providers := map[string]session.Provider{}
	findRunning := func(session.Session) (int, bool) { return 0, false }
	m := New(nil, providers, findRunning, "/tmp")
	m = pressRune(m, 'j')
	m = pressRune(m, 'k')
	_ = m.selected() // must not panic
}

// sendRunes delivers s as one multi-rune KeyMsg, the way bubbletea reports
// fast typing (paste false) or a bracketed clipboard paste (paste true).
func sendRunes(m Model, s string, paste bool) (Model, tea.Cmd) {
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s), Paste: paste})
	return updated.(Model), cmd
}

func TestMultiRuneInputReachesTextInputsIntact(t *testing.T) {
	modes := []struct {
		name  string
		enter func(t *testing.T) Model
		value func(Model) string
	}{
		{
			name:  "filter",
			enter: func(t *testing.T) Model { return pressRune(newTestModel(), '/') },
			value: func(m Model) string { return m.filterInput.Value() },
		},
		{
			name: "fork name",
			enter: func(t *testing.T) Model {
				m, _, _ := newDeleteTestModel(t)
				return pressRune(m, 'F')
			},
			value: func(m Model) string { return m.forkNameInput.Value() },
		},
		{
			name: "handover prompt",
			enter: func(t *testing.T) Model {
				m, _ := newBrowseTestModel(t)
				m, _ = enterHandoverPromptMode(pressRune(m, 'n'))
				return m
			},
			value: func(m Model) string { return m.handoverPromptInput.Value() },
		},
	}
	// "left" is also the name of a key the text input binds to cursor
	// movement; typed as runes it must still land as text.
	for _, text := range []string{"hello", "left"} {
		for _, paste := range []bool{false, true} {
			for _, mode := range modes {
				t.Run(fmt.Sprintf("%s/%s/paste=%v", mode.name, text, paste), func(t *testing.T) {
					m, _ := sendRunes(mode.enter(t), text, paste)
					if got := mode.value(m); got != text {
						t.Fatalf("expected input %q, got %q", text, got)
					}
				})
			}
		}
	}
}

func TestBatchEnteringTextModeForwardsRemainingRunes(t *testing.T) {
	m, _ := sendRunes(newTestModel(), "j/hello", false)
	if m.mode != modeFilter {
		t.Fatalf("expected modeFilter, got %v", m.mode)
	}
	if got := m.filterInput.Value(); got != "hello" {
		t.Fatalf("expected filter %q, got %q", "hello", got)
	}
}

func TestBatchedDYDoesNotBypassDeleteConfirm(t *testing.T) {
	m, _, _ := newDeleteTestModel(t)
	before := len(m.all)
	m, _ = sendRunes(m, "dy", false)
	if len(m.all) != before {
		t.Fatal("batched dy deleted a session without a visible confirmation")
	}
	if m.confirm == nil || m.confirm.kind != confirmDelete {
		t.Fatalf("expected delete confirm to still be showing, got %+v", m.confirm)
	}
	// Once the prompt has been shown, a separate y still confirms.
	m = pressRune(m, 'y')
	if len(m.all) != before-1 {
		t.Fatal("expected a separate y to confirm the delete")
	}
}

func TestPasteIsIgnoredInNormalMode(t *testing.T) {
	// A single pasted rune must be ignored as well as a longer paste.
	for _, text := range []string{"dy", "d", "q"} {
		m, _, _ := newDeleteTestModel(t)
		before := len(m.all)
		m, cmd := sendRunes(m, text, true)
		if len(m.all) != before || m.confirm != nil || cmd != nil {
			t.Fatalf("paste %q acted as commands: sessions %d -> %d, confirm %+v", text, before, len(m.all), m.confirm)
		}
	}
}

func TestPasteDoesNotAnswerOpenDeleteConfirm(t *testing.T) {
	m, _, _ := newDeleteTestModel(t)
	before := len(m.all)
	m = pressRune(m, 'd')
	m, _ = sendRunes(m, "y", true)
	if len(m.all) != before || m.confirm == nil {
		t.Fatal("pasted y answered the delete confirm")
	}
}

func TestBatchStopsAtQuit(t *testing.T) {
	m, cmd := sendRunes(newTestModel(), "jqk", false)
	if cmd == nil {
		t.Fatal("expected tea.Quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected tea.Quit")
	}
	if m.table.Cursor() != 1 {
		t.Fatalf("expected keys after q to be discarded, cursor at %d", m.table.Cursor())
	}
}
