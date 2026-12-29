//go:build windows

package appidentity

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRepairOwnedShortcutRepointsLegacyEntry(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "Reasonix.exe")
	newExe := filepath.Join(root, "reasonix-wails.exe")
	if err := os.WriteFile(legacy, []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newExe, []byte("current"), 0o600); err != nil {
		t.Fatal(err)
	}
	shortcutPath := filepath.Join(t.TempDir(), productShortcutName)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	uninitialize, err := initializeCOM()
	if err != nil {
		t.Fatal(err)
	}
	defer uninitialize()
	createTestShortcut(t, shortcutPath, legacy)

	changed, err := repairOwnedShortcut(shortcutPath, root)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("legacy shortcut repair did not report a change")
	}

	shortcut, err := loadShortcut(shortcutPath, stgmReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	gotTarget, targetErr := shortcut.targetPath()
	gotID, idErr := shortcut.appUserModelID()
	shortcut.release()
	if targetErr != nil {
		t.Fatal(targetErr)
	}
	if idErr != nil {
		t.Fatal(idErr)
	}
	if !sameWindowsPathOrFile(gotTarget, newExe) {
		t.Fatalf("repaired target = %q, want %q", gotTarget, newExe)
	}
	if gotID != AppUserModelID {
		t.Fatalf("repaired AppUserModelID = %q, want %q", gotID, AppUserModelID)
	}

	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}
	changed, err = repairOwnedShortcut(shortcutPath, root)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("second repair rewrote an already migrated shortcut")
	}
}

func TestRepairOwnedShortcutRepointsLegacyEntryAfterLegacyFileRemoved(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "Reasonix.exe")
	newExe := filepath.Join(root, "reasonix-wails.exe")
	if err := os.WriteFile(legacy, []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newExe, []byte("current"), 0o600); err != nil {
		t.Fatal(err)
	}
	shortcutPath := filepath.Join(t.TempDir(), productShortcutName)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	uninitialize, err := initializeCOM()
	if err != nil {
		t.Fatal(err)
	}
	defer uninitialize()
	createTestShortcut(t, shortcutPath, legacy)
	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}

	changed, err := repairOwnedShortcut(shortcutPath, root)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("shortcut repair after legacy removal did not report a change")
	}
	shortcut, err := loadShortcut(shortcutPath, stgmReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	gotTarget, targetErr := shortcut.targetPath()
	shortcut.release()
	if targetErr != nil {
		t.Fatal(targetErr)
	}
	if !sameWindowsPathOrFile(gotTarget, newExe) {
		t.Fatalf("repaired target = %q, want %q", gotTarget, newExe)
	}
}
