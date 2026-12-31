# OpenCode provider & pluggable multi-tool sessions — design spec

Date: 2026-12-30

Closes: #7 ("Find OpenCode sessions too")

## Problem

claudenator currently only finds Claude Code sessions. The user also uses
OpenCode, and is considering Google Antigravity and Mistral Vibe. The
`session.Provider` interface was architected from day one for this
("Codex/Gemini support (architected for, not built)" — original design
doc), but a few places in the code quietly assume there is only ever one
provider, or assume every provider is backed by one file per session. This
spec adds a real second provider (OpenCode) and removes those assumptions
so a third and fourth provider are a self-contained addition, not a
refactor.

## Goals

- `claudenator` lists OpenCode sessions alongside Claude Code sessions, in
  the same table.
- Resuming an OpenCode row runs `opencode`, not `claude`.
- Soft-delete/undo works for OpenCode sessions.
- The running-session indicator and the "already running, attach anyway?"
  guard both work for OpenCode sessions.
- The table shows, per row, which tool the session belongs to (a colored
  column), so a mixed list is scannable at a glance.
- Adding a future provider (Antigravity, Mistral Vibe, …) requires: one new
  package implementing `session.Provider` (+ `Restore`), one line
  registering it in `buildProviders`, and one line in the UI's style
  lookup. No changes to `procscan`, `resume`, `trash`, or `ui/model.go`.

## Non-goals

- Antigravity or Mistral Vibe providers. Neither tool is installed on this
  machine; their on-disk formats and resume flags are unverified (sources
  disagree, especially for Antigravity's storage path and Codex's rollout
  compression — not relevant here but illustrates the same risk class).
  Building against documentation alone, untestable, is how you ship a
  provider that silently finds nothing. Out of scope until there's a real
  install to verify against.
- Forking an OpenCode session (`F` key). OpenCode's interactive resume
  (`opencode --session <id>`) has no interactive fork; `--fork` only exists
  on `opencode run`, which is non-interactive (sends one message and exits)
  and isn't a substitute for continuing the TUI. `beginFork` will show an
  error for providers that don't support it rather than attempting a weak
  approximation.
- Git branch for OpenCode sessions. Not recorded per-session in its
  database; left blank rather than shelling out to `git` during `List()`.
- Resizable/responsive table columns. Already fixed-width; out of scope.

## Anti-goals

- Writing to OpenCode's own SQLite database. It has a live WAL
  (`opencode.db-wal`/`-shm` present on this machine), meaning its
  background service can hold it open. claudenator will only ever *read*
  that file directly; any mutation (delete/restore) goes through
  OpenCode's own CLI subcommands, which is the only safe way to not corrupt
  state out from under a running `opencode serve`/service.

## Constraints

- No CGO (static binary goal from the original design doc) — rules out the
  common `mattn/go-sqlite3` driver.
- OpenCode's schema and CLI flags below were confirmed against this
  machine's real `~/.local/share/opencode/opencode.db` (SQLite, not the
  JSONL layout some third-party docs describe for other versions) and
  `opencode --help` / `opencode session --help` output, not guessed from
  docs.

## Approaches considered

Covered in the prior conversation turn and approved; recapped here for the
builder:

1. **Running-process detection**: generalize `procscan` to derive its match
   tokens from each provider's own `ResumeArgv(s, false, "")` instead of
   hardcoding `--resume`, rather than adding a parallel interface method.
   One source of truth.
2. **Delete/undo symmetry**: add `Restore` to `session.Provider` so
   `undo()` dispatches through the owning provider instead of calling
   `trash.Store` directly (today's code only gets away with this because
   there's one provider).
3. **OpenCode delete/restore**: via `opencode session export|delete|import`
   subcommands, never direct SQLite writes.
4. **Tool column**: a provider-name → style lookup living in `ui`, not in
   `session`, so color stays a presentation concern.

Refinement found since that message (detailed under "Restore" below):
`Restore` returns the restored `Session`, not just `error`, because
OpenCode's `session import` is not yet confirmed to preserve the original
session ID (export captures `info.id`; round-tripping it through import
is untested — see Risks).

## Design

### `session.Provider` interface

```go
type Provider interface {
    List() ([]Session, error)
    ResumeArgv(s Session, fork bool, name string) []string
    Delete(s Session) error
    // Restore reverses a prior Delete, returning the session as it now
    // exists (which may differ from the pre-delete Session — e.g. a new
    // provider-assigned ID). Callers must use the returned Session, not
    // the one they passed to Delete.
    Restore(s Session) (Session, error)
}
```

`claudecode.Provider.Restore` wraps the existing `trash.Store.Restore` and
returns `s` unchanged (file-based restore preserves everything exactly).

### `procscan`

Generalize `FindResumeProcess` into something provider-agnostic:

```go
// FindRunningSession scans procRoot for a process whose argv contains,
// anywhere, both s.ID and the argv token that immediately precedes it in
// provider's plain (non-fork) resume invocation — e.g. "--resume" for
// Claude Code, "--session" for OpenCode. This preserves today's exact
// matching behavior for Claude Code (position-independent, no argv[0]
// check) while making the matched flag provider-specific instead of
// hardcoded.
func FindRunningSession(procRoot string, provider session.Provider, s session.Session) (pid int, found bool)
```

Internals: pull `flag := tokenBefore(provider.ResumeArgv(s, false, ""), s.ID)`,
then run the existing directory-scan/cmdline-split loop checking for
`flag` and `s.ID` both present. `FindResumeProcess` goes away; call sites
switch to `FindRunningSession`.

Ripple effects (mechanical, same shape throughout):
- `main.go`'s `findRunning` closure becomes `func(session.Session) (int, bool)`,
  looks up `providers[s.Provider]` internally.
- `ui.Model.findRunning` field, `resume.Prepare`'s `findRunning` param, and
  the two call sites (`beginResume`, `beginDelete`) all take a
  `session.Session` instead of a bare ID string.

### `internal/session/opencode` (new package)

```go
const ProviderName = "opencode"
const Label = "OpenCode" // human-readable, for the UI style map

type Provider struct {
    DBPath   string // ~/.local/share/opencode/opencode.db (or $XDG_DATA_HOME/opencode/opencode.db)
    TrashDir string // ~/.claudenator/trash/opencode/
}
```

- **`List()`**: open `DBPath` **read-only** (`modernc.org/sqlite`, DSN with
  `mode=ro`) each call — no persistent connection held, so claudenator
  never contends with OpenCode's own process for the file. Query
  `session_v2` for non-archived, top-level sessions (`time_archived IS
  NULL AND parent_id IS NULL` — confirmed against the real database that
  84 of 149 rows have a non-null `parent_id`: sub-agent/child sessions,
  not something to show in the picker; this mirrors what OpenCode's own
  `opencode session list` means by "top-level sessions"); for each, pull
  the first and last `session_message` rows with `type='user'` ordered by
  `seq`, parse their `data` JSON for `.text` (same shape as
  `claudecode.extractText`, simpler since `text` is a plain string field
  here, not content blocks — confirmed across real rows, always a plain
  string).
- **Field mapping**: `ID`=`session_v2.id`, `Provider`=`ProviderName`,
  `Dir`=`directory`, `Branch`="" , `LastActive`=`time.UnixMilli(time_updated)`,
  `Name`=`title` (OpenCode always titles a session, unlike Claude Code's
  optional `/rename` — this is intentional and makes OpenCode rows show a
  readable title rather than a raw first prompt, same code path as a named
  Claude Code session), `FilePath`="" (unused by this provider — see Delete).
- **`ResumeArgv(s, fork, name)`**: `["opencode", "--session", s.ID]`.
  `fork` and `name` are ignored (see Non-goals); if `fork` is true, return
  `nil` and let the caller surface "fork not supported for opencode"
  (mirrors how `beginFork`/`resume.Prepare` already handle an empty argv —
  confirm/add that check as part of implementation).
- **`Delete(s)`**: `opencode session export <id>` — **without `--sanitize`**.
  `--sanitize` was this doc's original choice and is wrong: it redacts the
  title to `[redacted:session-title:<id>]` and every message's text to
  `[redacted:text:<id>]` (confirmed directly against the real CLI), which
  makes the trash file a content-free husk and `Restore`'s directory/title
  lookup impossible to satisfy. Validate the captured stdout before doing
  anything destructive: parse it as JSON and confirm `info.id == s.ID`
  (shape confirmed real: `{"info": {...}, "messages": [...]}`); only once
  that holds, write it to `TrashDir/<id>.json` and run
  `opencode session delete <id>`. Because the trash file now holds full,
  unredacted conversation content, write `TrashDir` `0700` and the file
  itself `0600` (tighter than the `0755`/`0644` used elsewhere in this
  codebase). `opencode session delete` is documented as deleting a
  session's child sessions too; this provider does not try to detect,
  warn about, or separately export/restore those children — deleting a
  parent OpenCode session is deliberately left to behave exactly like
  `opencode session delete` does on its own, matching the underlying
  tool's own semantics rather than layering extra logic on top of it. No
  separate `.meta.json` sidecar — use the trash file's own mtime as
  "deleted at" for pruning.
- **`Restore(s)`**: `opencode session import TrashDir/<id>.json --directory <s.Dir>`,
  then look up the session OpenCode actually created. Try `id = s.ID`
  first — inspection of the real CLI's own import logic strongly suggests
  it writes under `info.id` from the export and refuses to import a
  duplicate ID, so the original ID is very likely preserved (still listed
  under Risks as not end-to-end verified). Only if that direct lookup
  finds nothing, fall back to the directory/title heuristic (filtered by
  `parent_id IS NULL AND time_archived IS NULL`, matching title via
  `COALESCE(title, '') = ?` so an empty `Session.Name` can still match a
  real SQL `NULL` title). Return the resolved `Session`, delete the trash
  file.
- **Pruning**: `Provider` also implements an optional
  `Prune(maxAge time.Duration, now time.Time) error` (glob `TrashDir/*.json`,
  compare mtime). `main.go` type-asserts for this against every registered
  provider instead of calling `trashStore.Prune` by name, so a future
  provider can opt in or skip it:

  ```go
  type pruner interface { Prune(maxAge time.Duration, now time.Time) error }
  for _, p := range providers {
      if pr, ok := p.(pruner); ok {
          _ = pr.Prune(30*24*time.Hour, time.Now())
      }
  }
  ```
  (Claude Code's `trash.Store.Prune` is called the same way it is today —
  wrap it with a one-line adapter, or give `claudecode.Provider` its own
  `Prune` that forwards to `p.Trash.Prune`.)

### `main.go`

- `buildProviders` adds `opencode.New(dbPath, trashDir)` to the map
  alongside `claudecode.New(...)`. `dbPath` defaults to
  `$XDG_DATA_HOME/opencode/opencode.db`, falling back to
  `~/.local/share/opencode/opencode.db` when `XDG_DATA_HOME` is unset
  (matches how the rest of main.go already builds paths under `home`).
- Prune loop generalizes as above.
- `findRunning` closure generalizes as above.

### `ui` package

- `Model.undo()` currently calls `m.trashStore.Restore(s.ID)` directly and
  re-adds the pre-delete `Session` (`s`) to `m.all` unchanged — it bypasses
  providers entirely, which is only safe today because there's one
  provider. It must change to dispatch through the owning provider and use
  the *returned* `Session`, mirroring `performDelete`'s existing
  `m.providers[s.Provider]` lookup:

  ```go
  func (m Model) undo() (tea.Model, tea.Cmd) {
      s, ok := m.undoStack.Pop()
      if !ok {
          return m, nil
      }
      provider, ok := m.providers[s.Provider]
      if !ok {
          m.err = fmt.Sprintf("no provider registered for %q", s.Provider)
          return m, nil
      }
      restored, err := provider.Restore(s)
      if err != nil {
          m.err = err.Error()
          return m, nil
      }
      m.all = append(m.all, restored)
      m.refreshVisible()
      return m, nil
  }
  ```
  `Model.trashStore` becomes dead once this lands (it was only ever read
  here) — remove the field and the corresponding parameter from `ui.New`;
  `main.go`'s call site drops the argument it passes today.
- New column, inserted right after the running-indicator column:
  `{Title: "Tool", Width: 4}`. To keep total table width roughly
  unchanged, shrink `Dir` from 40 to 36 (my call — least-used column for
  actually reading at a glance, vs. First prompt/Branch).
- New small lookup (e.g. `internal/ui/toolstyle.go`). **Plain text, not
  lipgloss-styled** — an earlier draft of this doc colored the cell with
  `lipgloss.NewStyle().Foreground(...).Render(label)`, but the bubbles
  `table` component truncates each cell by counting raw bytes/runes, which
  doesn't understand ANSI escape sequences; in any real color terminal
  that corrupted or cut off the cell instead of showing "CC"/"OC". Render
  plain labels only:

  ```go
  var toolLabels = map[string]string{
      claudecode.ProviderName: "CC",
      opencode.ProviderName:   "OC",
  }

  func toolCell(provider string) string {
      label, ok := toolLabels[provider]
      if !ok {
          return "?"
      }
      return label
  }
  ```
  A provider missing from this map renders as a plain `?` rather than
  crashing or panicking on a map miss — that's the signal that a new
  provider needs its one-line entry here, not a bug.
- `rowsFor` inserts `toolCell(s.Provider)` into the row slice.

### New dependency

`modernc.org/sqlite` (pure Go, no CGO) — add via `go get`, pulls in
`modernc.org/libc` and friends transitively. Larger binary than the
current zero-extra-deps build, acceptable trade-off for the static-binary
constraint.

## Testing

- `internal/session/opencode`: table-driven tests against a **fixture**
  SQLite file (create the minimal `session_v2`/`session_message` schema in
  a `testdata/` fixture or in `TestMain` via the same `CREATE TABLE`
  statements read from the real schema, not the user's real database —
  never commit or read real session content in tests). Cover: happy path,
  archived session excluded, no user messages yet (empty first/last),
  missing directory.
- `internal/procscan`: update existing tests for the new signature; add a
  case using an OpenCode-shaped `ResumeArgv` (`--session`) alongside the
  existing Claude Code (`--resume`) case, confirming both match
  independently and don't cross-match each other's flag.
- `internal/ui`: `columns()`/`rowsFor()` tests updated for the new column;
  a style-map test asserting an unknown provider name falls back to `?`
  rather than panicking.
- `Delete`/`Restore` against a real `opencode` binary are **not** unit
  tested (same precedent as `claude --resume` itself — "verified manually
  once built"). Before trusting undo on real data, manually round-trip a
  throwaway OpenCode session (create one, delete it in claudenator, undo,
  confirm it's usable) — see Risks below.

## Risks / things to verify while building, before trusting this on real data

1. **Does `opencode session import` preserve the original session ID?**
   Still unconfirmed end-to-end — `export`'s `info.id` matching the
   original session ID is confirmed (tested against a real session on
   this machine), and the real CLI's own import logic (read directly, not
   guessed) writes under `info.id` from the export and refuses a
   duplicate ID, which strongly suggests the ID round-trips — but an
   actual `import` call was never run (an attempt to test it safely was
   blocked by the local auto-mode permission classifier as a
   destructive/unwanted action, before any write happened). `Restore`
   tries the ID-first lookup on this assumption but falls back to the
   directory/title heuristic, and returns the actual restored `Session`
   rather than trusting the pre-delete copy either way. Verify with a
   disposable session, run with explicit permission, before relying on
   undo for anything you'd miss.
   **Also unverified end-to-end: whether `--sanitize` was the only thing
   wrong, or whether unredacted export/import has some other surprise —
   the manual round-trip test above is the way to find out.**
2. **`opencode session import --directory` semantics** — confirmed the
   flag exists; `opencode session import --help` does not mark it
   "(required)" the way some other flags are, so its required-ness is
   actually unconfirmed (not "confirmed required" as an earlier draft of
   this doc claimed). Also unconfirmed whether it must be a project root
   vs. the exact original session directory. Test both against a
   throwaway session in a subdirectory of a real project.
3. OpenCode's SQLite layout is confirmed only for the version installed on
   this machine right now; a future OpenCode upgrade could change schema.
   `List()` should fail soft (log/skip, not crash) if expected columns or
   tables are missing, same spirit as `claudecode.parseFile` skipping
   unparseable lines.

## What's left to the builder

- Exact SQL (single query with window functions vs. one extra query per
  session for first/last user message) — either is fine; a real session
  list is small enough that N+1 queries are not a performance concern for
  a personal tool.
- Exact wording of the "fork not supported for this provider" error shown
  in the UI.
- Whether `claudecode.Provider` gets a trivial `Prune` forwarding method or
  `main.go`'s adapter wraps `trashStore.Prune` inline — either satisfies
  the optional-interface design above.
