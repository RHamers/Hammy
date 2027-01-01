---
title: 'Meta-harness: completion trigger (standalone hammy watch process)'
reporter: Ruben Hamers
priority: medium
links:
    - type: depends-on
      card: meta-harness-dispatch-card-format
    - type: depends-on
      card: meta-harness-headless-adapters-for-claude-code-and-opencode
---

## Behaviour

Phase 4 of the meta-harness dispatch plan
(`docs/superpowers/specs/2027-01-01-meta-harness-direction.md`).

`hammy watch`: a separate long-running process, not tied to the
interactive TUI — dispatches from
[[meta-harness-headless-adapters-for-claude-code-and-opencode]] still
need to be noticed when nobody has Hammy's TUI open. Scans
`.hammy/dispatch/` for finished cards; on each one, calls a `Notifier`
interface: `Notify(originSession, result) error`.

Ship one `Notifier` now: write the result into shared state the TUI
reads on next open, plus an OS-level desktop notification —
harness-agnostic, no per-harness work.

Future milestone, not part of this card: a per-harness `Notifier` that
wakes the originating session directly where a hook exists (Claude
Code's background-task notifications are the only known example
today). Deferred until what each harness actually exposes for this has
been investigated.

## Open Questions

- What does "shared state the TUI reads on next open" look like
  concretely — a file under `.hammy/`, sqlite, something else?
