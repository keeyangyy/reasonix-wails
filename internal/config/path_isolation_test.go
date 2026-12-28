package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func requireTestPathWithin(t *testing.T, root, path string) {
	t.Helper()
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		t.Fatalf("test path %q escapes isolated root %q", path, root)
	}
}

func TestProcessTestEnvironmentContainsAllUserStatePaths(t *testing.T) {
	home := os.Getenv("HOME")
	paths := map[string]string{
		"operating system cache": osUserCacheDir(),
		"Reasonix cache":         CacheDir(),
		"workspace leases":       WorkspaceLeaseDir(),
		"delivery worktrees":     DeliveryWorktreeDir(),
	}
	for name, path := range paths {
		t.Run(name, func(t *testing.T) {
			requireTestPathWithin(t, home, path)
		})
	}
}

// TestStatsDirResolution pins the stats data root: <state home>/stats, where
// the state home is REASONIX_STATE_HOME when set and REASONIX_HOME otherwise.
// Usage records live under the state root — not the install directory, which
// is replaced on upgrade — so a wrong resolution would silently lose stats.
func TestStatsDirResolution(t *testing.T) {
	home := t.TempDir()
	state := t.TempDir()
	t.Setenv("REASONIX_HOME", home)
	if got := StatsDir(); got != filepath.Join(home, "wails", "stats") {
		t.Fatalf("REASONIX_HOME stats dir: want %q, got %q", filepath.Join(home, "wails", "stats"), got)
	}
	t.Setenv("REASONIX_STATE_HOME", state)
	if got := StatsDir(); got != filepath.Join(state, "wails", "stats") {
		t.Fatalf("REASONIX_STATE_HOME stats dir: want %q, got %q", filepath.Join(state, "wails", "stats"), got)
	}
}

func TestWailsOwnedPathsSitUnderWailsRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REASONIX_HOME", home)
	t.Setenv("REASONIX_STATE_HOME", "")
	t.Setenv("REASONIX_CACHE_HOME", "")
	workspace := filepath.Join(t.TempDir(), "workspace")
	abs, err := filepath.Abs(workspace)
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{
		"WailsStateDir":         WailsStateDir(),
		"SessionDir":            SessionDir(),
		"ArchiveDir":            ArchiveDir(),
		"StatsDir":              StatsDir(),
		"ProjectSessionDir":     ProjectSessionDir(workspace),
		"DesktopTopicStatePath": DesktopTopicStatePath(workspace),
		"CacheDir":              CacheDir(),
		"WailsCacheDir":         WailsCacheDir(),
	}
	wants := map[string]string{
		"WailsStateDir":         filepath.Join(home, "wails"),
		"SessionDir":            filepath.Join(home, "wails", "sessions"),
		"ArchiveDir":            filepath.Join(home, "wails", "archive"),
		"StatsDir":              filepath.Join(home, "wails", "stats"),
		"ProjectSessionDir":     filepath.Join(home, "wails", "projects", WorkspaceSlug(abs), "sessions"),
		"DesktopTopicStatePath": filepath.Join(home, "wails", "projects", WorkspaceSlug(abs), "desktop", "topic-state-v1.sqlite"),
		"CacheDir":              filepath.Join(home, "cache", "wails"),
		"WailsCacheDir":         filepath.Join(home, "cache", "wails"),
	}
	for name, got := range checks {
		if got != wants[name] {
			t.Errorf("%s = %q, want %q", name, got, wants[name])
		}
	}
	if got := MemoryUserDir(); got != home {
		t.Errorf("MemoryUserDir = %q, want shared home %q", got, home)
	}
	if got := UserConfigPath(); got != filepath.Join(home, "config.toml") {
		t.Errorf("UserConfigPath = %q, want shared config path", got)
	}
	t.Setenv("REASONIX_STATE_HOME", t.TempDir())
	if got := WailsStateDir(); !strings.HasPrefix(got, os.Getenv("REASONIX_STATE_HOME")) {
		t.Errorf("WailsStateDir = %q, want under REASONIX_STATE_HOME", got)
	}
}
