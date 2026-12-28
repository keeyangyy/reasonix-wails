//go:build !windows

package sandbox

import (
	"path/filepath"
	"testing"
)

func TestProtectedWritePathForMultipleStateRoots(t *testing.T) {
	home := t.TempDir()
	wails := filepath.Join(home, "wails")
	roots := []string{home, wails}
	for _, target := range []string{
		filepath.Join(home, "sessions", "a.jsonl"),
		filepath.Join(home, "projects", "slug", "sessions", "b.jsonl"),
		filepath.Join(wails, "sessions", "c.jsonl"),
		filepath.Join(wails, "projects", "slug", "sessions", "d.jsonl"),
		filepath.Join(wails, "desktop-tabs.json"),
	} {
		if !isProtectedWritePathForRoots(target, roots) {
			t.Errorf("protected write path missed %q", target)
		}
	}
	for _, target := range []string{
		filepath.Join(wails, "skills", "demo", "SKILL.md"),
		filepath.Join(home, "skills", "demo", "SKILL.md"),
	} {
		if isProtectedWritePathForRoots(target, roots) {
			t.Errorf("ordinary path %q was treated as protected", target)
		}
	}
}
