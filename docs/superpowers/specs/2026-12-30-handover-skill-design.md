# Session handover skill — design

Date: 2026-12-30
Status: proposed

## Intent and why

Claude Code sessions accumulate context that's expensive to rebuild. Today
claudenator can *resume* a session (`enter`, replaying its full history) or
start a brand-new one in a directory (`n`), but a brand-new session starts
with nothing — no matter how much useful context the previous session built
up. Ruben wants a deliberate way to hand that context forward: inside a live
session, invoke a skill that distills what matters into a markdown file,
then later, when starting a fresh session from claudenator, point the new
session at that file so it can read itself back in. This is for cases where
resuming isn't what's wanted — e.g. closing out a working session
deliberately, or starting clean after compacting — but the accumulated
understanding shouldn't be lost.

This closes out GitHub issues #5 ("Add Summary command") and #6 ("Create
new session based on summary"), narrowed to the scope agreed in
conversation: no general claudenator plugin-installation system (yet), no
global `~/.claudenator` storage, and the summary is referenced by path in
the new session's prompt rather than pasted inline.

## Goals

- A Claude Code skill ("handover") that, invoked inside a live session,
  summarizes that session and writes it to a per-session markdown file in
  the current project.
- The storage folder lives inside the project, excluded from git via the
  repo's local `.git/info/exclude` (never a tracked `.gitignore`).
- Re-invoking the skill in the same session overwrites only that session's
  own file; other sessions' handover files are untouched.
- `claudenator install-skills`: a new subcommand on the existing binary
  that writes the skill (and its helper script) out to `~/.claude/skills/`,
  from content embedded in the Go binary at build time. One install, works
  in every project from then on.
- claudenator's existing "start a new session in a directory" flow gains a
  way to seed the new session's first prompt with a reference to a chosen
  handover file from that directory.

## Non-goals

- A general mechanism for claudenator to install arbitrary Claude plugins
  (issue #5's broader framing) — just this one skill, shipped the simplest
  way that works.
- claudenator (the Go binary) summarizing anything itself. Summarization is
  the model's job, inside the live session; claudenator only ships the
  skill and, later, helps pick the resulting file.
- Inlining the handover content into the new session's prompt. Always by
  reference — the new session reads the file itself.
- Automatic cleanup/expiry of old handover files. Out of scope for v1.

## Anti-goals

- A skill that can't reliably find its own session ID and corrupts or
  misattributes another session's handover file.
- An exclude mechanism that touches a tracked `.gitignore`, showing up as a
  diff other contributors have to review.
- A new-session flow that behaves any differently from today's plain `n`
  flow when no handover file exists for that directory.

## Constraints

- claudenator is a single Go binary that exec-replaces itself with `claude`
  for both resume and new-session (see `main.go`'s `syscall.Exec`). Any
  seeded prompt has to end up as an argv element passed to `claude` — no
  daemon, no side channel.
- Claude Code sets `CLAUDE_CODE_SESSION_ID` in the environment of every
  Bash tool subprocess, matching that session's real ID (documented at
  https://code.claude.com/docs/en/env-vars.md). The helper script reads
  this directly — no heuristic, no risk of misattribution even when
  several sessions are live in the same project directory at once (Ruben
  runs Claude Code this way regularly, so this isn't an edge case to
  accept the risk on; it's the normal case to get right).
- Issue #6 suggested `ALT+Return` for the handover-aware new-session key,
  but whether Bubbletea actually receives it depends on the terminal —
  many emulators intercept Alt+Enter themselves before it reaches the
  app. Settled below: use a plain key instead.

## Approaches considered

**A — pure markdown skill, no bundled script.** `SKILL.md` tells the model,
in prose, to run the session-ID lookup, `mkdir`, check/append the exclude
file, and write the summary — all via free-form Bash tool calls. Simplest
to ship (one file), but every mechanical step is redone by the model each
time, with no way to test it and a real chance of subtly wrong behavior
(wrong escaping, skipped exclude check, wrong file picked).

**B — skill + a small bundled helper script.** `SKILL.md` stays short: it
tells the model to run a helper script that prints the exact path to write
to (creating the folder and exclude entry as a side effect), then write the
summary there. The deterministic, fiddly part lives in one script that can
be tested like the rest of this codebase; the model's only job is composing
the actual summary.

**Chosen: B.** Confirmed directly by Ruben — matches this repo's existing
preference for tested, deterministic logic over free-form model steps for
anything mechanical.

## Decisions (settled in conversation)

- **Storage:** `.claudenator/handovers/<session-id>.md`, relative to the
  project directory the session is running in. One file per session;
  re-running the skill in the same session overwrites just that file.
- **Git exclusion:** via `.git/info/exclude` (local to the clone, never
  committed). The helper script resolves its path with
  `git rev-parse --git-path info/exclude` rather than a hardcoded
  `<dir>/.git/info/exclude` join — this repo itself is checked out as a
  worktree, where `.git` is a file pointing elsewhere, so a literal path
  join would silently miss. The script adds the exclude line itself the
  first time it creates the folder, if the entry isn't already there; if
  the directory isn't a git repo at all (`git rev-parse` fails), it skips
  the exclude step entirely rather than erroring — writing the handover
  file still works without it.
- **Packaging:** `SKILL.md` plus a helper script live under a new
  top-level directory in this repo (e.g. `skills/handover/`), embedded into
  the claudenator binary via `go:embed` at build time — no separate
  download or package step at install time.
- **Install command:** `claudenator install-skills` writes both embedded
  files out to `~/.claude/skills/handover/` (the user-level Claude Code
  skills directory), overwriting on repeat runs (idempotent, no prompts).
  A global, one-time step; works in every project after that.
- **Session-ID lookup:** the helper script reads `$CLAUDE_CODE_SESSION_ID`
  directly (failing loudly, e.g. `"${CLAUDE_CODE_SESSION_ID:?}"`, if it's
  somehow unset) — no file-timestamp heuristic, no possible
  misattribution between concurrent sessions in the same directory.
- **New-session seeding:** claudenator's new-session flow (today bound to
  `n`) gains a way, for the directory currently being browsed, to list any
  `.claudenator/handovers/*.md` files there. The user can pick one (or
  skip, leaving today's behavior unchanged), type their own opening line,
  and the resulting prompt is built as
  `"<typed prompt> - <path to the chosen handover file>"` — always a
  reference, never the file's contents, so the new session reads it itself.
- **Keybinding:** `H` in the new-session browse screen (parallel to the
  main list's capital `F` for fork — a secondary action on a plain
  keypress, no terminal-dependent modifier combo). Plain `enter` in that
  screen is untouched: bare launch, no handover prompt, exactly as today.

## What's left to the builder

- Exact wording/structure of `SKILL.md`'s summarization instructions —
  issue #5 points at "similar to `/compact`" as a starting point; final
  prose is an implementation call.
- Exact spelling of the install subcommand — go with `claudenator
  install-skills` (one word, hyphenated) unless told otherwise.
- Test coverage for: the helper script's exclude-file idempotency
  (including the worktree case) and the TUI's handover-file
  listing/argv-building logic, mirroring the existing `resume`/`browse`
  package test patterns.
- Verify empirically whether a bare `claude "<prompt>"` positional
  argument auto-submits as the session's first turn or only pre-fills the
  input box unsubmitted. If it only pre-fills, say so in the skill/README
  rather than silently falling short of "feed the handover into the
  beginning prompt."
