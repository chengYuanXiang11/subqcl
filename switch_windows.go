//go:build windows

package main

import (
	"golang.org/x/sys/windows/registry"
	"strings"
)

func registeredSwitch() string {
	k, e := registry.OpenKey(registry.CLASSES_ROOT, `ccswitch\shell\open\command`, registry.QUERY_VALUE)
	if e == registry.ErrNotExist {
		return "missing"
	}
	if e != nil {
		return "unknown"
	}
	defer k.Close()
	cmd, _, e := k.GetStringValue("")
	if e != nil {
		return "unknown"
	}
	cmd = strings.ToLower(cmd)
	if strings.Contains(cmd, `\cc-switch.exe"`) || strings.Contains(cmd, `\cc switch.exe"`) {
		return "registered"
	}
	return "other"
}
