package repair

import (
	"os"
	"path/filepath"
	"testing"
)

func wailsTestPath(t *testing.T, home, name string) string {
	t.Helper()
	dir := filepath.Join(home, "wails")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, name)
}

func TestValidateRepairChangeAcceptsLegacyAndWailsDerivedTargets(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REASONIX_HOME", home)
	restoreRoot := filepath.Join(home, "repair", "restore-backups")
	if err := os.MkdirAll(restoreRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	previous := filepath.Join(restoreRoot, "tx.toml")
	for name, file := range map[string]string{
		"tabs":     "desktop-tabs.json",
		"projects": "desktop-projects.json",
		"window":   "desktop-window.json",
		"zoom":     "desktop-zoom.json",
	} {
		for _, target := range []string{filepath.Join(home, file), filepath.Join(home, "wails", file)} {
			change := RepairChange{Scope: "derived:" + name, TargetPath: target, PreviousPath: previous}
			if err := validateRepairChange(change); err != nil {
				t.Errorf("validateRepairChange(%s, %s) = %v, want nil", name, target, err)
			}
		}
	}
	invalid := RepairChange{Scope: "derived:tabs", TargetPath: filepath.Join(t.TempDir(), "desktop-tabs.json"), PreviousPath: previous}
	if err := validateRepairChange(invalid); err == nil {
		t.Errorf("validateRepairChange accepted an unrelated derived target")
	}
}
