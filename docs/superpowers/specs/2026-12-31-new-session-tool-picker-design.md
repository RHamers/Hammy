# New Session Tool Picker — Design

## Intent

Starting a new session (`n`, with or without handover `H`) is hardcoded to
launch `claude`. The user wants to pick which tool — Claude Code or
OpenCode, for now — right before launch, for both the plain and handover
paths.

## Goals

- Plain new session (`n` → browse → `enter`): after picking a directory,
  pick a tool, then launch.
- New session with handover (`n` → browse → `H`): pick a handover file (or
  `(none)`, as today), then pick a tool, then type the prompt, then launch.
- Adding a third tool later costs one new package + one `buildProviders`
  line + one `ui/toolstyle.go` map entry — same promise the OpenCode
  provider work already established for resume/delete/restore.

## Non-goals / anti-goals

- No new CLI flags, no config file, no remembering the last-picked tool
  across launches — always starts from the first provider alphabetically.
- Not reworking `browse`/`handover`'s own navigation; the tool picker is a
  new step inserted into the existing flow, not a redesign of it.

## Decided in conversation

- **Ordering:** tool is picked *last*, right before launch — not right
  after pressing `n`. Plain flow: directory → tool → launch. Handover
  flow: directory → handover file → tool → prompt → launch.

## Approach

`session.Provider` gains one method, following the exact shape `ResumeArgv`
already established — the provider owns its own CLI invocation, the UI
never hardcodes a binary name:

```go
// NewArgv returns the argv to launch a brand-new session. An empty
// prompt starts an empty interactive session; a non-empty prompt seeds
// it as the opening message.
NewArgv(prompt string) []string
```

- `claudecode.Provider.NewArgv("")` → `["claude"]`.
  `NewArgv(prompt)` → `["claude", "--", prompt+" "]` — this is the exact
  trick `ui/handover.go` already uses today (the trailing space and `--`
  guard against the prompt being parsed as a flag or a registered claude
  subcommand); it moves from the UI into the provider, since the UI
  should no longer know any CLI-specific argv tricks for either tool.
- `opencode.Provider.NewArgv("")` → `["opencode"]`.
  `NewArgv(prompt)` → `["opencode", "--prompt=" + prompt]` — confirmed via
  `opencode --help`: the top-level `--prompt`/`-p` flag ("Prompt to use")
  is the equivalent seeding mechanism. Using the `--prompt=value` form
  (not a separate argv element) so a prompt starting with `-` can't be
  misread as another flag — the same class of defensive trick as claude's
  `--`/trailing-space.

The alternative — a hardcoded `if tool == "opencode" {...}` switch inside
`ui/browse.go`/`ui/handover.go` — was ruled out: it's exactly the pattern
the prior OpenCode-provider work replaced for resume/delete/restore, and
would make this feature's own extensibility promise false the moment a
third tool was added.

## UI changes

- New mode `modeToolPick`, new file `internal/ui/toolpick.go`, modeled
  directly on `handoverPickView`/`updateHandoverPickMode` (a `j`/`k`/
  `enter`/`esc` list, cursor starts at index 0).
- Tool list is `sortedProviderNames(m.providers)` (alphabetical — only
  two providers exist, and this happens to put Claude Code first, the
  current default), each rendered via a new `toolDisplayNames` map in
  `internal/ui/toolstyle.go`: `{claudecode.ProviderName: "Claude Code",
  opencode.ProviderName: "OpenCode"}` — same file that already owns
  `toolLabels` and `toolAliases`, so one file holds every provider's
  UI-facing strings. (My call: along the way, delete the orphaned, unused
  `opencode.Label` constant in `opencode.go` — it predates this feature,
  was never referenced anywhere, and this map now properly owns that
  concept.)
- New `Model` fields: `toolPickKind` (`toolPickPlain` | `toolPickHandover`
  — which flow is mid-flight), `toolPickCursor int`, `newSessionTool
  string` (carries the chosen provider name from the tool-pick step
  through to the handover prompt's submit step, the one place it's
  needed one step later).
- `browse.go`'s `case "enter"` now calls `m.beginToolPick(toolPickPlain)`
  instead of building the argv directly; picking a tool there looks up
  `provider.NewArgv("")` and quits immediately (no prompt step — matches
  today's plain-enter behavior).
- `handover.go`'s `updateHandoverPickMode`'s `case "enter"` now calls
  `m.beginToolPick(toolPickHandover)` after recording the picked file,
  instead of going straight to `beginHandoverPrompt`. Picking a tool there
  stores it in `newSessionTool` and *then* calls `beginHandoverPrompt`
  (unchanged) to get the typed prompt.
- `updateHandoverPromptMode`'s submit path builds the argv via
  `m.providers[m.newSessionTool].NewArgv(composeHandoverPrompt(typed,
  m.handoverPicked))` instead of hardcoding `"claude"`.
- `esc` from the tool picker goes back to `modeBrowse` either way — this
  matches the existing shallow-back-navigation convention already used by
  `handoverPromptMode`'s own `esc` (it also returns straight to
  `modeBrowse`, not one step back), not a navigation stack.
- Every existing fake/stub `session.Provider` in tests (5 files:
  `main_test.go`, `internal/resume/resume_test.go`,
  `internal/procscan/procscan_test.go`, `internal/ui/resume_test.go`,
  `internal/ui/forkname_test.go`) gets a trivial `NewArgv` method — the
  same mechanical addition as when `Restore` was added for the OpenCode
  provider.
- README's `n` / `H` key-help lines get updated to mention the tool-pick
  step.

## Risk

`opencode --prompt`'s exact submit-vs-prefill behavior, and whether the
`--prompt=value` form safely handles a prompt starting with `-`, haven't
been run end-to-end — launching a real session hands the process off via
`syscall.Exec`, so this is fundamentally a manual smoke test, not
something a test suite can verify. Same category as the still-open
`opencode session import` risk from the OpenCode provider PR. Worth a
quick manual check once this lands.
