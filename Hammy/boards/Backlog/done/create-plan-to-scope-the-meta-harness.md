---
title: Create plan to scope the meta-harness.
description: The new meta harness approach should allow users to kick-off sessions form hammy. We can utilize the recently added handover skill + session start feature to faciclitate some sort of session management. Once an agent is done, regardless of the harness used e.g. claudecode, opencode, antigravity, mistral AI, codex, the coordinating agent should pick up the work similar to how 'subagents' work in existing harnesses. We should delegate work to the appropriate tool/harness and model e.g. claude opus vs. sonnet or haiku depending on the task. (note that different harnesses allow different models, e.g. opencode supports many models of different pricing, free vs. subscrption, with different capabilities).
priority: high
---

## Behaviour

Direction doc:
`docs/superpowers/specs/2027-01-01-meta-harness-direction.md`.

Settles intent, goals/non-goals/anti-goals, and the chosen approach
(card-based, fire-and-forget dispatch, extending the existing handover
skill + new-session flow instead of a parallel mechanism). Explicitly
defers the message-board/watcher mechanism and harness/model routing
logic to their own design passes.

## Open Questions

- Who/what decides the harness + model for a given task — a static rule
  table, or a routing call to an LLM?
- What triggers pickup of a finished dispatch — a polling watcher
  process, a filesystem watch, something else?
- Which harnesses get headless adapters first — likely Claude Code and
  OpenCode, since both are already integrated into Hammy.
