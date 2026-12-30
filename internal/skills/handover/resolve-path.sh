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
echo "$dir/$session_id.md"
