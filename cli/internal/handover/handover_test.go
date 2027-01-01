package handover_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/RHamers/hammy/cli/internal/handover"
)

var oldTime = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

func TestListReturnsNilWhenHandoversDirMissing(t *testing.T) {
	got, err := handover.List(t.TempDir())
	if err != nil || got != nil {
		t.Fatalf("expected (nil, nil), got (%v, %v)", got, err)
	}
}

func TestListReturnsMdFilesMostRecentFirst(t *testing.T) {
	dir := t.TempDir()
	hdir := filepath.Join(dir, ".hammy", "handovers")
	if err := os.MkdirAll(hdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hdir, "old.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(hdir, "old.md"), oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(hdir, "new.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hdir, "ignore.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := handover.List(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{".hammy/handovers/new.md", ".hammy/handovers/old.md"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestReadReturnsFileContents(t *testing.T) {
	dir := t.TempDir()
	hdir := filepath.Join(dir, ".hammy", "handovers")
	if err := os.MkdirAll(hdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hdir, "a.md"), []byte("# hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := handover.Read(dir, filepath.Join(".hammy", "handovers", "a.md"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "# hello\n" {
		t.Fatalf("got %q", got)
	}
}

func TestReadReturnsErrorForMissingFile(t *testing.T) {
	_, err := handover.Read(t.TempDir(), filepath.Join(".hammy", "handovers", "missing.md"))
	if err == nil {
		t.Fatal("expected an error for a missing file")
	}
}
