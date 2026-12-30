package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RHamers/claudenator/internal/skills"
)

func TestInstallWritesBothFilesExecutableScript(t *testing.T) {
	dir := t.TempDir()
	if err := skills.Install(dir); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(dir, "handover", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "resolve-path.sh") {
		t.Fatal("SKILL.md doesn't mention resolve-path.sh")
	}
	info, err := os.Stat(filepath.Join(dir, "handover", "resolve-path.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatal("script is not executable")
	}
}

func TestInstallOverwritesExistingFiles(t *testing.T) {
	dir := t.TempDir()
	if err := skills.Install(dir); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "handover", "SKILL.md")
	if err := os.WriteFile(stale, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := skills.Install(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(stale)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) == "stale" {
		t.Fatal("expected overwrite")
	}
}

// TestInstallRestoresExecBitOnReinstall guards against os.WriteFile's
// permission argument being a no-op on an already-existing file: a
// reinstall must still leave resolve-path.sh executable even if something
// previously stripped its executable bit.
func TestInstallRestoresExecBitOnReinstall(t *testing.T) {
	dir := t.TempDir()
	if err := skills.Install(dir); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "handover", "resolve-path.sh")
	if err := os.Chmod(script, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := skills.Install(dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatal("expected resolve-path.sh to be executable after reinstall")
	}
}
