# Hammy as a meta-harness: direction

Scopes the dnj card
[[create-plan-to-scope-the-meta-harness]] ("Create plan to scope the
meta-harness."). This is a direction doc, not a full design — it settles
what Hammy is becoming and why, and leaves the mechanism's details to a
later, separate design pass per task.

## Intent

Hammy started as a session-list-and-resume TUI for Claude Code and
OpenCode. It's evolving into a coordinator: something that can hand a
task to whichever AI coding harness and model fit the job — Claude Code,
OpenCode, Codex, Antigravity, Mistral AI, others later — and pick the
result back up once that work is done, the way a harness's own
subagent/Task tool does today, but across tool boundaries instead of
within one.

## Goals

- A session (human-launched today; agent-initiated later) can delegate a
  task to a different harness + model chosen for that task.
- Dispatch is fire-and-forget: the dispatching side doesn't block on it.
  Something notices when the dispatched work finishes and the
  coordinating session can pick it back up.
- Build on what Hammy already has — the handover skill (writes a card
  describing state and next steps to a well-known path) and the
  new-session flow (`n` in the TUI, already able to seed a session from a
  handover file) — rather than inventing a parallel mechanism.
- Model/harness selection accounts for cost and capability, not just
  which harness: e.g. Claude Opus vs. Sonnet vs. Haiku, or — since
  OpenCode alone exposes many models at different price points, some
  free, some subscription-gated — picking within a harness too.

## Non-goals (this phase)

- The message-board/task-queue data model and its watcher/trigger
  mechanism — deferred; fire-and-forget was decided, the shape of "how
  completion is noticed" is its own design.
- Routing/model-selection logic (rule table vs. an LLM making the call) —
  a separate design question once dispatch itself works end to end.
- Headless adapters for every harness on day one.

## Anti-goals

- Don't become a general-purpose CI/CD or task-queue product. Scope stays
  to coordinating coding-agent sessions across harnesses.
- Don't require a harness's own subagent feature to know about this
  protocol. Hammy drives each harness externally — launches it, reads
  what it produces — rather than integrating with each one's internals.

## Constraints already established

- Today, resuming or starting a session replaces the Hammy process with
  the target CLI (exec + terminal handoff). That only works for one
  interactive foreground session. Background dispatch needs headless /
  non-interactive invocation of whatever harness is chosen (e.g. Claude
  Code's `-p`, Codex's exec mode) — nothing can take over the terminal
  for a fire-and-forget task.
- Harnesses don't expose the same models, and OpenCode alone spans many
  price/capability tiers. Model selection has to be harness-aware, not a
  flat list of models.
- The handover skill + `resolve-path.sh` already establish "write a
  markdown card describing state to a well-known path, for the next
  session to read." That's the natural shape to extend for a dispatch
  request and for its result, rather than designing a new format.

## Approach

Card-based, fire-and-forget dispatch:

1. A session creates a dispatch card — a handover card addressed to a
   specific harness/model instead of "whoever resumes next."
2. Hammy (or something it runs in the background) launches the chosen
   harness headlessly against that card.
3. On completion, the harness's output becomes a result card, written
   back alongside the dispatch card.
4. Something watches for result cards and surfaces them back to the
   coordinating session — where exactly is open (see below).

**Considered and rejected:** blocking/synchronous dispatch (a cross-
harness version of a Task-tool call) — ruled out; Ruben chose
fire-and-forget explicitly. A full message-board/pub-sub system from day
one was also considered and deferred — card-based dispatch is a strict
superset of what the handover mechanism already does, so it's the
smallest step that gets real behavior working before designing anything
more general.

## Open questions (left to later scoping passes)

- Who/what decides the harness + model for a given task — a static rule
  table, or a routing call to an LLM?
- What triggers pickup of a finished dispatch — a polling watcher
  process, a filesystem watch, something else?
- Which harnesses get headless adapters first — likely Claude Code and
  OpenCode, since both are already integrated into Hammy.
