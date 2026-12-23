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
		const query = `ObjC.import("AppKit");
(() => {
 const ws=$.NSWorkspace.sharedWorkspace;
 const u=ws.URLForApplicationToOpenURL($.NSURL.URLWithString("ccswitch://v1/import"));
 if(u.isNil()){
   const fm=$.NSFileManager.defaultManager;
   const paths=["/Applications/CC Switch.app",ObjC.unwrap($.NSHomeDirectory())+"/Applications/CC Switch.app"];
   return paths.some(p=>fm.fileExistsAtPath(p))?"unregistered":"missing";
 }
 const bundle=$.NSBundle.bundleWithURL(u);
 if(bundle.isNil() || !$.NSFileManager.defaultManager.fileExistsAtPath(u.path))return "missing";
 if(ObjC.unwrap(bundle.bundleIdentifier)!=="com.ccswitch.desktop")return "other";
 const path=ObjC.unwrap(u.path);
 if(path.includes("/.Trash/")||path.includes("/.Trashes/"))return "in_trash";
 return bundle.executablePath.isNil()?"missing":"registered";
})()`
		b, e := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", query).Output()
		if e != nil {
			return "unknown"
		}
		switch strings.TrimSpace(string(b)) {
		case "missing", "in_trash", "unregistered", "registered":
			return strings.TrimSpace(string(b))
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
