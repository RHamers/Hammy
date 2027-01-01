package ui

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/RHamers/claudenator/internal/resume"
	"github.com/RHamers/claudenator/internal/session"
	"github.com/RHamers/claudenator/internal/trash"
)

type mode int

const (
	modeNormal mode = iota
	modeFilter
	modeBrowse
	modeForkName
	modeHandoverPick
	modeHandoverPrompt
	modeToolPick
)

type focusPane int

const (
	focusList focusPane = iota
	focusPreview
)

type Model struct {
	width         int
	height        int
	all           []session.Session
	visible       []session.Session
	matchKinds    map[string]matchKind
	table         table.Model
	sortCol       SortColumn
	pendingG      bool
	providers     map[string]session.Provider
	findRunning   func(session.Session) (int, bool)
	mode          mode
	filterInput   textinput.Model
	forkNameInput textinput.Model
	forkTarget    session.Session
	forkNameErr   string
	confirm       *confirmState
	err           string
	undoStack     trash.UndoStack
	preview       viewport.Model
	focus         focusPane
	pendingResume *resume.Plan
	launchDir     string
	browseRoot    string
	browseCurrent string
	browseEntries []string
	browseCursor  int

	handoverEntries     []string
	handoverCursor      int
	handoverPicked      string
	handoverPromptInput textarea.Model
	handoverPromptErr   string
	handoverPreview     viewport.Model
	handoverContents    map[string]string

	toolPickKind   toolPickKind
	toolPickCursor int
	newSessionTool string
}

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
	m.visible = append([]session.Session(nil), m.all...)
	sortSessions(m.visible, m.sortCol)
	m.table = table.New(
		table.WithColumns(columns()),
		table.WithRows(rowsFor(m.visible, m.matchKinds)),
		table.WithFocused(true),
	)
	m.filterInput = textinput.New()
	m.filterInput.Prompt = "Filter: "
	m.forkNameInput = textinput.New()
	m.forkNameInput.Prompt = "Name: "
	m.handoverPromptInput = textarea.New()
	m.handoverPromptInput.ShowLineNumbers = false
	m.handoverPromptInput.SetWidth(76)
	m.handoverPromptInput.SetHeight(5)
	m.preview = viewport.New(0, 0)
	m.handoverPreview = viewport.New(0, 0)
	m.width = defaultTermWidth
	m.height = defaultTermHeight
	m.applyBrowserLayout()
	m.refreshPreview()
	return m
}

// applyBrowserLayout resizes the session table and the "last message"
// preview to fit m.width/m.height, called on every window-size change and
// once from New() with the starting default.
func (m *Model) applyBrowserLayout() {
	tableHeight, previewHeight := browserLayout(m.height)
	m.table.SetHeight(tableHeight)
	m.preview.Width = m.width
	m.preview.Height = previewHeight
}

func (m Model) selected() session.Session {
	i := m.table.Cursor()
	if i < 0 || i >= len(m.visible) {
		return session.Session{}
	}
	return m.visible[i]
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if sizeMsg, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = sizeMsg.Width
		m.height = sizeMsg.Height
		m.applyBrowserLayout()
		m.resizeHandoverPanes()
		m.refreshHandoverPreviewContent()
		return m, nil
	}
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if keyMsg.Type != tea.KeyRunes || keyMsg.Alt {
		// Special and alt-modified keys always arrive one per message.
		return m.dispatchKey(keyMsg)
	}
	if m.mode.isTextInput() {
		return m.insertRunes(keyMsg.Runes)
	}
	if keyMsg.Paste {
		// Clipboard text is never a deliberate sequence of commands.
		return m, nil
	}
	return m.replayRunes(keyMsg.Runes)
}

// isTextInput reports whether the mode feeds typed runes to a text input
// rather than treating them as commands.
func (md mode) isTextInput() bool {
	switch md {
	case modeFilter, modeForkName, modeHandoverPrompt:
		return true
	default:
		return false
	}
}

// insertRunes hands runes to the current text-input mode as one message.
// They are always marked as pasted: textinput matches key bindings on the
// message's string form, so an unmarked batch spelling a key name (e.g.
// "left") would move the cursor instead of being inserted.
func (m Model) insertRunes(runes []rune) (tea.Model, tea.Cmd) {
	return m.dispatchKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: runes, Paste: true})
}

// replayRunes dispatches runes to the current command mode one key at a
// time. When keys arrive fast enough (e.g. a quick H, then j/k to pick a
// handover file), bubbletea can batch them into a single KeyMsg, which would
// match no case in the modes' single-key switches and be silently dropped.
func (m Model) replayRunes(runes []rune) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	for i, r := range runes {
		hadConfirm := m.confirm != nil
		next, cmd := m.dispatchKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
		cmds = append(cmds, cmd)
		if isQuit(cmd) {
			break
		}
		if !hadConfirm && m.confirm != nil {
			// The rest was typed before this prompt was ever shown, so
			// it must not be allowed to answer it.
			break
		}
		if rest := runes[i+1:]; len(rest) > 0 && m.mode.isTextInput() {
			next, cmd = m.insertRunes(rest)
			m = next.(Model)
			cmds = append(cmds, cmd)
			break
		}
	}
	return m, tea.Batch(cmds...)
}

// isQuit reports whether cmd is tea.Quit, without running it (a tea.Cmd may
// block or have side effects).
func isQuit(cmd tea.Cmd) bool {
	return cmd != nil && reflect.ValueOf(cmd).Pointer() == reflect.ValueOf(tea.Quit).Pointer()
}

func (m Model) dispatchKey(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeFilter:
		return m.updateFilterMode(keyMsg)
	case modeBrowse:
		return m.updateBrowseMode(keyMsg)
	case modeForkName:
		return m.updateForkNameMode(keyMsg)
	case modeHandoverPick:
		return m.updateHandoverPickMode(keyMsg)
	case modeHandoverPrompt:
		return m.updateHandoverPromptMode(keyMsg)
	case modeToolPick:
		return m.updateToolPickMode(keyMsg)
	default:
		return m.updateNormalMode(keyMsg)
	}
}

func (m *Model) refreshVisible() {
	visible, kinds := applyFilter(m.all, m.filterInput.Value())
	sortSessions(visible, m.sortCol)
	sort.SliceStable(visible, func(i, j int) bool {
		return kinds[visible[i].ID] < kinds[visible[j].ID]
	})
	m.visible = visible
	m.matchKinds = kinds
	m.table.SetRows(rowsFor(m.visible, m.matchKinds))
	// table.SetRows only clamps the cursor downward when it overshoots the
	// new row count; it never pulls a cursor that's gone negative (e.g.
	// after the list emptied out) back up once rows reappear. Re-clamp
	// explicitly so selected() keeps working after delete/undo cycles.
	m.table.SetCursor(m.table.Cursor())
	m.refreshPreview()
}

func (m *Model) refreshPreview() {
	m.preview.SetContent(m.selected().LastMessage)
}

func (m Model) updateFilterMode(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch keyMsg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEnter:
		m.mode = modeNormal
		return m, nil
	case tea.KeyEsc:
		m.filterInput.SetValue("")
		m.mode = modeNormal
		m.refreshVisible()
		return m, nil
	}
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(keyMsg)
	m.refreshVisible()
	return m, cmd
}

func (m Model) updateNormalMode(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.confirm != nil {
		return m.updateConfirm(keyMsg)
	}

	m.err = ""

	key := keyMsg.String()
	wasPendingG := m.pendingG
	m.pendingG = false

	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "j", "down":
		if m.focus == focusPreview {
			m.preview.LineDown(1)
		} else {
			m.table.MoveDown(1)
			m.refreshPreview()
		}
	case "k", "up":
		if m.focus == focusPreview {
			m.preview.LineUp(1)
		} else {
			m.table.MoveUp(1)
			m.refreshPreview()
		}
	case "g":
		if wasPendingG {
			m.table.GotoTop()
			m.refreshPreview()
		} else {
			m.pendingG = true
		}
	case "G":
		m.table.GotoBottom()
		m.refreshPreview()
	case "h":
		m.focus = focusList
	case "l":
		m.focus = focusPreview
	case "s":
		m.sortCol = m.sortCol.Next()
		sortSessions(m.visible, m.sortCol)
		sort.SliceStable(m.visible, func(i, j int) bool {
			return m.matchKinds[m.visible[i].ID] < m.matchKinds[m.visible[j].ID]
		})
		m.table.SetRows(rowsFor(m.visible, m.matchKinds))
		m.refreshPreview()
	case "/", "f":
		m.mode = modeFilter
		m.filterInput.Focus()
	case "d":
		return m.beginDelete()
	case "u":
		return m.undo()
	case "enter":
		return m.beginResume()
	case "F":
		return m.beginFork()
	case "n":
		return m.beginBrowse()
	}
	return m, nil
}

func (m Model) beginResume() (tea.Model, tea.Cmd) {
	sel := m.selected()
	if sel.ID == "" {
		return m, nil
	}
	provider, ok := m.providers[sel.Provider]
	if !ok {
		m.err = fmt.Sprintf("no provider registered for %q", sel.Provider)
		return m, nil
	}
	plan, err := resume.Prepare(sel, provider, m.findRunning, false, "")
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	m.err = ""
	if plan.ConflictPID != 0 {
		m.confirm = &confirmState{kind: confirmResumeConflict, target: sel, pid: plan.ConflictPID, plan: plan}
		return m, nil
	}
	m.pendingResume = plan
	return m, tea.Quit
}

func (m Model) PendingResume() *resume.Plan {
	return m.pendingResume
}

func (m Model) beginDelete() (tea.Model, tea.Cmd) {
	sel := m.selected()
	if sel.ID == "" {
		return m, nil // empty list, nothing to delete
	}
	if pid, running := m.findRunning(sel); running {
		m.err = fmt.Sprintf("session %s is running (pid %d) — cannot delete", sel.ID, pid)
		return m, nil
	}
	m.err = ""
	m.confirm = &confirmState{kind: confirmDelete, target: sel}
	return m, nil
}

func (m Model) undo() (tea.Model, tea.Cmd) {
	s, ok := m.undoStack.Pop()
	if !ok {
		return m, nil
	}
	provider, ok := m.providers[s.Provider]
	if !ok {
		m.err = fmt.Sprintf("no provider registered for %q", s.Provider)
		m.undoStack.Push(s)
		return m, nil
	}
	restored, err := provider.Restore(s)
	if err != nil {
		// Restore failed — put s back on the stack so the user can retry
		// with another 'u' instead of losing the undo permanently.
		m.undoStack.Push(s)
		m.err = err.Error()
		return m, nil
	}
	m.all = append(m.all, restored)
	m.refreshVisible()
	return m, nil
}

func (m Model) updateConfirm(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if keyMsg.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}
	if keyMsg.Type == tea.KeyEsc {
		m.confirm = nil
		return m, nil
	}
	switch keyMsg.String() {
	case "y":
		c := *m.confirm
		m.confirm = nil
		switch c.kind {
		case confirmDelete:
			return m.performDelete(c.target)
		case confirmResumeConflict:
			m.pendingResume = c.plan
			return m, tea.Quit
		}
	case "n":
		m.confirm = nil
	}
	return m, nil
}

func (m Model) performDelete(s session.Session) (tea.Model, tea.Cmd) {
	provider, ok := m.providers[s.Provider]
	if !ok {
		m.err = fmt.Sprintf("no provider registered for %q", s.Provider)
		return m, nil
	}
	if err := provider.Delete(s); err != nil {
		m.err = err.Error()
		return m, nil
	}
	m.all = removeByID(m.all, s.ID)
	m.undoStack.Push(s)
	m.refreshVisible()
	return m, nil
}

func removeByID(sessions []session.Session, id string) []session.Session {
	result := make([]session.Session, 0, len(sessions))
	for _, s := range sessions {
		if s.ID != id {
			result = append(result, s)
		}
	}
	return result
}

func (m Model) View() string {
	if m.mode == modeBrowse {
		return m.browseView()
	}
	if m.mode == modeForkName {
		return m.forkNameView()
	}
	if m.mode == modeHandoverPick {
		return m.handoverPickView()
	}
	if m.mode == modeHandoverPrompt {
		return m.handoverPromptView()
	}
	if m.mode == modeToolPick {
		return m.toolPickView()
	}

	view := m.table.View() + "\n" + m.preview.View()

	if m.mode == modeFilter {
		view += "\n" + m.filterInput.View()
	}

	if m.err != "" {
		view += "\n" + m.err
	}

	if m.confirm != nil {
		switch m.confirm.kind {
		case confirmDelete:
			view += "\n" + fmt.Sprintf("Delete session in %s? (y/n)", m.confirm.target.Dir)
		case confirmResumeConflict:
			view += "\n" + fmt.Sprintf("Session already running in %s (pid %d) — attach anyway? (y/n)", m.confirm.target.Dir, m.confirm.pid)
		}
	} else {
		view += "\n" + footer(m.mode)
	}

	return view
}
