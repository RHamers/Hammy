# Session Handover Skill Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a live Claude Code session write a handover summary to disk via a new `handover` skill, and let claudenator seed a new session's first prompt with a reference to one.

**Architecture:** A `handover` skill (SKILL.md + a bash helper script) ships embedded in the claudenator binary and is installed by a new `claudenator install-skills` subcommand. Separately, claudenator's existing new-session browse screen gains an `H` key that lists any handover files sitting in the directory being browsed, lets the user pick one (or none) and type an opening line, and launches `claude` with that line plus a reference to the file as its first-prompt argv.

**Tech Stack:** Go 1.24, Bubble Tea/Bubbles/Lip Gloss (existing TUI stack), `go:embed`, bash.

**Spec:** `docs/superpowers/specs/2026-12-30-handover-skill-design.md`

## Global Constraints

- Storage: `.claudenator/handovers/<session-id>.md`, relative to the project directory the session runs in.
- Git exclusion only via `.git/info/exclude`, resolved with `git rev-parse --git-path info/exclude` (never a tracked `.gitignore`); skipped silently if the directory isn't a git repo.
- Session ID comes only from `$CLAUDE_CODE_SESSION_ID`; no file-timestamp heuristics.
- The skill and its helper script are embedded in the Go binary (`go:embed`) and installed by `claudenator install-skills` into `~/.claude/skills/handover/`, overwriting idempotently, no prompts.
- New-session prompt seeding is always by reference — `"<typed prompt> - <path>"` — never the file's contents inline.
- `H` in the new-session browse screen triggers the handover flow; plain `enter` there is unchanged from today.

## Review Focus

- `CLAUDE_CODE_SESSION_ID` unset when the helper script runs — it must fail loudly, not silently write to a bogus path.
- Running the helper script outside a git repo — `mkdir`/print-path must still succeed; only the exclude step is skipped.
- Running inside a git worktree checkout (where `.git` is a file, not a directory) — the exclude entry must still land in the real, shared `info/exclude`, not silently no-op.
- Re-running the skill within the same session — must overwrite only that session's own handover file.
- Pressing `H` in a directory with zero handover files — must still prompt for an opening line (not silently fall back to plain `enter`'s bare launch), while plain `enter` itself stays completely unaffected.

---

### Task 1: `internal/handover` — list handover files for a directory

**Files:**
- Create: `internal/handover/handover.go`
- Test: `internal/handover/handover_test.go`

**Interfaces:**
- Produces: `handover.List(dir string) ([]string, error)` — returns paths relative to `dir` (e.g. `.claudenator/handovers/abc123.md`), sorted by modification time, most recent first. Returns `(nil, nil)` if `.claudenator/handovers/` doesn't exist. Non-`.md` files are ignored.

- [ ] **Step 1: Write failing tests**

```go
func TestListReturnsNilWhenHandoversDirMissing(t *testing.T) {
    got, err := handover.List(t.TempDir())
    if err != nil || got != nil {
        t.Fatalf("expected (nil, nil), got (%v, %v)", got, err)
    }
}

func TestListReturnsMdFilesMostRecentFirst(t *testing.T) {
    dir := t.TempDir()
    hdir := filepath.Join(dir, ".claudenator", "handovers")
    os.MkdirAll(hdir, 0o755)
    os.WriteFile(filepath.Join(hdir, "old.md"), []byte("x"), 0o644)
    os.Chtimes(filepath.Join(hdir, "old.md"), oldTime, oldTime)
    time.Sleep(10 * time.Millisecond)
    os.WriteFile(filepath.Join(hdir, "new.md"), []byte("x"), 0o644)
    os.WriteFile(filepath.Join(hdir, "ignore.txt"), []byte("x"), 0o644)

    got, err := handover.List(dir)
    want := []string{".claudenator/handovers/new.md", ".claudenator/handovers/old.md"}
    // assert err == nil, got == want
}
```

- [ ] **Step 2: Run tests, verify they fail** (package/function don't exist)
- [ ] **Step 3: Implement `List`** in `internal/handover/handover.go`, mirroring `internal/browse.Subdirs`'s style: `os.ReadDir` + `os.Stat` for mtimes, `filepath.Ext(name) == ".md"` filter, `sort.Slice` by mtime descending. Return `nil, nil` (not an error) when `os.ReadDir` fails with `os.IsNotExist`.
- [ ] **Step 4: Run tests, verify they pass**
- [ ] **Step 5: Commit** (`feat: list handover files for a directory`)

---

### Task 2: `internal/skills` — embed and install the handover skill

**Files:**
- Create: `internal/skills/handover/SKILL.md`
- Create: `internal/skills/handover/resolve-path.sh`
- Create: `internal/skills/install.go`
- Test: `internal/skills/install_test.go`
- Test: `internal/skills/resolvepath_test.go`

**Interfaces:**
- Produces: `skills.Install(skillsDir string) error` — writes the embedded `SKILL.md` and `resolve-path.sh` to `skillsDir/handover/`, creating the directory, overwriting any existing files, making the script executable (`0o755`).

**`SKILL.md` content** (written directly, not test-driven — it's prose the model follows):
- Frontmatter `name: handover`, a `description` covering when to use it (ending a session deliberately, wanting the next claudenator-started session to pick up where it left off).
- Instructions: run `resolve-path.sh` (it prints the exact file path to write to, creating `.claudenator/handovers/` and the git exclude entry as needed), then write a concise markdown summary to that exact path with the Write tool — sections for what happened, decisions made, current state, next steps, written for a future session with no other context (modeled on `/compact`'s summarization, per issue #5). Tell the user, in one line, which file it saved to.

**`resolve-path.sh` content:**
```bash
#!/usr/bin/env bash
set -euo pipefail
session_id="${CLAUDE_CODE_SESSION_ID:?CLAUDE_CODE_SESSION_ID is not set}"
dir=".claudenator/handovers"
mkdir -p "$dir"
if git_exclude=$(git rev-parse --git-path info/exclude 2>/dev/null); then
  line=".claudenator/"
  grep -qxF "$line" "$git_exclude" 2>/dev/null || printf '%s\n' "$line" >> "$git_exclude"
fi
echo "$dir/$session_id.md"
```

- [ ] **Step 1: Write `internal/skills/handover/SKILL.md` and `internal/skills/handover/resolve-path.sh`** with the content above (`chmod +x resolve-path.sh` locally so the embedded perms/behavior are obvious, though `go:embed` itself doesn't preserve exec bit — `Install` sets `0o755` explicitly).

- [ ] **Step 2: Write failing tests for `Install`**

```go
func TestInstallWritesBothFilesExecutableScript(t *testing.T) {
    dir := t.TempDir()
    if err := skills.Install(dir); err != nil { t.Fatal(err) }
    md, _ := os.ReadFile(filepath.Join(dir, "handover", "SKILL.md"))
    if !strings.Contains(string(md), "resolve-path.sh") { t.Fatal("SKILL.md doesn't mention resolve-path.sh") }
    info, _ := os.Stat(filepath.Join(dir, "handover", "resolve-path.sh"))
    if info.Mode().Perm()&0o100 == 0 { t.Fatal("script is not executable") }
}

func TestInstallOverwritesExistingFiles(t *testing.T) {
    dir := t.TempDir()
    skills.Install(dir)
    stale := filepath.Join(dir, "handover", "SKILL.md")
    os.WriteFile(stale, []byte("stale"), 0o644)
    skills.Install(dir)
    got, _ := os.ReadFile(stale)
    if string(got) == "stale" { t.Fatal("expected overwrite") }
}
```

- [ ] **Step 3: Run tests, verify they fail**
- [ ] **Step 4: Implement `Install`** in `internal/skills/install.go` with `//go:embed handover/SKILL.md` and `//go:embed handover/resolve-path.sh` vars, `os.MkdirAll` + two `os.WriteFile` calls (`0o644` for the markdown, `0o755` for the script).
- [ ] **Step 5: Run tests, verify they pass**

- [ ] **Step 6: Write failing tests for `resolve-path.sh`'s behavior** (shelled out via `exec.Command("bash", scriptPath)` with `Dir` and `Env` set per case; requires `bash` and `git` on `PATH`, and the embedded script's real path — read it via `os.ReadFile` of the embedded file written out by a prior `Install` call into a temp dir, or reference `internal/skills/handover/resolve-path.sh` directly by source path since the test lives in the same module)

```go
func TestResolvePathFailsLoudlyWithoutSessionID(t *testing.T) {
    dir := t.TempDir()
    cmd := exec.Command("bash", scriptPath)
    cmd.Dir = dir
    cmd.Env = []string{"PATH=" + os.Getenv("PATH")} // no CLAUDE_CODE_SESSION_ID
    if err := cmd.Run(); err == nil {
        t.Fatal("expected non-zero exit when session id is unset")
    }
}

func TestResolvePathSkipsExcludeOutsideGitRepo(t *testing.T) {
    dir := t.TempDir() // no git init
    out := runResolvePath(t, dir, "sess1")
    if out != ".claudenator/handovers/sess1.md" { t.Fatalf("got %q", out) }
    // assert dir/.claudenator/handovers exists; no error occurred
}

func TestResolvePathAddsExcludeEntryIdempotently(t *testing.T) {
    dir := t.TempDir()
    runGit(t, dir, "init")
    runResolvePath(t, dir, "sess1")
    runResolvePath(t, dir, "sess1") // run twice
    excludeContent, _ := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
    if strings.Count(string(excludeContent), ".claudenator/") != 1 {
        t.Fatalf("expected exactly one exclude entry, got: %q", excludeContent)
    }
}

func TestResolvePathPathIsUniquePerSessionID(t *testing.T) {
    dir := t.TempDir()
    outA := runResolvePath(t, dir, "sessA")
    outB := runResolvePath(t, dir, "sessB")
    if outA == outB {
        t.Fatalf("expected distinct paths per session, got %q for both", outA)
    }
}

func TestResolvePathWorksFromInsideAWorktree(t *testing.T) {
    main := t.TempDir()
    runGit(t, main, "init")
    runGit(t, main, "commit", "--allow-empty", "-m", "init")
    wt := t.TempDir()
    runGit(t, main, "worktree", "add", wt, "-b", "wt-branch")
    runResolvePath(t, wt, "sess1")
    excludeContent, _ := os.ReadFile(filepath.Join(main, ".git", "info", "exclude"))
    if !strings.Contains(string(excludeContent), ".claudenator/") {
        t.Fatal("expected exclude entry in the main repo's shared info/exclude")
    }
}
```

- [ ] **Step 7: Run tests, verify they fail** (or pass only because the script is already correct — if so, note it and move on)
- [ ] **Step 8: Fix `resolve-path.sh` if any case fails**, re-run until all pass
- [ ] **Step 9: Commit** (`feat: embed and install the handover skill`)

---

### Task 3: `claudenator install-skills` subcommand

**Files:**
- Modify: `main.go`
- Modify: `main_test.go`

**Interfaces:**
- Consumes: `skills.Install(skillsDir string) error` (Task 2).
- Produces: `installSkillsRequested(args []string) bool` (mirrors `versionRequested`).

- [ ] **Step 1: Write failing tests**

```go
func TestInstallSkillsRequestedRecognizesArg(t *testing.T) {
    if !installSkillsRequested([]string{"install-skills"}) {
        t.Fatal("expected install-skills to be recognized")
    }
}

func TestInstallSkillsRequestedFalseForOtherArgs(t *testing.T) {
    if installSkillsRequested(nil) || installSkillsRequested([]string{"--version"}) {
        t.Fatal("expected unrelated args to not match")
    }
}
```

- [ ] **Step 2: Run tests, verify they fail**
- [ ] **Step 3: Implement** `installSkillsRequested` in `main.go` (same shape as `versionRequested`), and in `main()`, after the existing version check, branch on it: resolve `home`, call `skills.Install(filepath.Join(home, ".claude", "skills"))`, print the install path on success or the error to stderr with `os.Exit(1)` on failure, then `return`.
- [ ] **Step 4: Run tests, verify they pass**
- [ ] **Step 5: Commit** (`feat: add claudenator install-skills subcommand`)

---

### Task 4: Browse-mode `H` key — list and pick a handover file

**Files:**
- Create: `internal/ui/handover.go`
- Create: `internal/ui/handover_test.go`
- Modify: `internal/ui/model.go` (new `mode` const, new `Model` fields)

**Interfaces:**
- Consumes: `handover.List(dir string) ([]string, error)` (Task 1).
- Produces: `modeHandoverPick` mode const; `Model.handoverEntries []string`, `Model.handoverCursor int`; `(m Model) beginHandover() (tea.Model, tea.Cmd)`; `(m Model) updateHandoverPickMode(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd)`; `(m Model) handoverPickView() string`. `beginHandover` is wired into `updateBrowseMode`'s switch under `case "H":`.

Behavior: `beginHandover` calls `handover.List(m.browseCurrent)`. If it returns no entries, skip straight to the prompt step (Task 5's `beginHandoverPrompt`, called with `picked: ""`) rather than showing an empty picker. If it returns entries, enter `modeHandoverPick` with cursor 0 meaning "(none)" and entries 1..n meaning `handoverEntries[cursor-1]`; `j`/`k` move the cursor, `enter` calls `beginHandoverPrompt` with the picked path (or `""` for "(none)"), `esc`/`q`/`ctrl+c` return to `modeBrowse`/quit as the other browse-mode keys already do.

- [ ] **Step 1: Write failing tests**

```go
func TestHKeyWithNoHandoverFilesGoesStraightToPrompt(t *testing.T) {
    m, _ := newBrowseTestModel(t) // no .claudenator/handovers present
    m = pressRune(m, 'n')
    updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
    m = updated.(Model)
    if m.mode != modeHandoverPrompt { t.Fatalf("expected modeHandoverPrompt, got %v", m.mode) }
    if m.handoverPicked != "" { t.Fatalf("expected no file picked, got %q", m.handoverPicked) }
}

func TestHKeyWithHandoverFilesEntersPickMode(t *testing.T) {
    m, root := newBrowseTestModel(t)
    mustWriteHandoverFile(t, root, "abc123.md")
    m = pressRune(m, 'n')
    updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
    m = updated.(Model)
    if m.mode != modeHandoverPick { t.Fatalf("expected modeHandoverPick, got %v", m.mode) }
    if len(m.handoverEntries) != 1 { t.Fatalf("expected 1 entry, got %v", m.handoverEntries) }
}

func TestEscInHandoverPickModeReturnsToBrowse(t *testing.T) {
    m, root := newBrowseTestModel(t)
    mustWriteHandoverFile(t, root, "abc123.md")
    m = pressRune(m, 'n')
    m, _ = pressKeyType(m, 'H', tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
    updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
    m = updated.(Model)
    if m.mode != modeBrowse { t.Fatalf("expected modeBrowse, got %v", m.mode) }
}

func TestPlainEnterInBrowseModeIsUnaffectedByHandoverFiles(t *testing.T) {
    // regression: existing TestEnterInBrowseModeSetsPendingResumeAndQuits
    // behavior must hold even when handover files exist in the directory.
    m, root := newBrowseTestModel(t)
    mustWriteHandoverFile(t, root, "abc123.md")
    m = pressRune(m, 'n')
    updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
    m = updated.(Model)
    plan := m.PendingResume()
    if plan == nil || len(plan.Argv) != 1 || plan.Argv[0] != "claude" {
        t.Fatalf("expected unchanged bare-launch argv, got %v", plan)
    }
}
```

(`mustWriteHandoverFile(t, dir, name)` is a small test helper added in `handover_test.go` that `os.MkdirAll`s `.claudenator/handovers` under `dir` and writes `name` into it.)

- [ ] **Step 2: Run tests, verify they fail**
- [ ] **Step 3: Implement** `modeHandoverPick` in `model.go` (const + `handoverEntries`/`handoverCursor` fields), and `beginHandover`/`updateHandoverPickMode`/`handoverPickView` in `handover.go`, following `browse.go`'s existing structure (`beginBrowse`/`updateBrowseMode`/`browseView`) for style. Wire `case "H": return m.beginHandover()` into `updateBrowseMode`'s switch (next to the existing `case "enter":`), matching how `updateNormalMode` already delegates to `beginResume`/`beginBrowse`. Wire `modeHandoverPick` into `Model.View()`'s dispatch.
- [ ] **Step 4: Run tests, verify they pass**
- [ ] **Step 5: Commit** (`feat: list and pick a handover file with H in the new-session browser`)

---

### Task 5: Handover prompt mode — compose and launch

**Files:**
- Modify: `internal/ui/handover.go`
- Modify: `internal/ui/handover_test.go`
- Modify: `internal/ui/model.go` (new `mode` const, new `Model` fields, `textinput` init in `New()`)

**Interfaces:**
- Consumes: `Model.browseCurrent` (existing), the picked path from Task 4.
- Produces: `modeHandoverPrompt` mode const; `Model.handoverPicked string`, `Model.handoverPromptInput textinput.Model`, `Model.handoverPromptErr string`; `(m Model) beginHandoverPrompt(picked string) (tea.Model, tea.Cmd)`; `(m Model) updateHandoverPromptMode(keyMsg tea.KeyMsg) (tea.Model, tea.Cmd)`; `(m Model) handoverPromptView() string`; `composeHandoverPrompt(typed, picked string) string`.

Behavior: `composeHandoverPrompt` trims `typed`; if `picked == ""` returns the trimmed text alone, else returns `typed + " - " + picked`. Enter in `modeHandoverPrompt`: if the trimmed input is empty, set `handoverPromptErr = "prompt is required"` and stay; otherwise set `m.pendingResume = &resume.Plan{Argv: []string{"claude", composeHandoverPrompt(...)}, Dir: m.browseCurrent}` and `tea.Quit` — mirroring `forkname.go`'s `updateForkNameMode` shape. `esc` returns to `modeBrowse`, clearing the input and error (mirrors `beginFork`/`updateForkNameMode`'s esc handling).

- [ ] **Step 1: Write failing tests**

```go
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
    if cmd == nil { t.Fatal("expected tea.Quit") }
    plan := m.PendingResume()
    if plan == nil || plan.Argv[1] != "hey continue" || plan.Dir != root {
        t.Fatalf("unexpected plan: %+v", plan)
    }
}

func TestEmptyPromptShowsRequiredError(t *testing.T) {
    m, _ := newBrowseTestModel(t)
    m = pressRune(m, 'n')
    m, _ = enterHandoverPromptMode(m)
    updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
    m = updated.(Model)
    if m.handoverPromptErr == "" { t.Fatal("expected a required-prompt error") }
}

func TestEscInHandoverPromptModeReturnsToBrowse(t *testing.T) {
    m, _ := newBrowseTestModel(t)
    m = pressRune(m, 'n')
    m, _ = enterHandoverPromptMode(m)
    updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
    m = updated.(Model)
    if m.mode != modeBrowse { t.Fatalf("expected modeBrowse, got %v", m.mode) }
}
```

- [ ] **Step 2: Run tests, verify they fail**
- [ ] **Step 3: Implement** `modeHandoverPrompt` (const + fields) in `model.go`, initialize `handoverPromptInput := textinput.New(); handoverPromptInput.Prompt = "Prompt: "` in `New()` alongside `filterInput`/`forkNameInput`. Implement `beginHandoverPrompt`, `updateHandoverPromptMode`, `handoverPromptView`, `composeHandoverPrompt` in `handover.go`, following `forkname.go`'s shape. Wire `modeHandoverPrompt` into `Model.View()`'s dispatch. Update `browseView()`'s hint line to add `H: new session with handover` alongside the existing `enter: launch here` text.
- [ ] **Step 4: Run tests, verify they pass**
- [ ] **Step 5: Commit** (`feat: compose and launch a handover-seeded new session`)

---

### Task 6: Document `install-skills` and the `H` key

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Add `install-skills` to the Usage section** — one line: run `claudenator install-skills` once to install the handover skill to `~/.claude/skills/handover/`.
- [ ] **Step 2: Add `H` to the New-session browser (`n`) subsection** — describe it alongside the existing `enter`/`esc` bullets: lists any `.claudenator/handovers/*.md` files in the directory being browsed, lets you pick one (or skip) and type an opening line, then launches with that line plus a reference to the file.
- [ ] **Step 3: Note the `.claudenator/handovers/` convention** — one line: written by the `handover` skill, excluded from git via `.git/info/exclude`, never committed.
- [ ] **Step 4: Commit** (`docs: document install-skills and the handover key`)
