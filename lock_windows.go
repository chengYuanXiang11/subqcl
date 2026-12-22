//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Use the current user's profile ACL, and never follow reparse points.
func private(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && st.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0
}
func lockDir(dir string) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, storage
	}
	var ov windows.Overlapped
	if windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &ov) != nil {
		f.Close()
		return nil, problem("device_busy")
	}
	return func() { f.Close() }, nil
}

func interactiveTerminal(f *os.File) bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

func trustedConfigPath(info os.FileInfo) bool { return private(info) }

// Use the system executable with a PowerShell literal, never a PATH lookup.
func tokenReader(path string) (string, []string, error) {
	system, e := windows.GetSystemDirectory()
	if e != nil {
		return "", nil, configUnsafe
	}
	command := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	return command, []string{"-NoProfile", "-NonInteractive", "-Command", "[Console]::Out.Write([IO.File]::ReadAllText('" + strings.ReplaceAll(path, "'", "''") + "'))"}, nil
}
