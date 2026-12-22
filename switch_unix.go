//go:build darwin || linux

package main

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func registeredSwitch() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if runtime.GOOS == "darwin" {
		const query = `ObjC.import("AppKit"); const u=$.NSWorkspace.sharedWorkspace.URLForApplicationToOpenURL($.NSURL.URLWithString("ccswitch://v1/import")); if(u.isNil()){ "missing" } else {ObjC.unwrap($.NSBundle.bundleWithURL(u).bundleIdentifier)}`
		b, e := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", query).Output()
		if e != nil {
			return "unknown"
		}
		switch strings.TrimSpace(string(b)) {
		case "missing":
			return "missing"
		case "com.ccswitch.desktop":
			return "registered"
		default:
			return "other"
		}
	}
	b, e := exec.CommandContext(ctx, "/usr/bin/xdg-mime", "query", "default", "x-scheme-handler/ccswitch").Output()
	if e != nil {
		return "unknown"
	}
	s := strings.ToLower(strings.TrimSpace(string(b)))
	if s == "" {
		return "missing"
	}
	if s == "cc-switch.desktop" || s == "com.ccswitch.desktop.desktop" || s == "cc switch.desktop" {
		return "registered"
	}
	return "other"
}
