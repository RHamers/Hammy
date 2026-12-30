#!/usr/bin/env bash
set -euo pipefail
session_id="${CLAUDE_CODE_SESSION_ID:?CLAUDE_CODE_SESSION_ID is not set}"
if toplevel=$(git rev-parse --show-toplevel 2>/dev/null); then
  cd "$toplevel"
fi
dir=".claudenator/handovers"
mkdir -p "$dir"
if git_exclude=$(git rev-parse --git-path info/exclude 2>/dev/null); then
  mkdir -p "$(dirname "$git_exclude")"
  line=".claudenator/"
  if [ -f "$git_exclude" ] && [ -s "$git_exclude" ] && [ -n "$(tail -c1 "$git_exclude")" ]; then
    printf '\n' >> "$git_exclude"
  fi
  grep -qxF "$line" "$git_exclude" 2>/dev/null || printf '%s\n' "$line" >> "$git_exclude"
fi
basename="$session_id"
session_json="${HOME:-}/.claude/sessions/${CLAUDE_PID:-}.json"
if [ -n "${CLAUDE_PID:-}" ] && [ -f "$session_json" ]; then
  json_field() { # $1=field name, string value (JSON escapes left as-is)
    grep -oE "\"$1\"[[:space:]]*:[[:space:]]*"'"([^"\\]|\\.)*"' "$session_json" | head -n1 \
      | sed -E "s/^\"$1\"[[:space:]]*:[[:space:]]*\"//; s/\"\$//" || true
  }
  json_num_field() { # $1=field name, numeric value
    grep -o "\"$1\"[[:space:]]*:[[:space:]]*[0-9][0-9]*" "$session_json" | head -n1 \
      | sed -E "s/^\"$1\"[[:space:]]*:[[:space:]]*//" || true
  }
  json_session_id=$(json_field sessionId)
  name=$(json_field name)
  name_source=$(json_field nameSource)
  started_at=$(json_num_field startedAt)
  # A reused PID can leave another session's file here; only trust our own.
  if [ "$json_session_id" = "$session_id" ] && [ "$name_source" = "user" ] && [ -n "$name" ] && [ -n "$started_at" ]; then
    # LC_ALL=C keeps the slug ASCII-only on any host; the length cap keeps
    # the filename well under filesystem limits.
    slug=$(printf '%s' "$name" | LC_ALL=C tr '[:upper:]' '[:lower:]' \
      | LC_ALL=C sed -E 's/[^a-z0-9]+/-/g; s/^-+//' | cut -c1-60 | sed -E 's/-+$//')
    secs=$((started_at / 1000))
    when=$(date -u -d "@$secs" +%Y_%m_%d_%H_%M_%S 2>/dev/null || date -u -r "$secs" +%Y_%m_%d_%H_%M_%S 2>/dev/null || true)
    if [ -n "$slug" ] && [ -n "$when" ]; then
      basename="${slug}-${when}"
    fi
  fi
fi
echo "$dir/$basename.md"
