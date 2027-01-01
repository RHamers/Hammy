---
title: 'Meta-harness: routing (Router interface + static rule table)'
reporter: Ruben Hamers
priority: medium
links:
    - type: depends-on
      card: meta-harness-dispatch-card-format
---

## Behaviour

Phase 3 of the meta-harness dispatch plan
(`docs/superpowers/specs/2027-01-01-meta-harness-direction.md`).

Define a small `Router` interface: `Pick(taskType) → (harness, model)`.
Ship exactly one implementation now — a static YAML rule table,
`task-type` → harness + model, keyed on the `task-type` field from
[[meta-harness-dispatch-card-format]].

Future-proofing, decided explicitly: an LLM-backed `Router` can slot in
later behind this same interface once real dispatch usage gives it data
to route on. Building that implementation is out of scope here — only
the interface and the static table are.

## Open Questions

- None yet; revisit once the static table has seen real usage and an
  LLM-backed `Router` is actually on the table.
