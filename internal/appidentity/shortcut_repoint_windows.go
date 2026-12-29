//go:build windows

package appidentity

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"reasonix/internal/installlayout"
)

// repointLegacyDesktopShortcut rewrites shortcuts that still point at the
// pre-unification Reasonix.exe entry to the current desktop binary. Taskbar
// pinned shortcuts are copies of the .lnk, so recreating the Desktop and Start
// Menu shortcuts in the installer alone would leave those pins dangling after
// Reasonix.exe is removed.
func repointLegacyDesktopShortcut(s *loadedShortcut, target, installRoot string) (bool, error) {
	root := filepath.Clean(strings.TrimSpace(installRoot))
	if root == "." || root == "" {
		return false, nil
	}
	if !legacyDesktopShortcutTarget(target, root) {
		return false, nil
	}
	newTarget := filepath.Join(root, installlayout.DesktopBinaryName())
	info, err := os.Lstat(newTarget)
	if err != nil {
		return false, fmt.Errorf("replacement entry %s: %w", newTarget, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("replacement entry %s is not a regular file", newTarget)
	}
	if err := s.setTargetPath(newTarget); err != nil {
		return false, err
	}
	iconPath, _, err := s.iconLocation()
	if err != nil {
		// Do not save a partially migrated shortcut: the caller still has the
		// legacy entry to retry after the icon location is readable again.
		return false, err
	}
	if iconPath != "" && legacyDesktopShortcutTarget(iconPath, root) {
		if err := s.setIconLocation(newTarget, 0); err != nil {
			return false, err
		}
	}
	return true, nil
}

// legacyDesktopShortcutTarget matches the pre-unification Reasonix.exe
// entry by file name and parent directory identity, so it still matches
// after the legacy file is deleted or the shortcut stores an 8.3 path.
func legacyDesktopShortcutTarget(target, installRoot string) bool {
	target = filepath.Clean(strings.TrimSpace(target))
	installRoot = filepath.Clean(strings.TrimSpace(installRoot))
	if target == "." || target == "" || installRoot == "." || installRoot == "" {
		return false
	}
	if !strings.EqualFold(filepath.Base(target), "Reasonix.exe") {
		return false
	}
	return sameWindowsDirectory(filepath.Dir(target), installRoot)
}

// sameWindowsDirectory compares two directories without requiring equal final
// path components, so an 8.3 alias such as C:\PROGRA~1\REASON~1 matches the
// long install root C:\Program Files\Reasonix-Wails through file identity.
func sameWindowsDirectory(left, right string) bool {
	left = filepath.Clean(strings.TrimSpace(left))
	right = filepath.Clean(strings.TrimSpace(right))
	if left == "." || left == "" || right == "." || right == "" {
		return false
	}
	if strings.EqualFold(left, right) {
		return true
	}
	return sameWindowsFile(left, right)
}

func (s *loadedShortcut) setTargetPath(path string) error {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	hr, _, _ := syscall.SyscallN(
		s.link.VTable.SetPath,
		uintptr(unsafe.Pointer(s.link)),
		uintptr(unsafe.Pointer(pathPtr)),
	)
	return checkHRESULT("IShellLinkW.SetPath", hr)
}

func (s *loadedShortcut) iconLocation() (string, int, error) {
	buffer := make([]uint16, windowsPathBuffer)
	var index int32
	hr, _, _ := syscall.SyscallN(
		s.link.VTable.GetIconLocation,
		uintptr(unsafe.Pointer(s.link)),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
		uintptr(unsafe.Pointer(&index)),
	)
	if err := checkHRESULT("IShellLinkW.GetIconLocation", hr); err != nil {
		return "", 0, err
	}
	return windows.UTF16ToString(buffer), int(index), nil
}

func (s *loadedShortcut) setIconLocation(path string, index int) error {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	hr, _, _ := syscall.SyscallN(
		s.link.VTable.SetIconLocation,
		uintptr(unsafe.Pointer(s.link)),
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(index),
	)
	return checkHRESULT("IShellLinkW.SetIconLocation", hr)
}

func (s *loadedShortcut) save() error {
	pathPtr, err := windows.UTF16PtrFromString(s.path)
	if err != nil {
		return err
	}
	hr, _, _ := syscall.SyscallN(
		s.persist.VTable.Save,
		uintptr(unsafe.Pointer(s.persist)),
		uintptr(unsafe.Pointer(pathPtr)),
		1,
	)
	return checkHRESULT("IPersistFile.Save", hr)
}
