package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RHamers/claudenator/internal/procscan"
	"github.com/RHamers/claudenator/internal/session"
	"github.com/RHamers/claudenator/internal/session/claudecode"
	"github.com/RHamers/claudenator/internal/session/opencode"
	"github.com/RHamers/claudenator/internal/skills"
	"github.com/RHamers/claudenator/internal/trash"
	"github.com/RHamers/claudenator/internal/ui"
)

// version is stamped at build time via -ldflags "-X main.version=<sha>" for
// release binaries; it stays "dev" for local go build/go install.
var version = "dev"

// versionRequested reports whether args asks to print the version instead
// of launching the TUI.
func versionRequested(args []string) bool {
	return len(args) > 0 && (args[0] == "--version" || args[0] == "-v")
}

// installSkillsRequested reports whether args asks to install the embedded
// Claude Code skills instead of launching the TUI.
func installSkillsRequested(args []string) bool {
	return len(args) > 0 && args[0] == "install-skills"
}

// opencodeDBPath locates OpenCode's SQLite database, following the same
// XDG_DATA_HOME-or-fallback convention OpenCode itself uses to pick a data
// directory.
func opencodeDBPath(home string) string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "opencode", "opencode.db")
	}
	return filepath.Join(home, ".local", "share", "opencode", "opencode.db")
}

func buildProviders(home string) map[string]session.Provider {
	trashStore := trash.Store{Dir: filepath.Join(home, ".claudenator", "trash")}
	projectsRoot := filepath.Join(home, ".claude", "projects")
	opencodeTrashDir := filepath.Join(home, ".claudenator", "trash", "opencode")
	return map[string]session.Provider{
		claudecode.ProviderName: claudecode.New(projectsRoot, trashStore),
		opencode.ProviderName:   opencode.New(opencodeDBPath(home), opencodeTrashDir),
	}
}

func aggregateSessions(providers map[string]session.Provider) ([]session.Session, error) {
	var all []session.Session
	var errs []error
	for _, p := range providers {
		sessions, err := p.List()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		all = append(all, sessions...)
	}
	if len(errs) > 0 {
		return all, errors.Join(errs...)
	}
	return all, nil
}

func main() {
	if versionRequested(os.Args[1:]) {
		fmt.Println(version)
		return
	}

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if installSkillsRequested(os.Args[1:]) {
		skillsDir := filepath.Join(home, ".claude", "skills")
		if err := skills.Install(skillsDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("installed skills to", skillsDir)
		return
	}

	launchDir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	providers := buildProviders(home)

	type pruner interface {
		Prune(maxAge time.Duration, now time.Time) error
	}
	for _, p := range providers {
		if pr, ok := p.(pruner); ok {
			if err := pr.Prune(30*24*time.Hour, time.Now()); err != nil {
				fmt.Fprintln(os.Stderr, "warning: trash prune failed:", err)
			}
		}
	}

	sessions, err := aggregateSessions(providers)
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning: some sessions could not be listed:", err)
	}

	findRunning := func(s session.Session) (int, bool) {
		p, ok := providers[s.Provider]
		if !ok {
			return 0, false
		}
		return procscan.FindRunningSession("/proc", p, s)
	}

	for i := range sessions {
		_, running := findRunning(sessions[i])
		sessions[i].Running = running
	}

	m := ui.New(sessions, providers, findRunning, launchDir)
	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	final, ok := finalModel.(ui.Model)
	if !ok {
		return
	}
	plan := final.PendingResume()
	if plan == nil {
		return
	}

	if err := os.Chdir(plan.Dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin, err := exec.LookPath(plan.Argv[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := syscall.Exec(bin, plan.Argv, os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
