// Package procscan detects a running session process (e.g. `claude --resume <id>`)
// by reading /proc/*/cmdline, so the UI can warn before double-attaching to
// a session that's already open elsewhere.
package procscan

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RHamers/claudenator/internal/session"
)

// FindRunningSession scans procRoot (normally "/proc") for a process whose
// argv contains, anywhere, both s.ID and the argv token that immediately
// precedes it in provider's plain (non-fork) resume invocation — e.g.
// "--resume" for Claude Code, "--session" for OpenCode. It returns
// found=false, rather than an error, if procRoot can't be read or the
// provider's resume argv doesn't contain s.ID at all — the guard is a
// best-effort safety check, not a hard dependency.
func FindRunningSession(procRoot string, provider session.Provider, s session.Session) (pid int, found bool) {
	flag := tokenBefore(provider.ResumeArgv(s, false, ""), s.ID)
	if flag == "" {
		return 0, false
	}
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return 0, false
	}
	for _, e := range entries {
		candidatePID, err := strconv.Atoi(e.Name())
		if err != nil {
			continue // not a PID directory
		}
		data, err := os.ReadFile(filepath.Join(procRoot, e.Name(), "cmdline"))
		if err != nil {
			continue
		}
		args := strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
		hasFlag := false
		hasID := false
		for _, a := range args {
			if a == flag {
				hasFlag = true
			}
			if a == s.ID {
				hasID = true
			}
		}
		if hasFlag && hasID {
			return candidatePID, true
		}
	}
	return 0, false
}

// tokenBefore returns the element of argv immediately preceding the first
// occurrence of target, or "" if target isn't found or is argv[0].
func tokenBefore(argv []string, target string) string {
	for i, a := range argv {
		if a == target && i > 0 {
			return argv[i-1]
		}
	}
	return ""
}
