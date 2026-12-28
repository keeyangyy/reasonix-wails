package main

import (
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/config"
)

func TestLegacyWorkspaceFilesSeedUpgradeRecovery(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REASONIX_HOME", home)
	t.Setenv("REASONIX_STATE_HOME", "")
	current := t.TempDir()
	listed := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "desktop-workspace"), []byte(current), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "desktop-workspaces.json"), []byte(`["`+filepath.ToSlash(listed)+`"]`), 0o644); err != nil {
		t.Fatal(err)
	}

	roots := desktopMCPMigrationRoots(desktopTabsFile{})
	for _, want := range []string{current, listed} {
		found := false
		for _, root := range roots {
			if filepath.Clean(root) == filepath.Clean(want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("desktopMCPMigrationRoots() = %v, missing legacy workspace %q", roots, want)
		}
	}

	if changed, err := recoverLegacyProjectSidebarRoots(desktopTabsFile{}); err != nil || !changed {
		t.Fatalf("recoverLegacyProjectSidebarRoots() = %v, %v; want recovered legacy workspace", changed, err)
	}
	projects := loadProjectsFile().Projects
	for _, want := range []string{current, listed} {
		found := false
		for _, project := range projects {
			if filepath.Clean(project.Root) == filepath.Clean(want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("recovered projects = %+v, missing legacy workspace %q", projects, want)
		}
	}
}

func TestGlobalWorkspaceRootKeepsSharedPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REASONIX_HOME", home)
	want := filepath.Join(config.ReasonixHomeDir(), "global-workspace")
	if got := globalWorkspaceRoot(); filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("globalWorkspaceRoot() = %q, want %q", got, want)
	}
}
