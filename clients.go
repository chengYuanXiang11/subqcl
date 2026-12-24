package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

// Host-managed clients get instructions only. Do not guess their profile
// paths or assume that they implement both transports.
var localClients = []string{"codex", "codex-desktop", "claude", "claude-desktop", "workbuddy", "opencode", "gemini", "cursor", "vscode", "windsurf", "openclaw", "qoder-cli", "codebuddy-cli"}
var guidedClients = []string{"trae", "codebuddy", "qoder", "cline", "roo", "kilo", "continue", "qwen", "aider", "goose", "zed", "jetbrains", "cherry-studio", "chatbox", "chatwise", "5ire", "t3", "chatgpt", "claude-web", "dify", "n8n", "open-webui", "lobechat", "anythingllm"}

func (a app) hostInstructions(client string) result {
	return result{"client": client, "state": "manual_setup_required", "next_action": "configure_host", "writes": false, "site": a.site,
		"server_name": a.mcpName(), "command": "npx", "args": a.npxArgs(packageVersion, "mcp"), "remote_url": a.site + "/mcp",
		"guide": a.site + "/skills/subqcl/clients/hosts.md", "gateway_choices": gatewayMethods(client),
		"hint": "核对当前宿主支持的接入方式。仅在支持时选择本地 stdio 或远程 OAuth，未检测到工具前不能报告连接成功。"}
}

func guided(client string) bool {
	return slices.Contains(guidedClients, client) || agentProtocols[client] != "" && !slices.Contains(localClients, client)
}
func userConfigRoot(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support")
	case "windows":
		if v := os.Getenv("APPDATA"); v != "" {
			return v
		}
		return filepath.Join(home, "AppData", "Roaming")
	}
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return v
	}
	return filepath.Join(home, ".config")
}
func mcpField(client string) string {
	switch client {
	case "opencode":
		return "mcp"
	case "vscode":
		return "servers"
	case "openclaw":
		return "mcp.servers"
	default:
		return "mcpServers"
	}
}
