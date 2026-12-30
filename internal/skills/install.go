// Package skills embeds Claude Code skills that ship with claudenator and
// installs them into a Claude Code skills directory.
package skills

import (
	_ "embed"
	"os"
	"path/filepath"
)

//go:embed handover/SKILL.md
var handoverSkillMD []byte

//go:embed handover/resolve-path.sh
var handoverResolvePathSH []byte

// Install writes the embedded handover skill's files into
// skillsDir/handover/, creating the directory if needed and overwriting
// any files already there. The resolve-path.sh helper is written
// executable (0o755); go:embed itself does not preserve file permissions.
func Install(skillsDir string) error {
	dir := filepath.Join(skillsDir, "handover")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), handoverSkillMD, 0o644); err != nil {
		return err
	}
	scriptPath := filepath.Join(dir, "resolve-path.sh")
	if err := os.WriteFile(scriptPath, handoverResolvePathSH, 0o755); err != nil {
		return err
	}
	// os.WriteFile only applies the given permission bits when creating a
	// file; if resolve-path.sh already existed (e.g. with its executable
	// bit stripped by a prior copy), its mode is untouched above. Chmod
	// explicitly so Install always leaves the script executable.
	if err := os.Chmod(scriptPath, 0o755); err != nil {
		return err
	}
	return nil
}
