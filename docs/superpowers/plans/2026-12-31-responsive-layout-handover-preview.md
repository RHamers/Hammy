# Responsive Layout + Handover Preview Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the TUI react to the real terminal size instead of rendering fixed-size panels, and use that to show a picked handover file's markdown content beside the prompt box when starting a new session from it (GitHub issue #11).

**Architecture:** Add `width`/`height` fields to `ui.Model`, fed by `tea.WindowSizeMsg` (currently dropped entirely by `Update`), and a small set of pure layout functions that turn those two numbers into concrete pane sizes. Wire those sizes into the existing `bubbles` components (`table`, `viewport`, `textarea`) via their own `SetWidth`/`SetHeight` methods. Render handover file content with `glamour` into a second `viewport.Model` shown beside the file-picker list and beside the prompt box, reusing the session browser's existing list+preview pattern.

**Tech Stack:** Go, `github.com/charmbracelet/bubbletea`, `bubbles` (`table`, `viewport`, `textarea`), `lipgloss`, new dependency `github.com/charmbracelet/glamour`.

**Spec:** `docs/superpowers/specs/2026-12-31-responsive-layout-handover-preview-design.md`

## Global Constraints

- View-layer only: no change to `resume.Plan`, `session.Provider`, or how `composeHandoverPrompt`/argv construction works.
- Keep the single `tea.WithAltScreen()` program in `main.go`; no change there.
- New dependency `github.com/charmbracelet/glamour`; render at the pane's *current* width (re-wrap after a resize), using `glamour.WithAutoStyle()` so it respects the terminal's own color profile rather than forcing dark/light.
- The handover-prompt screen splits into two panes only when a file was actually picked (`handoverPicked != ""`); otherwise it stays the single centered box it is today. There is no third "split with an empty pane" state.
- Before any `tea.WindowSizeMsg` arrives (e.g. in every existing test, which never sends one), the model behaves as if the terminal is 80×24 — existing tests assert on content, not exact layout, so this default must keep them passing unmodified.
- Table *column* widths (`columns()` in `model.go`) are out of scope; only the table's height becomes responsive.

## Review Focus

- A terminal resized to something tiny (or a pathological/negative value) must never drive a pane's width or height to zero or below — every layout function clamps to a floor. (Task 1)
- A handover file that can no longer be read when its content is loaded (deleted between `List` and `Read`, a race rather than a true edge case since handover files can be cleaned up by other tooling) must not crash the file-picker — it shows an empty preview for that one entry instead. (Task 5)
- Pressing the handover-preview scroll keys on the compose-prompt screen when no file was picked (the common "(none)" / no-handovers-exist path) must do nothing, not panic on an unsized viewport. (Task 6)
- Markdown rendering must not panic on empty content (an empty handover file, or no file picked) or on a pane too narrow to be useful — it clamps the width and falls back to raw text if `glamour` itself errors. (Task 4)
- A `tea.WindowSizeMsg` arriving while the handover picker or the compose-prompt screen is on screen (a live terminal resize mid-flow) must resize the panes without losing the file-picker's cursor position or any text already typed into the prompt. (Tasks 5 and 6)

---

### Task 1: Pure layout functions

**Files:**
- Create: `internal/ui/layout.go`
- Test: `internal/ui/layout_test.go`

**Interfaces:**
- Produces: `browserLayout(termHeight int) (tableHeight, previewHeight int)`, `handoverPickLayout(termWidth, longestEntryLen int) (listWidth, previewWidth int)`, `handoverPromptLayout(termWidth int) (promptWidth, previewWidth int)`, `handoverPaneHeight(termHeight int) int`, and the constants `defaultTermWidth = 80`, `defaultTermHeight = 24`. Later tasks call these with live or default terminal dimensions and apply the results to `bubbles` components — none of this task's functions touch `Model`.

- [ ] **Step 1: Write the failing tests**

```go
package ui

import "testing"

func TestBrowserLayoutSplitsAvailableHeightTablePriorityFirst(t *testing.T) {
	cases := []struct {
		termHeight                  int
		wantTable, wantPreview int
	}{
		{24, 16, 5},
		{100, 73, 24},
		{10, 5, 3},   // below both floors: floors win even though they overlap
		{0, 5, 3},
	}
	for _, c := range cases {
		gotTable, gotPreview := browserLayout(c.termHeight)
		if gotTable != c.wantTable || gotPreview != c.wantPreview {
			t.Fatalf("browserLayout(%d) = (%d, %d), want (%d, %d)", c.termHeight, gotTable, gotPreview, c.wantTable, c.wantPreview)
		}
	}
}

func TestHandoverPickLayoutWidensListForLongEntriesAndFloorsPreview(t *testing.T) {
	cases := []struct {
		termWidth, longest           int
		wantList, wantPreview int
	}{
		{80, 10, 20, 58},
		{40, 30, 34, 20},
	}
	for _, c := range cases {
		gotList, gotPreview := handoverPickLayout(c.termWidth, c.longest)
		if gotList != c.wantList || gotPreview != c.wantPreview {
			t.Fatalf("handoverPickLayout(%d, %d) = (%d, %d), want (%d, %d)", c.termWidth, c.longest, gotList, gotPreview, c.wantList, c.wantPreview)
		}
	}
}

func TestHandoverPromptLayoutClampsPromptWidthAndFloorsPreview(t *testing.T) {
	cases := []struct {
		termWidth                    int
		wantPrompt, wantPreview int
	}{
		{90, 30, 58},
		{30, 30, 20},
		{300, 60, 238},
	}
	for _, c := range cases {
		gotPrompt, gotPreview := handoverPromptLayout(c.termWidth)
		if gotPrompt != c.wantPrompt || gotPreview != c.wantPreview {
			t.Fatalf("handoverPromptLayout(%d) = (%d, %d), want (%d, %d)", c.termWidth, gotPrompt, gotPreview, c.wantPrompt, c.wantPreview)
		}
	}
}

func TestHandoverPaneHeightFloorsOnTinyOrNegativeInput(t *testing.T) {
	cases := []struct{ termHeight, want int }{
		{24, 21},
		{3, 3},
		{-5, 3},
	}
	for _, c := range cases {
		if got := handoverPaneHeight(c.termHeight); got != c.want {
			t.Fatalf("handoverPaneHeight(%d) = %d, want %d", c.termHeight, got, c.want)
		}
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/ui/... -run 'TestBrowserLayout|TestHandoverPickLayout|TestHandoverPromptLayout|TestHandoverPaneHeight' -v`
Expected: FAIL with "undefined: browserLayout" (and the other three functions).

- [ ] **Step 3: Implement the layout functions in `internal/ui/layout.go`**

```go
package ui

const (
	defaultTermWidth  = 80
	defaultTermHeight = 24

	minTableRows     = 5
	minPreviewHeight = 3
	chromeLines      = 3 // header/footer/error line(s) View() renders outside the table+preview block

	minHandoverListWidth    = 20
	minHandoverPreviewWidth = 20
	handoverGutter          = 2

	minPromptWidth = 30
	maxPromptWidth = 60
)
```

Give each function the exact clamping behavior the tests above pin: `browserLayout` splits `termHeight - chromeLines` giving the preview a quarter of that (floored at `minPreviewHeight`) and the table the rest (floored at `minTableRows`, even if that makes the two floors overlap on a tiny terminal — never go negative). `handoverPickLayout` sizes the list column to `longestEntryLen + 4` (room for the cursor marker and padding), floored at `minHandoverListWidth`, and gives the preview column what's left of `termWidth` after the list column and `handoverGutter`, floored at `minHandoverPreviewWidth`. `handoverPromptLayout` sizes the prompt column to a third of `termWidth`, clamped to `[minPromptWidth, maxPromptWidth]`, and gives the preview column what's left after `handoverGutter`, floored at `minHandoverPreviewWidth`. `handoverPaneHeight` is `termHeight - chromeLines`, floored at `minPreviewHeight`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/ui/... -run 'TestBrowserLayout|TestHandoverPickLayout|TestHandoverPromptLayout|TestHandoverPaneHeight' -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/ui/layout.go internal/ui/layout_test.go
git commit -m "feat: add pure layout functions for responsive panes"
```

---

### Task 2: Window-size plumbing for the session browser

**Files:**
- Modify: `internal/ui/model.go`
- Test: `internal/ui/model_test.go`

**Interfaces:**
- Consumes: `browserLayout`, `defaultTermWidth`, `defaultTermHeight` (Task 1).
- Produces: `Model.width`, `Model.height int` fields; `(m *Model) applyBrowserLayout()`, which resizes `m.table` (height only) and `m.preview` (width and height) from `m.width`/`m.height`. `New()` now calls this with the defaults so a model never built from a real `tea.Program` still renders sanely.

- [ ] **Step 1: Write the failing tests**

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/ui/... -run 'TestNewModelDefaultsToAnEightyByTwentyFourLayout|TestWindowSizeMsgResizesTableAndPreview' -v`
Expected: FAIL (fields don't exist / resize never happens).

- [ ] **Step 3: Add `width`, `height` to `Model` and implement `applyBrowserLayout`**

Add `width, height int` to the `Model` struct. In `New()`, after the existing `m.preview = viewport.New(80, 6)` line (replace it — see below), set `m.width = defaultTermWidth`, `m.height = defaultTermHeight`, then call `m.applyBrowserLayout()`. Replace `m.preview = viewport.New(80, 6)` with `m.preview = viewport.New(0, 0)` (sized immediately after by `applyBrowserLayout`).

```go
// applyBrowserLayout resizes the session table and the "last message"
// preview to fit m.width/m.height, called on every window-size change and
// once from New() with the starting default.
func (m *Model) applyBrowserLayout() {
	tableHeight, previewHeight := browserLayout(m.height)
	m.table.SetHeight(tableHeight)
	m.preview.Width = m.width
	m.preview.Height = previewHeight
}
```

- [ ] **Step 4: Handle `tea.WindowSizeMsg` in `Update`**

At the top of `Update`, before the existing `keyMsg, ok := msg.(tea.KeyMsg)` line:

```go
if sizeMsg, ok := msg.(tea.WindowSizeMsg); ok {
	m.width = sizeMsg.Width
	m.height = sizeMsg.Height
	m.applyBrowserLayout()
	return m, nil
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/ui/... -v`
Expected: PASS (full package — this touches `Update`, so re-run everything, not just the two new tests).

- [ ] **Step 6: Commit**

```bash
git add internal/ui/model.go internal/ui/model_test.go
git commit -m "feat: resize table/preview from the real terminal size"
```

---

### Task 3: Read a handover file's contents

**Files:**
- Modify: `internal/handover/handover.go`
- Test: `internal/handover/handover_test.go`

**Interfaces:**
- Produces: `handover.Read(dir, relPath string) (string, error)` — reads the file at `filepath.Join(dir, relPath)` (the same `relPath` shape `List` returns, e.g. `.claudenator/handovers/abc123.md`).

- [ ] **Step 1: Write the failing tests**

```go
func TestReadReturnsFileContents(t *testing.T) {
	dir := t.TempDir()
	hdir := filepath.Join(dir, ".claudenator", "handovers")
	if err := os.MkdirAll(hdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hdir, "a.md"), []byte("# hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := handover.Read(dir, filepath.Join(".claudenator", "handovers", "a.md"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "# hello\n" {
		t.Fatalf("got %q", got)
	}
}

func TestReadReturnsErrorForMissingFile(t *testing.T) {
	_, err := handover.Read(t.TempDir(), filepath.Join(".claudenator", "handovers", "missing.md"))
	if err == nil {
		t.Fatal("expected an error for a missing file")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/handover/... -run 'TestRead' -v`
Expected: FAIL with "undefined: handover.Read"

- [ ] **Step 3: Implement `Read(dir, relPath string) (string, error)` in `internal/handover/handover.go`**

```go
func Read(dir, relPath string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, relPath))
	if err != nil {
		return "", err
	}
	return string(data), nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/handover/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/handover/handover.go internal/handover/handover_test.go
git commit -m "feat: add handover.Read for loading a handover file's contents"
```

---

### Task 4: Markdown rendering

**Files:**
- Modify: `go.mod`, `go.sum`
- Create: `internal/ui/markdown.go`
- Test: `internal/ui/markdown_test.go`

**Interfaces:**
- Produces: `renderMarkdown(content string, width int) string` — renders `content` as markdown wrapped to `width` columns; on any rendering error, or a `width` below a usable minimum, falls back to returning `content` unchanged (never panics, never returns an error).

- [ ] **Step 1: Add the dependency**

Run: `go get github.com/charmbracelet/glamour@latest && go mod tidy`

- [ ] **Step 2: Write the failing tests**

```go
package ui

import (
	"strings"
	"testing"
)

func TestRenderMarkdownStripsHeadingSyntaxButKeepsText(t *testing.T) {
	out := renderMarkdown("# Title\n\nBody text", 40)
	if !strings.Contains(out, "Title") || !strings.Contains(out, "Body text") {
		t.Fatalf("expected rendered output to contain the heading and body text, got %q", out)
	}
	if strings.Contains(out, "# Title") {
		t.Fatalf("expected markdown heading syntax to be stripped, got %q", out)
	}
}

func TestRenderMarkdownOnEmptyContentDoesNotPanic(t *testing.T) {
	_ = renderMarkdown("", 40)
}

func TestRenderMarkdownOnNarrowOrZeroWidthDoesNotPanic(t *testing.T) {
	_ = renderMarkdown("some text", 0)
	_ = renderMarkdown("some text", -5)
}
```

- [ ] **Step 3: Run tests to verify they fail**

Run: `go test ./internal/ui/... -run TestRenderMarkdown -v`
Expected: FAIL with "undefined: renderMarkdown"

- [ ] **Step 4: Implement `renderMarkdown(content string, width int) string` in `internal/ui/markdown.go`**

```go
package ui

import "github.com/charmbracelet/glamour"

// minMarkdownWidth is the floor renderMarkdown clamps width to, so glamour
// never gets asked to wrap to zero or negative columns.
const minMarkdownWidth = 10

func renderMarkdown(content string, width int) string {
	if width < minMarkdownWidth {
		width = minMarkdownWidth
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithAutoStyle(),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return content
	}
	out, err := renderer.Render(content)
	if err != nil {
		return content
	}
	return out
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/ui/... -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/ui/markdown.go internal/ui/markdown_test.go
git commit -m "feat: render handover markdown with glamour"
```

---

### Task 5: Handover-picker screen gets a live split preview

**Files:**
- Modify: `internal/ui/model.go`, `internal/ui/handover.go`
- Test: `internal/ui/handover_test.go`

**Interfaces:**
- Consumes: `handover.Read` (Task 3), `renderMarkdown`, `handoverPickLayout`, `handoverPaneHeight` (Tasks 1/4).
- Produces: `Model.handoverPreview viewport.Model`, `Model.handoverContents map[string]string` fields; `loadHandoverContents(dir string, entries []string) map[string]string`; `longestEntryLabelLen(entries []string) int`; `(m *Model) resizeHandoverPanes()` (mode-aware: sizes `handoverPreview`, and — once Task 6 extends it — `handoverPromptInput`); `(m *Model) refreshHandoverPreviewContent()` (mode-aware: sets `handoverPreview`'s content; Task 6 adds the `modeHandoverPrompt` case). Both are switches on `m.mode` with a `modeHandoverPick` case added here and a no-op default, so calling them outside handover modes is always safe.

- [ ] **Step 1: Write the failing tests**

```go
func TestHandoverPickViewShowsPreviewOfHighlightedFile(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	// Plain body text, deliberately avoiding markdown heading syntax, so
	// the assertion below doesn't depend on how glamour's active style
	// happens to render a heading.
	if err := os.WriteFile(filepath.Join(root, ".claudenator", "handovers", "abc123.md"), []byte("distinctive handover body text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}) // onto abc123.md
	m = updated.(Model)

	view := m.handoverPickView()
	if !strings.Contains(view, "distinctive handover body text") {
		t.Fatalf("expected preview of highlighted file's content, got %q", view)
	}
}

func TestHandoverPickViewShowsNoPreviewForNoneOption(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	if err := os.WriteFile(filepath.Join(root, ".claudenator", "handovers", "abc123.md"), []byte("distinctive handover body text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	// cursor stays on "(none)" (index 0)

	if strings.Contains(m.handoverPreview.View(), "distinctive handover body text") {
		t.Fatalf("expected no file content previewed while on \"(none)\", got %q", m.handoverPreview.View())
	}
}

func TestHandoverContentsLoadedUpFrontWithEmptyFallbackOnReadError(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)

	if m.handoverContents[m.handoverEntries[0]] == "" {
		t.Fatal("expected content loaded for the one real entry")
	}
	// Simulate a file that vanished between List and Read.
	m.handoverEntries = append(m.handoverEntries, ".claudenator/handovers/gone.md")
	m.handoverContents = loadHandoverContents(root, m.handoverEntries)
	if got, ok := m.handoverContents[".claudenator/handovers/gone.md"]; !ok || got != "" {
		t.Fatalf("expected empty-string fallback for an unreadable entry, got (%q, %v)", got, ok)
	}
}

func TestLiveResizeDuringHandoverPickPreservesCursorAndUpdatesWidth(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	cursorBefore := m.handoverCursor

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 50})
	m = updated.(Model)

	if m.handoverCursor != cursorBefore {
		t.Fatalf("expected cursor unchanged by resize, got %d want %d", m.handoverCursor, cursorBefore)
	}
	_, wantPreviewWidth := handoverPickLayout(120, longestEntryLabelLen(m.handoverEntries))
	if m.handoverPreview.Width != wantPreviewWidth {
		t.Fatalf("expected preview width %d after resize, got %d", wantPreviewWidth, m.handoverPreview.Width)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/ui/... -run 'TestHandoverPickViewShowsPreviewOfHighlightedFile|TestHandoverPickViewShowsNoPreviewForNoneOption|TestHandoverContentsLoadedUpFrontWithEmptyFallbackOnReadError|TestLiveResizeDuringHandoverPickPreservesCursorAndUpdatesWidth' -v`
Expected: FAIL (new fields/functions don't exist yet).

- [ ] **Step 3: Add the new `Model` fields and initialize `handoverPreview`**

In `model.go`, add `handoverPreview viewport.Model` and `handoverContents map[string]string` to the `Model` struct. In `New()`, initialize `m.handoverPreview = viewport.New(0, 0)` (sized on demand by `resizeHandoverPanes`, same pattern as `m.preview` in Task 2).

- [ ] **Step 4: Implement the helpers and wire them into `beginHandover`/`updateHandoverPickMode`/`handoverPickView` in `internal/ui/handover.go`**

```go
// loadHandoverContents reads every entry's file content up front — there
// are only ever a handful of handover files — so moving the picker's
// cursor never touches disk. An entry whose file can no longer be read
// (e.g. deleted between List and Read) maps to "" rather than failing the
// whole picker.
func loadHandoverContents(dir string, entries []string) map[string]string {
	contents := make(map[string]string, len(entries))
	for _, e := range entries {
		content, err := handover.Read(dir, e)
		if err != nil {
			content = ""
		}
		contents[e] = content
	}
	return contents
}

// longestEntryLabelLen returns the length of the longest label
// handoverPickView renders in its list column, "(none)" included, so the
// list column is never narrower than its own longest row.
func longestEntryLabelLen(entries []string) int {
	longest := len("(none)")
	for _, e := range entries {
		if n := len(e); n > longest {
			longest = n
		}
	}
	return longest
}
```

Add the `modeHandoverPick` case to `resizeHandoverPanes` and `refreshHandoverPreviewContent` (new methods on `*Model`, both switches on `m.mode` with a no-op default for now):

```go
func (m *Model) resizeHandoverPanes() {
	switch m.mode {
	case modeHandoverPick:
		_, previewWidth := handoverPickLayout(m.width, longestEntryLabelLen(m.handoverEntries))
		m.handoverPreview.Width = previewWidth
		m.handoverPreview.Height = handoverPaneHeight(m.height)
	}
}

func (m *Model) refreshHandoverPreviewContent() {
	switch m.mode {
	case modeHandoverPick:
		if m.handoverCursor == 0 {
			m.handoverPreview.SetContent("")
			return
		}
		entry := m.handoverEntries[m.handoverCursor-1]
		m.handoverPreview.SetContent(renderMarkdown(m.handoverContents[entry], m.handoverPreview.Width))
	}
}
```

In `beginHandover`, after setting `m.handoverEntries`/`m.handoverCursor`/`m.mode = modeHandoverPick`, add `m.handoverContents = loadHandoverContents(m.browseCurrent, entries)`, `m.resizeHandoverPanes()`, `m.refreshHandoverPreviewContent()`.

In `updateHandoverPickMode`, add a call to `m.refreshHandoverPreviewContent()` right before the final `return m, nil` (so it runs after a `j`/`k` cursor move, harmlessly also after any other unhandled key).

In `handoverPickView`, build the list exactly as today into a `strings.Builder`, then return `lipgloss.JoinHorizontal(lipgloss.Top, list.String(), "  ", m.handoverPreview.View())` instead of `b.String()`.

- [ ] **Step 5: Extend `Update`'s `tea.WindowSizeMsg` case**

In `model.go`'s `Update`, after `m.applyBrowserLayout()`, add `m.resizeHandoverPanes()` and `m.refreshHandoverPreviewContent()`.

- [ ] **Step 6: Run tests to verify they pass**

Run: `go test ./internal/ui/... -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/ui/model.go internal/ui/handover.go internal/ui/handover_test.go
git commit -m "feat: show a live markdown preview beside the handover file picker"
```

---

### Task 6: Handover-prompt screen gets the split preview, scrolling, and the no-file fallback

**Files:**
- Modify: `internal/ui/handover.go`
- Test: `internal/ui/handover_test.go`

**Interfaces:**
- Consumes: `resizeHandoverPanes`, `refreshHandoverPreviewContent` (Task 5, extended here with a `modeHandoverPrompt` case), `renderMarkdown`, `handoverPromptLayout` (Tasks 1/4).
- Produces: the finished `handoverPromptView()` behavior described in the spec (split when a file was picked, single box otherwise) and `pgup`/`pgdown` scrolling of `m.handoverPreview` in `updateHandoverPromptMode`.

- [ ] **Step 1: Write the failing tests**

```go
func TestHandoverPromptViewIsSingleBoxWhenNoneChosen(t *testing.T) {
	m, _ := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m) // no handover files present

	view := m.handoverPromptView()
	if strings.Contains(view, "pgup/pgdn") {
		t.Fatalf("expected no scroll hint without a picked file, got %q", view)
	}
}

func TestHandoverPromptViewSplitsWithPreviewWhenFilePicked(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	if err := os.WriteFile(filepath.Join(root, ".claudenator", "handovers", "abc123.md"), []byte("distinctive handover body text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick the file
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code
	m = updated.(Model)

	view := m.handoverPromptView()
	if !strings.Contains(view, "distinctive handover body text") {
		t.Fatalf("expected the picked file's content in the view, got %q", view)
	}
	if !strings.Contains(view, "pgup/pgdn") {
		t.Fatalf("expected the scroll hint with a picked file, got %q", view)
	}
}

func TestPgDownScrollsHandoverPreviewWithoutTouchingPromptText(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	// Overwrite with enough separate paragraphs to overflow any reasonable
	// pane height even after glamour re-wraps/re-flows the text — a lone
	// "\n" between repeats would let glamour merge them into one short
	// paragraph instead of 40+ distinct lines.
	long := strings.Repeat("line of handover content\n\n", 60)
	if err := os.WriteFile(filepath.Join(root, ".claudenator", "handovers", "abc123.md"), []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24}) // ensure a real size is set
	m = updated.(Model)
	m = pressRune(m, 'n')
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code

	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = updated.(Model)

	if m.handoverPreview.YOffset == 0 {
		t.Fatal("expected pgdown to scroll the preview past the top")
	}
	if m.handoverPromptInput.Value() != "" {
		t.Fatalf("expected prompt text untouched by pgdown, got %q", m.handoverPromptInput.Value())
	}
}

func TestPgDownOnNoFilePickedDoesNotPanicOrAffectPromptText(t *testing.T) {
	m, _ := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = updated.(Model)
	if m.handoverPromptInput.Value() != "" {
		t.Fatalf("expected prompt text untouched, got %q", m.handoverPromptInput.Value())
	}
}

func TestLiveResizeDuringHandoverPromptPreservesTypedText(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code
	m = updated.(Model)
	m = pressRunes(m, "hey")

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 45})
	m = updated.(Model)

	if m.handoverPromptInput.Value() != "hey" {
		t.Fatalf("expected typed text preserved across resize, got %q", m.handoverPromptInput.Value())
	}
	_, wantPreviewWidth := handoverPromptLayout(120)
	if m.handoverPreview.Width != wantPreviewWidth {
		t.Fatalf("expected preview width %d after resize, got %d", wantPreviewWidth, m.handoverPreview.Width)
	}
	_ = root
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/ui/... -run 'TestHandoverPromptView|TestPgDown|TestLiveResizeDuringHandoverPrompt' -v`
Expected: FAIL (no split/scroll/fallback behavior yet).

- [ ] **Step 3: Add the `modeHandoverPrompt` case to `resizeHandoverPanes` and `refreshHandoverPreviewContent`**

```go
func (m *Model) resizeHandoverPanes() {
	switch m.mode {
	case modeHandoverPick:
		// ...unchanged from Task 5...
	case modeHandoverPrompt:
		promptWidth, previewWidth := handoverPromptLayout(m.width)
		m.handoverPromptInput.SetWidth(promptWidth)
		m.handoverPreview.Width = previewWidth
		m.handoverPreview.Height = handoverPaneHeight(m.height)
	}
}

func (m *Model) refreshHandoverPreviewContent() {
	switch m.mode {
	case modeHandoverPick:
		// ...unchanged from Task 5...
	case modeHandoverPrompt:
		if m.handoverPicked == "" {
			return
		}
		m.handoverPreview.SetContent(renderMarkdown(m.handoverContents[m.handoverPicked], m.handoverPreview.Width))
	}
}
```

- [ ] **Step 4: Call them from `beginHandoverPrompt`, and handle scroll keys in `updateHandoverPromptMode`**

In `beginHandoverPrompt`, after `m.mode = modeHandoverPrompt`, add `m.resizeHandoverPanes()` and `m.refreshHandoverPreviewContent()`.

In `updateHandoverPromptMode`'s `switch keyMsg.Type`, add two cases before the existing ones fall through to the textarea update:

```go
case tea.KeyPgUp:
	if m.handoverPicked != "" {
		m.handoverPreview.PageUp()
	}
	return m, nil
case tea.KeyPgDown:
	if m.handoverPicked != "" {
		m.handoverPreview.PageDown()
	}
	return m, nil
```

- [ ] **Step 5: Rewrite `handoverPromptView` to split only when a file was picked**

```go
func (m Model) handoverPromptView() string {
	hint := "enter: confirm   esc: cancel"
	if m.handoverPicked != "" {
		hint += "   pgup/pgdn: scroll preview"
	}
	body := "New session with handover\n\nPrompt:\n" + m.handoverPromptInput.View()
	if m.handoverPromptErr != "" {
		body += "\n" + m.handoverPromptErr
	}
	body += "\n\n" + hint
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render(body)
	if m.handoverPicked == "" {
		return box
	}
	preview := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render(m.handoverPreview.View())
	return lipgloss.JoinHorizontal(lipgloss.Top, box, "  ", preview)
}
```

- [ ] **Step 6: Extend `Update`'s `tea.WindowSizeMsg` case is already generic**

No change needed here — the `m.resizeHandoverPanes()`/`m.refreshHandoverPreviewContent()` calls added in Task 5's `Update` already cover `modeHandoverPrompt` now that the switches have that case.

- [ ] **Step 7: Run the full package test suite**

Run: `go test ./... -v`
Expected: PASS (every existing and new test, across the whole module).

- [ ] **Step 8: Commit**

```bash
git add internal/ui/handover.go internal/ui/handover_test.go
git commit -m "feat: show handover preview beside the compose-prompt box, with scroll"
```

---

## Self-Review

**Spec coverage:** window-size tracking (Task 2), handover-picker live preview (Task 5), compose-prompt split preview + scroll + no-file fallback (Task 6), markdown rendering (Task 4), content loading with per-entry fallback (Tasks 3/5), pure layout math with floors (Task 1) — every goal in the design doc maps to a task. The two explicit non-goals (table column widths, the other screens) are simply untouched by any task.

**Step scan:** every code step gives an exact signature and, where the algorithm is the point of the step (the four layout functions, `renderMarkdown`'s fallback), the body; everywhere else the implementer writes the body against the test already shown.

**Type consistency:** `resizeHandoverPanes`/`refreshHandoverPreviewContent` are introduced once in Task 5 with a `modeHandoverPick` case and extended (not renamed or re-signatured) in Task 6 — checked against both tasks' code blocks above.

**Review Focus:** all five lines have an owning task and an explicit test (tiny/negative layout inputs in Task 1; the vanished-file fallback in Task 5; pgdown-with-no-file-picked in Task 6; empty/narrow-width markdown in Task 4; live resize mid-flow in Tasks 5 and 6).

**Proportion:** six tasks, each a self-contained slice (one new file, or one focused change to `handover.go`/`model.go`) with its own tests — in line with a project of this shape, not a transcript of the final diff.
