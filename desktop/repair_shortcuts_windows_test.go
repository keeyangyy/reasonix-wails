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
	start := strings.Index(script, "reasonix_normal_install:")
	end := strings.Index(script, "reasonix_section_done:")
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("installer script is missing the normal install section (start=%d end=%d)", start, end)
	}
	normal := script[start:end]
	copyFiles := strings.Index(normal, "!insertmacro wails.files")
	repair := strings.Index(normal, `nsExec::ExecToLog '"$INSTDIR\${REASONIX_PORTABLE_ENTRY}" --repair-shortcuts'`)
	successBranch := strings.Index(normal, `StrCmp $0 "0" reasonix_shortcuts_repaired`)
	keepLegacy := strings.Index(normal, `IDCANCEL reasonix_keep_legacy_entry`)
	repairedLabel := strings.Index(normal, "reasonix_shortcuts_repaired:")
	removeLegacy := strings.Index(normal, `Delete "$INSTDIR\${REASONIX_LEGACY_ENTRY}"`)
	keptLabel := strings.Index(normal, "reasonix_legacy_entry_kept:")
	if copyFiles < 0 || repair < 0 || successBranch < 0 || keepLegacy < 0 || repairedLabel < 0 || removeLegacy < 0 || keptLabel < 0 {
		t.Fatalf("normal install must copy files, run shortcut repair, and guard legacy removal (copy=%d repair=%d cmp=%d cancel=%d repaired=%d remove=%d kept=%d)",
			copyFiles, repair, successBranch, keepLegacy, repairedLabel, removeLegacy, keptLabel)
	}
	if copyFiles > repair || repair > successBranch || successBranch > repairedLabel || repairedLabel > removeLegacy || removeLegacy > keptLabel {
		t.Fatalf("normal install must repair shortcuts after copying files and delete the legacy entry only in the success branch (copy=%d repair=%d cmp=%d repaired=%d remove=%d kept=%d)",
			copyFiles, repair, successBranch, repairedLabel, removeLegacy, keptLabel)
	}
}
