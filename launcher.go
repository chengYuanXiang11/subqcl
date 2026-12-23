package main

import (
	"context"
	"os"
	"strconv"
)

// An npm launcher killed by the host cannot forward signals. Only watch
// the actual parent of a launched process, not a user's shell or a worker.
func launcherContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	pid, err := strconv.Atoi(os.Getenv("SUBQCL_LAUNCHER_PID"))
	os.Unsetenv("SUBQCL_LAUNCHER_PID")
	if err == nil && pid > 1 {
		if os.Getppid() != pid {
			cancel()
		} else {
			go watchLauncher(ctx, pid, cancel)
		}
	}
	return ctx, cancel
}
