//go:build windows

package main

import (
	"fmt"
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
	normal := installerNormalInstallSection(t)
	if err := validateInstallerShortcutRepairFlow(normal); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(normal, "Goto reasonix_legacy_entry_kept", "Goto reasonix_shortcuts_repaired", 1)
	if bad == normal {
		t.Fatal("installer cancel branch no longer jumps to reasonix_legacy_entry_kept")
	}
	if err := validateInstallerShortcutRepairFlow(bad); err == nil {
		t.Fatal("installer flow validation accepted a cancel branch that deletes the legacy entry")
	}
}

func installerNormalInstallSection(t *testing.T) string {
	t.Helper()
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
	return script[start:end]
}

func validateInstallerShortcutRepairFlow(normal string) error {
	copyFiles := strings.Index(normal, "!insertmacro wails.files")
	repair := strings.Index(normal, `nsExec::ExecToLog '"$INSTDIR\${REASONIX_PORTABLE_ENTRY}" --repair-shortcuts'`)
	successBranch := strings.Index(normal, `StrCmp $0 "0" reasonix_shortcuts_repaired`)
	silent := strings.Index(normal, `IfSilent reasonix_keep_legacy_entry`)
	prompt := strings.Index(normal, `MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION`)
	keepLegacy := strings.Index(normal, `IDCANCEL reasonix_keep_legacy_entry`)
	keepLabel := strings.Index(normal, "reasonix_keep_legacy_entry:")
	repairedLabel := strings.Index(normal, "reasonix_shortcuts_repaired:")
	removeLegacy := strings.Index(normal, `Delete "$INSTDIR\${REASONIX_LEGACY_ENTRY}"`)
	keptLabel := strings.Index(normal, "reasonix_legacy_entry_kept:")
	indices := []int{copyFiles, repair, successBranch, silent, prompt, keepLegacy, keepLabel, repairedLabel, removeLegacy, keptLabel}
	for _, index := range indices {
		if index < 0 {
			return fmt.Errorf("installer normal install is missing a repair step or guard (copy=%d repair=%d cmp=%d silent=%d prompt=%d cancel=%d keep=%d repaired=%d remove=%d kept=%d)",
				copyFiles, repair, successBranch, silent, prompt, keepLegacy, keepLabel, repairedLabel, removeLegacy, keptLabel)
		}
	}
	if !(copyFiles < repair && repair < successBranch && successBranch < silent && silent < prompt &&
		prompt < keepLegacy && keepLegacy < keepLabel && keepLabel < repairedLabel &&
		repairedLabel < removeLegacy && removeLegacy < keptLabel) {
		return fmt.Errorf("installer normal install must copy files, repair shortcuts, guard silent/cancel paths before the legacy delete, and delete only in the success branch (copy=%d repair=%d cmp=%d silent=%d prompt=%d cancel=%d keep=%d repaired=%d remove=%d kept=%d)",
			copyFiles, repair, successBranch, silent, prompt, keepLegacy, keepLabel, repairedLabel, removeLegacy, keptLabel)
	}
	keepBranch := normal[keepLabel:repairedLabel]
	if !strings.Contains(keepBranch, "Goto reasonix_legacy_entry_kept") {
		return fmt.Errorf("installer cancel branch must jump past the legacy delete to reasonix_legacy_entry_kept")
	}
	if strings.Contains(keepBranch, "Delete ") || strings.Contains(keepBranch, "reasonix_shortcuts_repaired") {
		return fmt.Errorf("installer cancel branch must not fall into the legacy delete or success branch")
	}
	return nil
}
