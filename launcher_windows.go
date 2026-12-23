package main

import (
	"context"
	"golang.org/x/sys/windows"
)

func watchLauncher(ctx context.Context, pid int, cancel context.CancelFunc) {
	parent, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		cancel()
		return
	}
	defer windows.CloseHandle(parent)
	for ctx.Err() == nil {
		status, err := windows.WaitForSingleObject(parent, 200)
		if err != nil || status == windows.WAIT_OBJECT_0 {
			cancel()
			return
		}
	}
}
