#!/usr/bin/env bash
set -euo pipefail
session_id="${CLAUDE_CODE_SESSION_ID:?CLAUDE_CODE_SESSION_ID is not set}"
dir=".claudenator/handovers"
mkdir -p "$dir"
if git_exclude=$(git rev-parse --git-path info/exclude 2>/dev/null); then
  line=".claudenator/"
  grep -qxF "$line" "$git_exclude" 2>/dev/null || printf '%s\n' "$line" >> "$git_exclude"
fi
echo "$dir/$session_id.md"
