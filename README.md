# Hammy

*Captain Hammy, a pirate hog who never takes the wheel himself — he snorts
orders at his crew of henchmen and keeps every ship on course.*

A terminal UI for managing [Claude Code](https://claude.com/claude-code) and
[OpenCode](https://opencode.ai) sessions across every project directory on
your machine — list them, resume one, start a fresh one in a directory you
pick, and clean up the ones you don't need anymore. A "Tool" column (`CC` /
`OC`) shows which tool each row belongs to when both are present.

This repo is the home of Hammy's CLI, in `cli/`; more components may join it
as a monorepo over time. Hammy today is that session TUI; it's evolving into
a coordinator that hands tasks off to whichever AI coding harness fits the
job and picks the work back up once it's done — see
`docs/superpowers/specs/2027-01-01-meta-harness-direction.md` for where
that's headed.

Neither tool's own resume command sees sessions outside the current working
directory (Claude Code's `--resume`/`/resume` is scoped to the current
project; OpenCode has no cross-directory session picker at all).
Hammy scans `~/.claude/projects/**` and OpenCode's own SQLite database
so you get one list across every project, for every supported tool.

## Install

**Prebuilt binary** — grab the latest Linux (amd64) or macOS (arm64) build
from the [Releases page](../../releases/latest), make it executable, and put
it on your `PATH`:

```sh
chmod +x hammy-<platform>
mv hammy-<platform> ~/go/bin/hammy   # or anywhere on your PATH
```

**With Go installed:**

```sh
go install github.com/RHamers/hammy/cli/cmd/hammy@latest
```

Make sure `go env GOBIN` (or `$(go env GOPATH)/bin` if `GOBIN` is unset) is on
your `PATH`.

**From a clone:**

```sh
cd cli && ./install.sh
```

## Usage

Run `hammy` from anywhere; it lists every Claude Code and OpenCode
session found on the machine, most recently active first.

| Key | Action |
|---|---|
| `j` / `k` / `↓` / `↑` | Move selection |
| `gg` / `G` | Jump to top / bottom |
| `h` / `l` | Move focus between the list and the preview pane |
| `s` | Cycle sort column |
| `/` or `f` | Filter (fuzzy match on dir/branch/name/first prompt/last message/tool; exact matches rank first and a Match column shows why — e.g. type `opencode`, `claudecode`, `cc` or `oc` to narrow to one tool) |
| `enter` | Resume the selected session, in its original directory |
| `n` | Start a new session — browse down from the directory hammy was launched in, `enter` to pick a tool and launch there |
| `d` | Soft-delete the selected session (`y`/`n` to confirm) |
| `u` | Undo the last delete |
| `F` | Fork the selected session under a new name (not supported for OpenCode sessions) |
| `q` / `ctrl+c` | Quit |

Run `hammy --version` (or `-v`) to print the build's commit SHA
without launching the TUI — release binaries are stamped with the commit
they were built from.

Run `hammy install-skills` once to install the handover skill to
`~/.claude/skills/handover/`.

Resuming (or starting a new session) replaces the hammy process with
the chosen tool's CLI (`claude` or `opencode`), inheriting the current
terminal — quitting it drops you back into your shell, not back into
hammy.

### New-session browser (`n`)

- `j`/`k` move the selection, `l` descends into the highlighted subdirectory,
  `h` goes back up a level — never above the directory hammy was
  started from.
- `enter` opens the tool picker (Claude Code or OpenCode), then launches a
  new session in whatever directory is currently being viewed.
- `H` starts a new session seeded from a handover file. It lists any
  `.hammy/handovers/*.md` files in the directory being viewed, with a
  live preview of whichever file is highlighted; pick one (or `(none)`),
  then pick a tool, then type an opening line — the session launches with
  that line plus a reference to the file. If a file was picked, the
  compose-prompt screen shows its content beside the prompt; `pgup`/`pgdn`
  scrolls that preview.
- `esc` cancels back to the session list.

Handover files are written by the `handover` skill to
`.hammy/handovers/`. That folder is excluded via `.git/info/exclude`,
so they are never committed.

### Soft delete

`d` soft-deletes the selected session instead of destroying it outright;
entries older than 30 days are pruned on startup. `u` restores the most
recently deleted session (this run only).

For a Claude Code session, `d` simply moves its file to
`~/.hammy/trash/`; `u` moves it back. For an OpenCode session, there
is no local file to move — hammy instead asks the `opencode` CLI to
export the session's full content to `~/.hammy/trash/opencode/`
before telling it to delete the live session, and `u` re-imports that
export via the CLI. Both paths end up at the same place (an undo-able
soft delete), but the OpenCode one depends on the `opencode` binary being
on `PATH` and briefly shells out to it.

## Development

```sh
cd cli
go build ./...
go vet ./...
go test ./...
```

See `docs/superpowers/specs/2026-10-13-claudenator-design.md` for the
original design rationale (written before the project was renamed to
Hammy).
