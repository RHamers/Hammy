# New Session Tool Picker Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Starting a new session (plain `enter` in the directory browser, or `H` for handover) lets the user pick Claude Code or OpenCode right before launch, instead of always launching `claude`.

**Architecture:** `session.Provider` gains `NewArgv(prompt string) []string`, mirroring the existing `ResumeArgv` pattern — each provider owns its own CLI invocation. A new UI mode (`modeToolPick`) is inserted into the existing browse/handover flow, right before the point where an argv is built, so the UI never hardcodes a binary name.

**Tech Stack:** Go, Bubble Tea/Bubbles (existing) — no new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-31-new-session-tool-picker-design.md`

## Global Constraints

- The provider builds its own argv; the UI only calls `provider.NewArgv(prompt)` and never hardcodes `"claude"` or `"opencode"`.
- Both providers already exist and are both registered as `session.Provider` in `main.go`'s `buildProviders` (unlike when `Restore` was added, there is no "only one provider exists yet" grace period) — the moment `NewArgv` is added to the interface, every existing implementation (both real providers, and every fake `session.Provider` in tests) must gain it in the *same* task, or `go build ./...` breaks repo-wide. Task 1 below covers both providers and every fake at once for exactly this reason.
- `claudecode.Provider.NewArgv`'s non-empty-prompt form reuses the exact `--`/trailing-space guard already in use at `ui/handover.go`'s current hardcoded argv (guards against the prompt being parsed as a flag, or matching a registered `claude` subcommand name).
- `opencode.Provider.NewArgv`'s non-empty-prompt form uses the `--prompt=value` single-token form (confirmed via `opencode --help`: top-level `--prompt`/`-p`, "Prompt to use"), not a separate `--prompt`, `value` pair — so a prompt starting with `-` can't be misread as another flag.
- Tool list in the picker is `sortedProviderNames(m.providers)` — alphabetical, deterministic, no persisted "last used" state.

## Review Focus

- **Empty provider map**: if `m.providers` is empty (shouldn't happen via `main.go`, but a test or future caller could construct one), the tool picker's `enter`/`j`/`k` must not panic or index out of range — it should just do nothing.
- **Cancelling mid-flow leaves no stale state**: pressing `esc` from the tool picker, then starting a completely fresh new-session flow afterward, must not reuse a tool or handover file picked in the aborted attempt.
- **A prompt containing `=`, spaces, or a leading `-`** must survive as a single, unsplit argv element for both providers — `syscall.Exec` takes the argv slice directly (no shell), so this is a question of correct string construction, not escaping.
- **Picking "(none)" for the handover file** must still flow correctly into the tool picker and then the prompt step — the "no handover file" path isn't a shortcut around tool selection.
- **The plain (no-handover) new-session path** must produce an argv with no `--`/trailing-space artifacts for either provider, since no prompt is seeded — `NewArgv("")`'s shape must be exact.

---

### Task 1: `Provider.NewArgv` for both providers + every existing fake

**Files:**
- Modify: `internal/session/provider.go`
- Modify: `internal/session/claudecode/claudecode.go`
- Test: `internal/session/claudecode/claudecode_test.go`
- Modify: `internal/session/opencode/opencode.go`
- Test: `internal/session/opencode/opencode_test.go`
- Modify: `main_test.go` (`fakeAggregateProvider`)
- Modify: `internal/resume/resume_test.go` (`fakeProvider`, `noForkProvider`)
- Modify: `internal/procscan/procscan_test.go` (`fakeProvider`)
- Modify: `internal/ui/resume_test.go` (`stubProvider`)
- Modify: `internal/ui/forkname_test.go` (`noForkStubProvider`)

**Interfaces:**
- Produces: `session.Provider.NewArgv(prompt string) []string` — added to the interface. Empty `prompt` means "start a fresh interactive session with no seeded message"; non-empty means "seed it as the opening message."
- Produces: `(*claudecode.Provider).NewArgv(prompt string) []string` → `[]string{"claude"}` when `prompt == ""`; `[]string{"claude", "--", prompt + " "}` otherwise.
- Produces: `(*opencode.Provider).NewArgv(prompt string) []string` → `[]string{"opencode"}` when `prompt == ""`; `[]string{"opencode", "--prompt=" + prompt}` otherwise.
- Produces: `stubProvider.NewArgv` (in `internal/ui/resume_test.go`) must implement the **exact same shape** as `claudecode.Provider.NewArgv` above (Task 2 registers `stubProvider{}` as the claude-code-flavored fake in UI tests and relies on this exact output). Every other fake's `NewArgv` is a trivial constant (see Step 9) — their tests never inspect its output.

- [ ] **Step 1: Write the failing claudecode tests**

In `internal/session/claudecode/claudecode_test.go`:

```go
func TestNewArgvWithNoPromptLaunchesPlainClaude(t *testing.T) {
	p := New("", trash.Store{})
	got := p.NewArgv("")
	want := []string{"claude"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNewArgvWithPromptSeedsItGuarded(t *testing.T) {
	p := New("", trash.Store{})
	got := p.NewArgv("hey continue")
	want := []string{"claude", "--", "hey continue "}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
```

- [ ] **Step 2: Run the new tests, verify they fail**

Run: `go test ./internal/session/claudecode/... -run TestNewArgv -v`
Expected: FAIL — `p.NewArgv undefined`

- [ ] **Step 3: Add `NewArgv` to the interface and implement it on `claudecode.Provider`**

In `internal/session/provider.go`, add to the `Provider` interface, after `Restore`:

```go
	// NewArgv returns the argv to launch a brand-new session. An empty
	// prompt starts an empty interactive session; a non-empty prompt
	// seeds it as the opening message.
	NewArgv(prompt string) []string
```

In `internal/session/claudecode/claudecode.go`, add near `ResumeArgv`:

```go
func (p *Provider) NewArgv(prompt string) []string {
	if prompt == "" {
		return []string{"claude"}
	}
	return []string{"claude", "--", prompt + " "}
}
```

- [ ] **Step 4: Run the claudecode tests, verify they pass**

Run: `go test ./internal/session/claudecode/... -run TestNewArgv -v`
Expected: PASS

(The rest of the module does not build yet — `opencode.Provider` and every fake `session.Provider` are now missing `NewArgv`. This is expected; Steps 5-9 fix it before this task's final build check.)

- [ ] **Step 5: Write the failing opencode tests**

In `internal/session/opencode/opencode_test.go`:

```go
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
```

- [ ] **Step 6: Run the new tests, verify they fail**

Run: `go test ./internal/session/opencode/... -run TestNewArgv -v`
Expected: FAIL — `p.NewArgv undefined`

- [ ] **Step 7: Implement `NewArgv` on `opencode.Provider`**

In `internal/session/opencode/opencode.go`, add near `ResumeArgv`:

```go
func (p *Provider) NewArgv(prompt string) []string {
	if prompt == "" {
		return []string{"opencode"}
	}
	return []string{"opencode", "--prompt=" + prompt}
}
```

- [ ] **Step 8: Run the opencode tests, verify they pass**

Run: `go test ./internal/session/opencode/... -run TestNewArgv -v`
Expected: PASS

- [ ] **Step 9: Add `NewArgv` to every existing fake `session.Provider`**

No new tests for this step — these fakes exist only to satisfy the interface for unrelated tests, and this task does not change what any of them is tested for. Add exactly:

In `main_test.go` (`fakeAggregateProvider`):
```go
func (p fakeAggregateProvider) NewArgv(prompt string) []string { return []string{"claude"} }
```

In `internal/resume/resume_test.go` (both `fakeProvider` and `noForkProvider`):
```go
func (fakeProvider) NewArgv(prompt string) []string { return []string{"claude"} }
func (noForkProvider) NewArgv(prompt string) []string { return []string{"claude"} }
```

In `internal/procscan/procscan_test.go` (`fakeProvider`):
```go
func (f fakeProvider) NewArgv(prompt string) []string { return []string{"claude"} }
```

In `internal/ui/forkname_test.go` (`noForkStubProvider`):
```go
func (noForkStubProvider) NewArgv(prompt string) []string { return []string{"claude"} }
```

In `internal/ui/resume_test.go` (`stubProvider` — this one must match `claudecode.Provider.NewArgv` exactly; Task 2 relies on it):
```go
func (stubProvider) NewArgv(prompt string) []string {
	if prompt == "" {
		return []string{"claude"}
	}
	return []string{"claude", "--", prompt + " "}
}
```

- [ ] **Step 10: Run the full suite, verify everything builds and passes**

Run: `go build ./... && go vet ./... && go test ./... -count=1`
Expected: all packages PASS, no build errors

- [ ] **Step 11: Commit**

```bash
git add internal/session/provider.go internal/session/claudecode/claudecode.go internal/session/claudecode/claudecode_test.go internal/session/opencode/opencode.go internal/session/opencode/opencode_test.go main_test.go internal/resume/resume_test.go internal/procscan/procscan_test.go internal/ui/resume_test.go internal/ui/forkname_test.go
git commit -m "feat: add Provider.NewArgv for claude-code and opencode"
```

---

### Task 2: Tool picker UI

**Files:**
- Create: `internal/ui/toolpick.go`
- Create: `internal/ui/toolpick_test.go`
- Modify: `internal/ui/toolstyle.go`
- Modify: `internal/ui/toolstyle_test.go`
- Modify: `internal/ui/model.go`
- Modify: `internal/ui/browse.go`
- Modify: `internal/ui/browse_test.go`
- Modify: `internal/ui/handover.go`
- Modify: `internal/ui/handover_test.go`
- Modify: `internal/session/opencode/opencode.go` (delete the unused `Label` constant)
- Modify: `README.md`

**Interfaces:**
- Consumes: `session.Provider.NewArgv(prompt string) []string` (Task 1), and Task 1's `stubProvider{}` (`internal/ui/resume_test.go`) as the claude-code-flavored fake this task registers in `newBrowseTestModel`.
- Produces: `mode` constant `modeToolPick`; type `toolPickKind` with values `toolPickPlain`, `toolPickHandover`; `Model` fields `toolPickKind toolPickKind`, `toolPickCursor int`, `newSessionTool string`; `func (m Model) beginToolPick(kind toolPickKind) (tea.Model, tea.Cmd)`; `func sortedProviderNames(providers map[string]session.Provider) []string`.

- [ ] **Step 1: Add `toolDisplayNames` to `toolstyle.go` and its test**

In `internal/ui/toolstyle_test.go`, add:

```go
func TestToolDisplayNamesKnownProviders(t *testing.T) {
	if toolDisplayNames[claudecode.ProviderName] != "Claude Code" {
		t.Fatalf("got %q", toolDisplayNames[claudecode.ProviderName])
	}
	if toolDisplayNames[opencode.ProviderName] != "OpenCode" {
		t.Fatalf("got %q", toolDisplayNames[opencode.ProviderName])
	}
}
```

Run `go test ./internal/ui/... -run TestToolDisplayNames -v`, verify it FAILs (`undefined: toolDisplayNames`), then add to `internal/ui/toolstyle.go`:

```go
var toolDisplayNames = map[string]string{
	claudecode.ProviderName: "Claude Code",
	opencode.ProviderName:   "OpenCode",
}
```

Run the test again, verify PASS.

- [ ] **Step 2: Delete the orphaned `opencode.Label` constant**

In `internal/session/opencode/opencode.go`, delete the line `const Label = "OpenCode"` (it predates this feature, is unreferenced anywhere, and `toolDisplayNames` above now owns this concept). Run `go build ./...` to confirm nothing referenced it.

- [ ] **Step 3: Write `internal/ui/toolpick.go`'s failing tests**

Write the failing tests first, in a new `internal/ui/toolpick_test.go`. This
also defines `newBrowseTestModelWithProviders`, a helper Step 6 reuses (by
rewriting `newBrowseTestModel` in `browse_test.go` to call it) — defining it
here first, since this file's own tests need it immediately:

```go
package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RHamers/claudenator/internal/session"
)

// stubOpenCodeProvider is the opencode-flavored fake this task registers
// alongside stubProvider (claude-code-flavored, internal/ui/resume_test.go)
// so tests can prove the picker launches whichever provider was actually
// selected, not just whatever happens to be in the map.
type stubOpenCodeProvider struct{}

func (stubOpenCodeProvider) List() ([]session.Session, error) { return nil, nil }
func (stubOpenCodeProvider) ResumeArgv(s session.Session, fork bool, name string) []string {
	return []string{"opencode", "--session", s.ID}
}
func (stubOpenCodeProvider) Delete(s session.Session) error                     { return nil }
func (stubOpenCodeProvider) Restore(s session.Session) (session.Session, error) { return s, nil }
func (stubOpenCodeProvider) NewArgv(prompt string) []string {
	if prompt == "" {
		return []string{"opencode"}
	}
	return []string{"opencode", "--prompt=" + prompt}
}

// newBrowseTestModelWithProviders is newBrowseTestModel's body (see
// browse_test.go), factored out to take an explicit providers map.
func newBrowseTestModelWithProviders(t *testing.T, providers map[string]session.Provider) (Model, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	findRunning := func(session.Session) (int, bool) { return 0, false }
	m := New(nil, providers, findRunning, root)
	return m, root
}

func TestSortedProviderNamesIsAlphabetical(t *testing.T) {
	providers := map[string]session.Provider{
		"opencode":    stubOpenCodeProvider{},
		"claude-code": stubProvider{},
	}
	got := sortedProviderNames(providers)
	want := []string{"claude-code", "opencode"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestToolPickEnterWithEmptyProviderMapDoesNothing(t *testing.T) {
	m, _ := newBrowseTestModelWithProviders(t, map[string]session.Provider{})
	updatedModel, _ := m.beginToolPick(toolPickPlain)
	m = updatedModel.(Model)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd != nil {
		t.Fatalf("expected no command, got %v", cmd)
	}
	if m.PendingResume() != nil {
		t.Fatalf("expected no pending resume")
	}
}
```

Run `go test ./internal/ui/... -run TestSortedProviderNames -run TestToolPickEnterWithEmptyProviderMapDoesNothing -v`, verify FAIL (`undefined: sortedProviderNames` / `undefined: m.beginToolPick`).

- [ ] **Step 4: Implement the tool picker and wire it into `Model`**

`TestToolPickEnterWithEmptyProviderMapDoesNothing` drives a real key press
through `Model.Update`, so it only proves anything once the mode-dispatch
switch recognizes `modeToolPick` — add the `mode` constant, the `Model`
fields, `toolpick.go` itself, and the dispatch wiring together, in this
one step, before running the tests again.

In `internal/ui/model.go`, add `modeToolPick` to the `mode` const block
(after `modeHandoverPrompt`), and add to the `Model` struct (after the
`handoverPromptErr` field):

```go
	toolPickKind   toolPickKind
	toolPickCursor int
	newSessionTool string
```

In `internal/ui/model.go`'s mode-dispatch switch (where `case
modeHandoverPrompt:` appears), add:

```go
	case modeToolPick:
		return m.updateToolPickMode(keyMsg)
```

In `Model.View`, alongside the other `if m.mode == ... { return ... }`
checks, add:

```go
	if m.mode == modeToolPick {
		return m.toolPickView()
	}
```

Now write `internal/ui/toolpick.go`:

```go
package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RHamers/claudenator/internal/resume"
	"github.com/RHamers/claudenator/internal/session"
)

type toolPickKind int

const (
	toolPickPlain toolPickKind = iota
	toolPickHandover
)

// sortedProviderNames returns providers' keys in alphabetical order, so the
// tool picker's list (and its cursor positions) are deterministic.
func sortedProviderNames(providers map[string]session.Provider) []string {
	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// beginToolPick enters the tool-picker step. kind says which flow to
// resume once a tool is chosen: toolPickPlain launches immediately,
// toolPickHandover proceeds to the handover prompt step.
func (m Model) beginToolPick(kind toolPickKind) (tea.Model, tea.Cmd) {
	m.err = ""
	m.toolPickKind = kind
	m.toolPickCursor = 0
	m.mode = modeToolPick
	return m, nil
}

func (m Model) updateToolPickMode(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd) {
	names := sortedProviderNames(m.providers)
	switch keyMsg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = modeBrowse
		return m, nil
	case "j", "down":
		if m.toolPickCursor < len(names)-1 {
			m.toolPickCursor++
		}
	case "k", "up":
		if m.toolPickCursor > 0 {
			m.toolPickCursor--
		}
	case "enter":
		if len(names) == 0 {
			return m, nil
		}
		chosen := names[m.toolPickCursor]
		provider, ok := m.providers[chosen]
		if !ok {
			return m, nil
		}
		switch m.toolPickKind {
		case toolPickPlain:
			m.pendingResume = &resume.Plan{Argv: provider.NewArgv(""), Dir: m.browseCurrent}
			return m, tea.Quit
		case toolPickHandover:
			m.newSessionTool = chosen
			return m.beginHandoverPrompt(m.handoverPicked)
		}
	}
	return m, nil
}

func (m Model) toolPickView() string {
	names := sortedProviderNames(m.providers)
	var b strings.Builder
	b.WriteString("Pick a tool\n\n")
	for i, name := range names {
		cursor := "  "
		if i == m.toolPickCursor {
			cursor = "> "
		}
		fmt.Fprintf(&b, "%s%s\n", cursor, toolDisplayNames[name])
	}
	if len(names) == 0 {
		b.WriteString("(no tools available)\n")
	}
	b.WriteString("\nenter: pick   j/k: move   esc: cancel\n")
	if m.err != "" {
		b.WriteString("\n" + m.err)
	}
	return b.String()
}
```

Run the tests again, verify PASS.

- [ ] **Step 5: Rewire `browse.go`'s plain-launch path through the tool picker**

Replace `newBrowseTestModel`'s body in `internal/ui/browse_test.go` to delegate
to `newBrowseTestModelWithProviders` (defined in Step 3, in
`toolpick_test.go` — same package, no import needed) with the two stub
providers, instead of constructing the model inline:

```go
func newBrowseTestModel(t *testing.T) (Model, string) {
	t.Helper()
	return newBrowseTestModelWithProviders(t, map[string]session.Provider{
		claudecode.ProviderName: stubProvider{},
		opencode.ProviderName:   stubOpenCodeProvider{},
	})
}
```

Deleting the old inline body makes this file's `"os"` import unused (its
only use was the `os.MkdirAll` call now in `toolpick_test.go`) — remove
it. Keep `"path/filepath"` imported (still used by `filepath.Join` in the
tests below). Add `"github.com/RHamers/claudenator/internal/session/claudecode"`
and `"github.com/RHamers/claudenator/internal/session/opencode"` to this
file's imports.

In `internal/ui/browse.go`, replace:
```go
	case "enter":
		m.pendingResume = &resume.Plan{Argv: []string{"claude"}, Dir: m.browseCurrent}
		return m, tea.Quit
```
with:
```go
	case "enter":
		return m.beginToolPick(toolPickPlain)
```
(`internal/ui/browse.go` no longer needs the `resume` import if nothing else in the file uses it — check and remove if so.)

Rewrite `TestEnterInBrowseModeSetsPendingResumeAndQuits` (`internal/ui/browse_test.go`) to go through the picker:
```go
func TestEnterInBrowseModeSetsPendingResumeAndQuits(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m = pressRune(m, 'l') // descend into "sub"

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeToolPick || m.toolPickKind != toolPickPlain {
		t.Fatalf("expected modeToolPick/toolPickPlain, got mode=%v kind=%v", m.mode, m.toolPickKind)
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code (cursor 0, alphabetical)
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("expected tea.Quit command")
	}
	plan := m.PendingResume()
	if plan == nil {
		t.Fatalf("expected pending resume plan")
	}
	wantDir := filepath.Join(root, "sub")
	if plan.Dir != wantDir {
		t.Fatalf("expected plan.Dir %q, got %q", wantDir, plan.Dir)
	}
	if len(plan.Argv) == 0 || plan.Argv[0] != "claude" {
		t.Fatalf("expected argv to start with claude, got %v", plan.Argv)
	}
}
```

Add a second test proving the picker launches whichever tool was actually
selected, not just whatever happens to be first — this depends on the
`browse.go` rewiring above, so it belongs here, not in Step 3:

```go
func TestToolPickPlainFlowSelectsOpenCode(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m = pressRune(m, 'l') // descend into "sub"

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeToolPick || m.toolPickKind != toolPickPlain {
		t.Fatalf("expected modeToolPick/toolPickPlain, got mode=%v kind=%v", m.mode, m.toolPickKind)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}) // move from claude-code to opencode
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("expected tea.Quit command")
	}
	plan := m.PendingResume()
	if plan == nil || len(plan.Argv) == 0 || plan.Argv[0] != "opencode" {
		t.Fatalf("expected an opencode launch, got %+v", plan)
	}
	wantDir := filepath.Join(root, "sub")
	if plan.Dir != wantDir {
		t.Fatalf("expected plan.Dir %q, got %q", wantDir, plan.Dir)
	}
}
```

Run `go test ./internal/ui/... -v`, verify all pass (some will still fail — Step 7 fixes the handover ones).

- [ ] **Step 6: Rewire `handover.go`'s pick-file step through the tool picker**

In `internal/ui/handover.go`'s `updateHandoverPickMode`, replace:
```go
	case "enter":
		picked := ""
		if m.handoverCursor > 0 {
			picked = m.handoverEntries[m.handoverCursor-1]
		}
		return m.beginHandoverPrompt(picked)
```
with:
```go
	case "enter":
		picked := ""
		if m.handoverCursor > 0 {
			picked = m.handoverEntries[m.handoverCursor-1]
		}
		m.handoverPicked = picked
		return m.beginToolPick(toolPickHandover)
```

In `beginHandover` (same file), the `len(entries) == 0` branch currently calls `m.beginHandoverPrompt("")` directly — change it to go through the picker too, for consistency with the "(none)" path above:
```go
	if len(entries) == 0 {
		m.handoverPicked = ""
		return m.beginToolPick(toolPickHandover)
	}
```

In `updateHandoverPromptMode`'s `case tea.KeyEnter:`, replace the hardcoded argv:
```go
		m.pendingResume = &resume.Plan{
			Argv: []string{"claude", "--", composeHandoverPrompt(typed, m.handoverPicked) + " "},
			Dir:  m.browseCurrent,
		}
```
with:
```go
		provider, ok := m.providers[m.newSessionTool]
		if !ok {
			m.handoverPromptErr = fmt.Sprintf("no provider registered for %q", m.newSessionTool)
			return m, nil
		}
		m.pendingResume = &resume.Plan{
			Argv: provider.NewArgv(composeHandoverPrompt(typed, m.handoverPicked)),
			Dir:  m.browseCurrent,
		}
```
(`internal/ui/handover.go` no longer builds the `--`/trailing-space guard itself — that moved into `claudecode.Provider.NewArgv` in Task 1 — so if `resume` is still used only for the `resume.Plan` type, keep that import; drop nothing else unless unused.)

- [ ] **Step 7: Fix the `enterHandoverPromptMode` test helper and the two tests that bypass it**

In `internal/ui/handover_test.go`, the helper now needs to also pick a tool (cursor 0 = claude-code, alphabetical) between pressing `H` and landing in `modeHandoverPrompt`:
```go
func enterHandoverPromptMode(m Model) (Model, tea.Cmd) {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return updated.(Model), cmd
}
```
Every test already using this helper (`TestEnterInHandoverPromptModeSetsPendingResumeAndQuits`, `TestHandoverLaunchArgvGuardsAgainstFlagParsingAndSubcommandMatching`, `TestEmptyPromptShowsRequiredError`, `TestEscInHandoverPromptModeReturnsToBrowse`) needs no further change — verify this by running them.

Rewrite `TestHKeyWithNoHandoverFilesGoesStraightToPrompt` (it bypasses the helper and asserts the mode directly after `H` alone):
```go
func TestHKeyWithNoHandoverFilesGoesStraightToPrompt(t *testing.T) {
	m, _ := newBrowseTestModel(t) // no .claudenator/handovers present
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	if m.mode != modeToolPick || m.toolPickKind != toolPickHandover {
		t.Fatalf("expected modeToolPick/toolPickHandover, got mode=%v kind=%v", m.mode, m.toolPickKind)
	}
	if m.handoverPicked != "" {
		t.Fatalf("expected no file picked, got %q", m.handoverPicked)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeHandoverPrompt {
		t.Fatalf("expected modeHandoverPrompt after picking a tool, got %v", m.mode)
	}
}
```

Rewrite `TestHandoverEndToEndWithPickedFileProducesGuardedArgv` to insert the tool-pick step between picking the file and reaching the prompt — after the existing `j` + `enter` (which picks the handover file and now lands in `modeToolPick`), add one more `enter` (picks claude-code) before the existing assertions and prompt-typing continue unchanged:
```go
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeToolPick || m.toolPickKind != toolPickHandover {
		t.Fatalf("expected modeToolPick/toolPickHandover after picking a file, got mode=%v kind=%v", m.mode, m.toolPickKind)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code
	m = updated.(Model)
	if m.mode != modeHandoverPrompt {
		t.Fatalf("expected modeHandoverPrompt, got %v", m.mode)
	}
	// ...rest of the test (picked := m.handoverPicked; m = pressRunes(...); etc.) is unchanged.
```

Add a new test proving "(none)" works when handover files exist but the
user explicitly stays on cursor 0, not just when no files exist at all
(the existing tests only cover those two cases, never "files exist and
the user picks none"):

```go
func TestHandoverExplicitNoneWithFilesPresentStillReachesPrompt(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	if m.mode != modeHandoverPick {
		t.Fatalf("expected modeHandoverPick, got %v", m.mode)
	}
	// Stay on cursor 0 ("(none)") — do not press j.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeToolPick || m.toolPickKind != toolPickHandover {
		t.Fatalf("expected modeToolPick/toolPickHandover, got mode=%v kind=%v", m.mode, m.toolPickKind)
	}
	if m.handoverPicked != "" {
		t.Fatalf("expected no file picked (\"(none)\"), got %q", m.handoverPicked)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code
	m = updated.(Model)
	if m.mode != modeHandoverPrompt {
		t.Fatalf("expected modeHandoverPrompt, got %v", m.mode)
	}
}
```

Run `go test ./internal/ui/... -v`, verify all pass.

- [ ] **Step 8: Add a cancel-leaves-no-stale-state test (Review Focus)**

In `internal/ui/toolpick_test.go`:
```go
func TestCancellingToolPickDoesNotLeakIntoNextAttempt(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick the handover file -> modeToolPick
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc}) // cancel
	m = updated.(Model)

	// Start a completely fresh plain new-session attempt.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.toolPickKind != toolPickPlain {
		t.Fatalf("expected a fresh toolPickPlain attempt, got %v", m.toolPickKind)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code
	m = updated.(Model)
	plan := m.PendingResume()
	if plan == nil || len(plan.Argv) != 1 || plan.Argv[0] != "claude" {
		t.Fatalf("expected a plain claude launch with no leftover prompt, got %+v", plan)
	}
}
```
Run `go test ./internal/ui/... -run TestCancellingToolPick -v`, verify PASS (no code change should be needed — `toolPickKind` is always overwritten by `beginToolPick` before use, and the plain path never reads `handoverPicked`/`newSessionTool`; this test documents and pins that).

- [ ] **Step 9: Update the README's key-help table**

In `README.md`, find the lines documenting `n`/`H` (added when the browse/handover flow was first built) and add a line noting the new tool-pick step, e.g. after the existing `H` line:
```
| (in new-session flow) | After picking a directory (and, with `H`, a handover file), pick a tool (Claude Code or OpenCode) before launch |
```

- [ ] **Step 10: Run the full suite, verify everything passes**

Run: `go build ./... && go vet ./... && go test ./... -count=1 && gofmt -l .`
Expected: all packages PASS, no build errors, `gofmt -l .` prints nothing

- [ ] **Step 11: Commit**

```bash
git add internal/ui/toolpick.go internal/ui/toolpick_test.go internal/ui/toolstyle.go internal/ui/toolstyle_test.go internal/ui/model.go internal/ui/browse.go internal/ui/browse_test.go internal/ui/handover.go internal/ui/handover_test.go internal/session/opencode/opencode.go README.md
git commit -m "feat: pick a tool before launching a new session"
```

## After implementation

The spec's one open risk is unchanged by this plan's tests: whether
OpenCode's `--prompt` flag actually seeds the message the way claude's
`-- <prompt>` trick does, and whether `--prompt=<value>` safely handles a
value starting with `-`, has never been run against the real `opencode`
binary — launching replaces the process via `syscall.Exec`, so no test
suite can verify it. Pick "OpenCode" from the new tool picker, with and
without typing a handover prompt, on a disposable session before relying
on this for real work.
