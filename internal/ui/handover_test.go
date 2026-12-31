package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// mustWriteHandoverFile creates dir/.claudenator/handovers/name containing
// placeholder content, for tests that need a handover file present.
func mustWriteHandoverFile(t *testing.T, dir, name string) {
	t.Helper()
	handoversDir := filepath.Join(dir, ".claudenator", "handovers")
	if err := os.MkdirAll(handoversDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(handoversDir, name), []byte("# handover\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// enterHandoverPromptMode presses 'H' on a model whose browseCurrent has no
// handover files, then picks a tool (cursor 0 = claude-code, alphabetical),
// landing in modeHandoverPrompt.
func enterHandoverPromptMode(m Model) (Model, tea.Cmd) {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return updated.(Model), cmd
}

func TestHKeyWithNoHandoverFilesGoesToToolPickThenPrompt(t *testing.T) {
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

func TestHKeyWithHandoverFilesEntersPickMode(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	if m.mode != modeHandoverPick {
		t.Fatalf("expected modeHandoverPick, got %v", m.mode)
	}
	if len(m.handoverEntries) != 1 {
		t.Fatalf("expected 1 entry, got %v", m.handoverEntries)
	}
}

func TestEscInHandoverPickModeReturnsToBrowse(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != modeBrowse {
		t.Fatalf("expected modeBrowse, got %v", m.mode)
	}
}

func TestPlainEnterInBrowseModeIsUnaffectedByHandoverFiles(t *testing.T) {
	// regression: existing TestEnterInBrowseModeSetsPendingResumeAndQuits
	// behavior must hold even when handover files exist in the directory.
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick claude-code (cursor 0, alphabetical)
	m = updated.(Model)
	plan := m.PendingResume()
	if plan == nil || len(plan.Argv) != 1 || plan.Argv[0] != "claude" {
		t.Fatalf("expected unchanged bare-launch argv, got %v", plan)
	}
}

func TestComposeHandoverPromptWithNoFilePicked(t *testing.T) {
	if got := composeHandoverPrompt("hey continue", ""); got != "hey continue" {
		t.Fatalf("got %q", got)
	}
}

func TestComposeHandoverPromptWithFilePicked(t *testing.T) {
	want := "hey continue - .claudenator/handovers/abc123.md"
	if got := composeHandoverPrompt("hey continue", ".claudenator/handovers/abc123.md"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEnterInHandoverPromptModeSetsPendingResumeAndQuits(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m) // helper: press 'H' with no handover files present
	m = pressRunes(m, "hey continue")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected tea.Quit")
	}
	plan := m.PendingResume()
	if plan == nil || len(plan.Argv) != 3 || plan.Argv[1] != "--" || plan.Argv[2] != "hey continue " || plan.Dir != root {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestHandoverLaunchArgvGuardsAgainstFlagParsingAndSubcommandMatching(t *testing.T) {
	m, root := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m)
	m = pressRunes(m, "- continue")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	plan := m.PendingResume()
	if plan == nil {
		t.Fatal("expected a pending resume plan")
	}
	if len(plan.Argv) != 3 || plan.Argv[0] != "claude" {
		t.Fatalf("unexpected argv: %v", plan.Argv)
	}
	if plan.Argv[1] != "--" {
		t.Fatalf("expected \"--\" as the second argv element, got %q", plan.Argv[1])
	}
	last := plan.Argv[2]
	if !strings.HasSuffix(last, " ") {
		t.Fatalf("expected argv value to end with a trailing space, got %q", last)
	}
	trimmed := strings.TrimSuffix(last, " ")
	want := composeHandoverPrompt("- continue", m.handoverPicked)
	if trimmed != want {
		t.Fatalf("expected trimmed argv value %q to equal composeHandoverPrompt output %q", trimmed, want)
	}
	if root != m.browseCurrent {
		t.Fatalf("sanity check failed: browseCurrent changed")
	}
}

func TestHandoverEndToEndWithPickedFileProducesGuardedArgv(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	if m.mode != modeHandoverPick {
		t.Fatalf("expected modeHandoverPick, got %v", m.mode)
	}
	// Move the cursor down from "(none)" (index 0) onto the handover file
	// entry (index 1).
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
	picked := m.handoverPicked
	m = pressRunes(m, "hey continue")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected tea.Quit")
	}
	plan := m.PendingResume()
	if plan == nil {
		t.Fatal("expected a pending resume plan")
	}
	if len(plan.Argv) != 3 || plan.Argv[0] != "claude" || plan.Argv[1] != "--" {
		t.Fatalf("unexpected argv: %v", plan.Argv)
	}
	want := composeHandoverPrompt("hey continue", picked) + " "
	if plan.Argv[2] != want {
		t.Fatalf("expected argv[2] %q, got %q", want, plan.Argv[2])
	}
	if plan.Dir != root {
		t.Fatalf("expected Dir %q, got %q", root, plan.Dir)
	}
}

func TestEmptyPromptShowsRequiredError(t *testing.T) {
	m, _ := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.handoverPromptErr == "" {
		t.Fatal("expected a required-prompt error")
	}
}

func TestEscInHandoverPromptModeReturnsToBrowse(t *testing.T) {
	m, _ := newBrowseTestModel(t)
	m = pressRune(m, 'n')
	m, _ = enterHandoverPromptMode(m)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != modeBrowse {
		t.Fatalf("expected modeBrowse, got %v", m.mode)
	}
}

// TestBatchedKeystrokesStillPickASpecificHandoverFile is a regression test:
// when terminal input arrives fast enough, bubbletea can deliver several
// keystrokes as a single KeyMsg (Type: KeyRunes, Runes: []rune{'H','j','j'})
// instead of one KeyMsg per key. Reproduced live via a pty-driven claudenator
// run where pressing H, j, j, enter in quick succession landed as one batched
// KeyMsg string "Hjj" that matched no switch case and was silently dropped,
// so the handover file picker never advanced past "(none)".
func TestBatchedKeystrokesStillPickASpecificHandoverFile(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "sessA.md")
	mustWriteHandoverFile(t, root, "sessB.md")
	m = pressRune(m, 'n')

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H', 'j', 'j'}})
	m = updated.(Model)
	if m.mode != modeHandoverPick {
		t.Fatalf("expected modeHandoverPick, got %v", m.mode)
	}
	if m.handoverCursor != 2 {
		t.Fatalf("expected cursor at 2 after batched H,j,j, got %d", m.handoverCursor)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.handoverPicked == "" {
		t.Fatal("expected a specific handover file picked, got none")
	}
}

func TestHandoverEndToEndWithOpenCodeProducesPromptArgv(t *testing.T) {
	m, root := newBrowseTestModel(t)
	mustWriteHandoverFile(t, root, "abc123.md")
	m = pressRune(m, 'n')
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	m = updated.(Model)
	if m.mode != modeHandoverPick {
		t.Fatalf("expected modeHandoverPick, got %v", m.mode)
	}
	// Move the cursor down from "(none)" (index 0) onto the handover file
	// entry (index 1).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeToolPick || m.toolPickKind != toolPickHandover {
		t.Fatalf("expected modeToolPick/toolPickHandover after picking a file, got mode=%v kind=%v", m.mode, m.toolPickKind)
	}
	// Move the cursor down from claude-code (index 0) onto opencode (index 1).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // pick opencode
	m = updated.(Model)
	if m.mode != modeHandoverPrompt {
		t.Fatalf("expected modeHandoverPrompt, got %v", m.mode)
	}
	picked := m.handoverPicked
	m = pressRunes(m, "hey continue")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected tea.Quit")
	}
	plan := m.PendingResume()
	if plan == nil {
		t.Fatal("expected a pending resume plan")
	}
	want := []string{"opencode", "--prompt=" + composeHandoverPrompt("hey continue", picked)}
	if len(plan.Argv) != len(want) || plan.Argv[0] != want[0] || plan.Argv[1] != want[1] {
		t.Fatalf("expected argv %v, got %v", want, plan.Argv)
	}
	if plan.Dir != root {
		t.Fatalf("expected Dir %q, got %q", root, plan.Dir)
	}
}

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
