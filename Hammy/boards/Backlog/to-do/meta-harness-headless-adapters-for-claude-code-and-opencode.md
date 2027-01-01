---
title: 'Meta-harness: headless adapters for Claude Code and OpenCode'
reporter: Ruben Hamers
priority: medium
links:
    - type: depends-on
      card: meta-harness-dispatch-card-format
---

## Behaviour

Phase 2 of the meta-harness dispatch plan
(`docs/superpowers/specs/2027-01-01-meta-harness-direction.md`).

Two adapters only, for the two harnesses Hammy already integrates:
- Claude Code: run `claude -p <prompt>` non-interactively.
- OpenCode: run its non-interactive/print mode.

Each adapter reads a dispatch card written per
[[meta-harness-dispatch-card-format]], runs the harness headlessly, and
writes a result card back beside it with `status: done` or `failed`.
Codex, Antigravity, and Mistral AI adapters are explicitly deferred to
later passes — not part of this card.

[[meta-harness-completion-trigger-standalone-hammy-watch-process]] reads
the result cards this produces.

## Open Questions

- Confirm OpenCode's exact non-interactive/print-mode invocation syntax
  before implementing.
