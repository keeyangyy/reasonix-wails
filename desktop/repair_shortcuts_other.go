//go:build !windows

package main

func repairShortcutsOnly([]string) bool { return false }

func runRepairShortcutsOnly() int { return 1 }
