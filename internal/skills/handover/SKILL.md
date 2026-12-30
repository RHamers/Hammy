---
name: handover
description: Use when deliberately ending a Claude Code session and you want the next session (started via claudenator in the same directory) to pick up where this one left off. Writes a concise handover summary to a well-known path so claudenator can surface it to the next session.
---

# Session handover

When the user asks to end the session, wrap up, or hand over to the next
session, do the following:

1. Run `resolve-path.sh` (in this skill's directory). It prints the exact
   file path to write the handover to, creating
   `.claudenator/handovers/` and the git exclude entry as needed. The path
   printed looks like `.claudenator/handovers/<session-id>.md` — or, if
   you've renamed the session,
   `.claudenator/handovers/<name>-<started-at>.md` — relative to the
   repository root (or to the current directory outside a git repository).

2. Write a concise markdown summary to that exact path with the Write tool.
   Write it for a future session that has no other context — the same
   discipline as `/compact`'s summarization. Include these sections:
   - **What happened** — what was worked on this session, briefly.
   - **Decisions made** — choices made and why, especially ones that
     aren't obvious from the code or diff alone.
   - **Current state** — what's done, what's in progress, what's broken.
   - **Next steps** — what the next session should do first.

   Keep it tight. Favor specifics (file paths, commands, open questions)
   over narrative.

3. Tell the user, in one line, which file the handover was saved to.
