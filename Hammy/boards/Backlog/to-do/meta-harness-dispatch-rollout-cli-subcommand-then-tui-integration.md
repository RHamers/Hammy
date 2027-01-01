---
title: 'Meta-harness: dispatch rollout (CLI subcommand, then TUI integration)'
reporter: Ruben Hamers
priority: medium
links:
    - type: depends-on
      card: meta-harness-headless-adapters-for-claude-code-and-opencode
    - type: depends-on
      card: meta-harness-routing-router-interface-static-rule-table
    - type: depends-on
      card: meta-harness-completion-trigger-standalone-hammy-watch-process
---

## Behaviour

Phase 5 of the meta-harness dispatch plan
(`docs/superpowers/specs/2027-01-01-meta-harness-direction.md`).

Ship `hammy dispatch <card>` as a CLI subcommand first — scriptable and
testable without any TUI wiring. A TUI key to create a dispatch card
from the current session comes only after that subcommand works
end to end.

Land the whole initiative as three reviewable PRs:
1. Dispatch card format ([[meta-harness-dispatch-card-format]]).
2. Adapters ([[meta-harness-headless-adapters-for-claude-code-and-opencode]])
   + the `dispatch` subcommand.
3. TUI surfacing, backed by
   [[meta-harness-routing-router-interface-static-rule-table]] and
   [[meta-harness-completion-trigger-standalone-hammy-watch-process]].

## Open Questions

- None yet; this is sequencing/rollout, not new design.

