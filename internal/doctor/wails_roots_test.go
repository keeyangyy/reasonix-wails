package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionFingerprintRootsFollowWailsState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REASONIX_HOME", home)
	state := filepath.Join(home, "wails")
	if err := os.MkdirAll(filepath.Join(state, "projects", "slug", "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(state, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	roots := SessionFingerprintRoots()
	want := map[string]bool{
		filepath.Join(state, "sessions"):                     true,
		filepath.Join(state, "projects", "slug", "sessions"): true,
	}
	if len(roots) != len(want) {
		t.Fatalf("roots = %v, want %v", roots, want)
	}
	for _, root := range roots {
		if !want[root] {
			t.Fatalf("unexpected fingerprint root %q (all %v)", root, roots)
		}
	}
}

func TestSessionBundleSearchDirsIncludesWailsAndLegacyProjects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REASONIX_HOME", home)
	wailsDir := filepath.Join(home, "wails", "projects", "new-slug", "sessions")
	legacyDir := filepath.Join(home, "projects", "old-slug", "sessions")
	legacyGlobalDir := filepath.Join(home, "sessions")
	for _, dir := range []string{wailsDir, legacyDir, legacyGlobalDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dirs := sessionBundleSearchDirs()
	got := map[string]bool{}
	for _, dir := range dirs {
		got[dir] = true
	}
	for _, want := range []string{wailsDir, legacyDir, legacyGlobalDir} {
		if !got[want] {
			t.Errorf("sessionBundleSearchDirs() = %v, missing %q", dirs, want)
		}
	}
}
