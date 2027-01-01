# Responsive layout + handover preview — design

## Intent and why

GitHub issue #11: when starting a new session from a handover, the
contents of the handover card should be visible on screen, beside the
prompt you're typing — the compose-prompt screen today is a small
bordered box floating in an otherwise empty terminal, and handover
files are markdown, so there's an open question of rendering them
properly rather than as raw text.

Digging into the UI (`internal/ui`) surfaced the root cause: the whole
app ignores terminal size. `Model.Update` only switches on
`tea.KeyMsg`; every other message type, including `tea.WindowSizeMsg`,
is silently dropped. Every panel is a hardcoded constant — the session
browser's "last message" `viewport.Model` is `viewport.New(80, 6)`, the
handover prompt's `textarea.Model` is `SetWidth(76)/SetHeight(5)` — so
however large the terminal actually is, the UI renders as if it were a
fixed small window. Fixing that properly, once, at the model level, and
then using it for the handover preview is the point of this change,
rather than bolting a one-off fixed-size panel onto the prompt screen
the same way everything else was built.

## Goals

- The model tracks the real terminal size (`tea.WindowSizeMsg`) and
  keeps it current across resizes, for the lifetime of the program.
- Composing the opening prompt for a session started from a handover
  shows the full content of the picked handover file **beside** the
  prompt box (horizontal split), rendered as markdown. The split only
  applies when a file was actually picked (`handoverPicked != ""`); if
  the handover step was entered with nothing to preview — no handover
  files existed, or "(none)" was chosen — the compose-prompt screen
  stays the single centered box it is today. There is no third,
  "split with an empty pane" state.
- That preview pane scrolls when the content is taller than the pane,
  without interfering with typing in the prompt box.
- The handover file-picker shows a live, markdown-rendered preview of
  the highlighted file as the cursor moves — mirrors the pattern the
  session browser already uses (table + "last message" viewport).
- The main session browser's table and "last message" preview use the
  terminal's actual size instead of the current fixed dimensions.
- Nothing panics or renders garbage on a very small terminal, or on the
  very first frame before a `WindowSizeMsg` has arrived.

## Non-goals

- Rebalancing the session table's *column* widths (`Dir`, `Branch`,
  etc. in `columns()`). Only the table's height and the "last message"
  viewport's width/height become responsive; column widths stay as
  they are today. That's a cosmetic change in a different register and
  isn't what issue #11 asked for.
- Reworking the directory-browse screen (`browseView`), the tool-picker
  screen (`toolPickView`), or the confirm/fork-name prompts. They're
  short plain-text lists with nothing fixed-size to stretch; "use the
  space we have" doesn't currently apply to them. They get the same
  window-size state for free, so a future change that gives them
  something worth resizing doesn't need to re-thread anything.
- A general-purpose scrollable/resizable-pane framework. This wires one
  concrete capability (real terminal dimensions in the model, used by
  the views above) — not a reusable layout library.

## Anti-goals

- Flicker or visibly broken frames while resizing.
- A crash, or a viewport/table left at width/height 0, if the terminal
  is smaller than some panel's minimum sensible size, or if rendering
  happens before the first `WindowSizeMsg`.
- Forcing a light/dark color scheme for the rendered markdown instead
  of respecting the terminal's own profile (same as the rest of the
  app, which already relies on `lipgloss`/`termenv` auto-detection).

## Constraints

- No change to `resume.Plan`, the `session.Provider` interface, or how
  a chosen tool is launched — this is view-layer only.
- Keep the single full-screen `tea.WithAltScreen()` program; no new
  windows, no dropping out of the alt screen.
- New dependency: `github.com/charmbracelet/glamour`, already in the
  same family as `bubbletea`/`bubbles`/`lipgloss` this project uses.
  Render with the preview pane's *current* width so markdown re-wraps
  correctly after a resize, rather than once at a fixed width.
- Existing tests (`model_test.go`, `view_test.go`, `handover_test.go`,
  `preview_test.go`, etc.) keep passing; new behavior gets new/updated
  tests in the same files/conventions.

## Approaches

**A — Thread `tea.WindowSizeMsg` through `Model` (chosen).** Add
`width`/`height` fields to `Model`, handle `tea.WindowSizeMsg` once at
the top of `Update()` (before the current key-message-only branch),
and have each affected view size its own panes from those two fields,
using the resize hooks `bubbles` already exposes
(`viewport.SetWidth/SetHeight`, `table.SetWidth/SetHeight`,
`textarea.SetWidth/SetHeight`). This is exactly what `WindowSizeMsg`
exists for, and is a small, local change per view.

**B — Query the terminal directly at render time** (e.g.
`golang.org/x/term.GetSize` inside `View()`). Rejected: `View()` can't
trigger a re-render on its own when a resize happens — bubbletea only
re-renders on a message — so this would still need `WindowSizeMsg` to
know *when* to re-check, making the direct query redundant, and it
fights the alt-screen renderer's assumptions about who owns size.

**C — Replace the current fixed constants with bigger fixed constants**
(e.g. 120×40). Rejected: doesn't adapt to the actual terminal, directly
contradicts "use as much screen as we can," and still breaks (now in
the opposite direction) on a smaller terminal.

## What's decided

- The handover-prompt screen splits **horizontally**: prompt box on one
  side, markdown-rendered handover content on the other.
- Window-size tracking is added once, at the `Model` level, as standing
  infrastructure — not a handover-specific hack — per the "this should
  hold for the entire app" direction. It is applied now everywhere
  there is currently something fixed-size to stretch (session browser,
  handover picker, handover prompt); screens with nothing fixed-size
  are left alone (see Non-goals).
- Markdown is rendered with `glamour`.
- The main session browser's table/preview height split (goal 5) is
  settled the same way as the other two ratios left to the builder
  below: the table gets priority with a floor on visible rows, the
  "last message" preview takes the remainder with its own floor.

## Left to the builder

- The exact split ratio/arrangement for the handover-prompt screen
  (prompt box width vs. preview pane width) and for the handover-picker
  screen (file list width vs. live-preview width) — pick something
  that reads well and is consistent with this codebase's existing
  `lipgloss` border/padding conventions (e.g. the current
  `handoverPromptView`'s `RoundedBorder()` + `Padding(0, 1)`).
- Minimum-size clamps so a tiny terminal never drives a computed
  width/height to zero or negative — pick sane floors.
- Which key(s) scroll the handover-prompt preview pane without
  colliding with the `textarea`'s own key bindings, given that mode
  feeds nearly every keystroke to the textarea
  (`mode.isTextInput()`) — try `PgUp`/`PgDn` first; fall back to
  something else (e.g. `ctrl+up`/`ctrl+down`) if `bubbles`' textarea
  already claims those.
- Whether the handover-*picker* screen's live preview needs its own
  scroll handling, given `j`/`k` there already move the file-list
  cursor — a reasonable default is a top-anchored, non-scrolling
  preview there (the full content is scrollable one screen later, on
  the prompt-compose step) unless the builder finds that visibly
  inadequate.
- Whether to re-render the glamour output on every live resize event or
  only when a handover-related screen is (re-)entered — recommend
  re-rendering on resize (resizes are infrequent, human-triggered, and
  stale word-wrap would look broken), but this has no correctness
  impact either way.
- Test strategy for size-dependent rendering — follow whatever
  convention `view_test.go`/`model_test.go` already use (asserting on
  content/behavior, not exact byte-for-byte layout strings), checking
  rendering at a couple of injected `width`/`height` values rather than
  only the real terminal's.
