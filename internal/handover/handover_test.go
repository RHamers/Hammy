package handover_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/RHamers/claudenator/internal/handover"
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
	hdir := filepath.Join(dir, ".claudenator", "handovers")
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
	want := []string{".claudenator/handovers/new.md", ".claudenator/handovers/old.md"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
