//go:build windows

package main

import (
	"os"
	"strings"
	"testing"
)

func TestRepairShortcutsOnlyArg(t *testing.T) {
	if !repairShortcutsOnly([]string{"--repair-shortcuts"}) {
		t.Fatal("repair-only flag was not recognized")
	}
	if repairShortcutsOnly([]string{"--other"}) {
		t.Fatal("unrelated flag was treated as repair-only")
	}
}

func TestInstallerRepairsShortcutsBeforeDeletingLegacyEntry(t *testing.T) {
	data, err := os.ReadFile("build/windows/installer/project.nsi")
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	copyFiles := strings.Index(script, "!insertmacro wails.files")
	repair := strings.Index(script, `nsExec::ExecToLog '"$INSTDIR\${REASONIX_PORTABLE_ENTRY}" --repair-shortcuts'`)
	removeLegacy := strings.Index(script, `Delete "$INSTDIR\${REASONIX_LEGACY_ENTRY}"`)
	if copyFiles < 0 || repair < 0 || removeLegacy < 0 || copyFiles > repair || repair > removeLegacy {
		t.Fatalf("installer must repair shortcuts after copying files and before deleting legacy entry (copy=%d repair=%d remove=%d)", copyFiles, repair, removeLegacy)
	}
}
