//go:build linux || darwin

package main

import (
	"context"
	"os"
	"time"
)

func watchLauncher(ctx context.Context, pid int, cancel context.CancelFunc) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if os.Getppid() != pid {
				cancel()
				return
			}
		}
	}
}
