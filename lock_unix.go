//go:build darwin || linux

package main

import (
	"os"
	"syscall"
)

func private(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid() && info.Mode().Perm()&0077 == 0
}

func lockDir(dir string) (func(), error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, storage
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, problem("device_busy")
	}
	return func() { f.Close() }, nil
}

func trustedConfigPath(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid() && info.Mode().Perm()&0022 == 0
}

// Codex runs this program directly, without shell interpolation.
func tokenReader(path string) (string, []string, error) { return "/bin/cat", []string{path}, nil }
