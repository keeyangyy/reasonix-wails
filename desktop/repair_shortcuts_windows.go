//go:build windows

package main

import (
	"os"
	"strings"

	"reasonix/internal/appidentity"
	"reasonix/internal/installlayout"
)

const repairShortcutsArg = "--repair-shortcuts"

func repairShortcutsOnly(args []string) bool {
	for _, arg := range args {
		if strings.EqualFold(strings.TrimSpace(arg), repairShortcutsArg) {
			return true
		}
	}
	return false
}

func runRepairShortcutsOnly() int {
	executable, err := os.Executable()
	if err != nil {
		return 1
	}
	installRoot, err := installlayout.ResolveInstallRoot(executable)
	if err != nil || installRoot == "" {
		return 1
	}
	if err := appidentity.RepairOwnedShortcuts(installRoot); err != nil {
		return 1
	}
	return 0
}
