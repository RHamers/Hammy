---
title: 'Meta-harness: dispatch card format'
reporter: Ruben Hamers
priority: medium
links:
    - type: relates-to
      card: create-plan-to-scope-the-meta-harness
---

## Behaviour

Phase 1 of the meta-harness dispatch plan. See
`docs/superpowers/specs/2027-01-01-meta-harness-direction.md` for the
direction this builds on.

Extend the handover front-matter with `target-harness`, `target-model`,
`task-type`, `status`. `status` values: `pending`, `running`, `done`,
`failed`. New `.hammy/dispatch/` directory holds these cards;
`.hammy/handovers/` is untouched and keeps serving the existing
human-driven flow.

Everything else in this initiative ([[meta-harness-headless-adapters-for-claude-code-and-opencode]],
[[meta-harness-routing-router-interface-static-rule-table]],
[[meta-harness-completion-trigger-standalone-hammy-watch-process]])
depends on this format existing first.

## Open Questions

- Exact field names and the `status` enum should be nailed down here,
  since every later phase reads/writes this format.
