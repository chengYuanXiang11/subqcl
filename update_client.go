package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
)

// The setup check verifies the registered executable and Skill files, never
// the tools already loaded inside a running desktop application.
func (a app) checkInstalledClient(client string, out result) {
	state, e := a.setupClient("doctor", client)
	if e != nil {
		out["client_error"] = a.commandError("doctor", e)
		return
	}
	out["client_status"] = state
	out["sync_needed"] = out["newer"] == true || state["state"] == "repair_required" || state["skill"] == "missing_or_old"
}

// Run the promoted release's installer. The currently running executable
// still embeds the previous Skill, even after npm files have been replaced.
func (a app) runInstalled(ctx context.Context, root, op, client string) (result, error) {
	if root == "" {
		return a.setupClient(op, client)
	}
	node, err := exec.LookPath("node")
	if err != nil || !filepath.IsAbs(node) {
		return nil, problem("npm_unavailable")
	}
	args := append([]string{filepath.Join(root, "bin", "subqcl.cjs")}, a.scopedArgs(op)...)
	cmd := exec.CommandContext(ctx, node, append(args, "--client", client)...)
	cmd.Dir = root
	raw, e := cmd.Output()
	if e != nil {
		var exit *exec.ExitError
		if errors.As(e, &exit) {
			var failure struct {
				Error problem `json:"error"`
			}
			if json.Unmarshal(exit.Stderr, &failure) == nil {
				switch failure.Error {
				case configConflict, configUnsafe, "host_managed_mcp", "recovery_required", "mcp_start_failed", "mcp_discovery_failed", "mcp_read_failed":
					return nil, failure.Error
				}
			}
		}
		return nil, problem("update_verification_failed")
	}
	var state result
	if json.Unmarshal(raw, &state) != nil || state["site"] != a.site || state["client"] != client {
		return nil, protocol
	}
	return state, nil
}

func (a app) syncUpdatedClient(ctx context.Context, out result, client, root string) {
	out["client"] = client
	out["session_tools"] = "unknown"
	state, err := a.runInstalled(ctx, root, "install", client)
	if err == nil {
		out["client_install"] = state
		if state["changed"] == true {
			out["changed"] = true
		}
		if state["state"] != "installed" {
			err = problem("update_verification_failed")
		}
	}
	if err == nil {
		var verified result
		verified, err = a.runInstalled(ctx, root, "doctor", client)
		if err == nil {
			out["client_status"] = verified
			if verified["state"] != "checked" || verified["mcp"] != "handshake_and_read_verified" || (verified["skill"] != "current" && verified["skill"] != "host_managed") {
				err = problem("update_verification_failed")
			}
		}
	}
	if err != nil {
		out["partial"] = true
		out["client_error"] = a.commandError("install", err)
		out["next"] = a.cli() + " doctor --client " + client
		out["hint"] = "客户端未完成同步或验证。保留自定义文件，核对客户端状态后再继续。"
		return
	}
	out["synced"] = true
	if out["changed"] == true {
		out["next_action"] = "reconnect"
		out["hint"] = "已同步并核对本机安装。请在客户端重连 MCP 或重启后新开会话。"
	}
}
