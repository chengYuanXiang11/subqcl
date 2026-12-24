package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pelletier/go-toml/v2"
)

//go:embed skill/SKILL.md
var skillSource []byte

//go:embed skill/references/*.md skill/clients/*.md
var skillAssets embed.FS

// Only replace byte-identical references shipped with a previous release.
var priorReferences = map[string][]string{
	"clients/workbuddy.md": {"c418b019abcec02d04ed736993277440163beb0c99147a8910cb9e91e8520261"},
	"clients/codex.md": {
		"d96bbfe52d7a4de5b3e54bce7dc47643d9431e3ccb7e688ebfe860db9489b87b",
	},
	"references/account.md": {
		"ccffecfecc7c09d3aa93ad0f03ce55154d4a73c63e873846326638fa908031df",
		"f544935aa7ff8c23ceb1b47ceec9778d196e69683d464e40d73469cda8ce106a",
		"7b439953ed6c4d9db7e7e75cc8c4a885bf170979bbdf4eafbb1bb7aaa403f4d0",
		"87d458a3519fa82fd4ee33dafee020ace39b6b9812107e0d3b517b42c6500228",
	},
	"references/billing.md": {
		"5a35548c2863747f6745908bb39c1c3168840cc864104a745479012612053a30",
		"df6c9040c3417ded59596b38ee580e86f86d50823e3f3ce9f312b9981782f3ac",
		"5d37c993013048388ecf2038a416a18efdb6cdf1ac9b1711c20190b6dc687dfd",
		"68d8095d1fbf48de5222ef9e23c7630a7932097b70193cfc52b6eb9bd3e993aa",
	},
	"references/diagnosis.md": {
		"4d817fe04fc1a02cf78cb46902855bf60e62b8f51c61c4d30a0658965257d738",
		"7f687ad4d859b580cf8d2acb44a778c46dc0e1ffcb9e384917e1828871223056",
		"3a98e57e17a96608319997f0840d8332564e23869ae2b37b875d4605900de122",
	},
	"references/gateway.md": {
		"696fa7194cffe15e679d454a60d780eb260c511bb73f95b6321d3db7d0cf5bdc",
		"fdd2ae373ddfebc3018a3ead736a15196f1341c6e87f4cc88991c419c4430854",
		"7335effcb1564798021bf24af1054063a7a4f52fee878d6d9648f9ebeef4d39f",
		"6ffb82e762c319904adfb032d024bf689142ce1b6eeb14c7df039c5fff6b019e",
		"d2fa922ea8a13de89d64132a0feedf82c56eef83631fbd0f68caa66d6ce1d056",
	},
	"references/models.md": {
		"236424212ddaa6e607f6fe9d86f23fecdb5cf386b4f08d425977023196d924be",
		"35ea00c8c249ad210e6c1427844c7e79b37c1e3898f1f27563907136051d43d4",
		"e483f59f387e9ca638d15a4f948f52be399c05fe98833f4a19a46a71033fef53",
		"6a26d803bb213b9f30bb5b1d9089d3691bda679eb541f61a88c065f483a25f4a",
		"ae64a333f830e038791da7bfac44775cb9a700da3eafcb1328a1a17e1777af46",
	},
	"references/presentation.md": {
		"a13e9645f430a0682500877c54256550e36b4a40a566b2f86b6a138c4d831baf",
		"264db19b135e87e3545dbe4fd635df2b5740bde810fa66ae87b9f8ba41b19cfb",
		"e880246d1c639b9ae1d4225a5a03ff932e308535494eaf9b631b7dc94e372933",
	},
}

// Custom references are never silently overwritten.
func skillReferences(home, root string, readOnly bool) ([]change, error) {
	var changes []change
	for _, dir := range []string{"references", "clients"} {
		entries, e := skillAssets.ReadDir("skill/" + dir)
		if e != nil {
			return nil, e
		}
		for _, entry := range entries {
			path := filepath.Join(root, dir, entry.Name())
			if e := checkSetupParent(home, path, !readOnly); e != nil {
				return nil, e
			}
			data, e := skillAssets.ReadFile("skill/" + dir + "/" + entry.Name())
			if e != nil {
				return nil, e
			}
			b, st, e := readConfig(path)
			if e != nil {
				return nil, e
			}
			if bytes.Equal(data, b) {
				continue
			}
			if path := dir + "/" + entry.Name(); st != nil && !slices.Contains(priorReferences[path], digest(b)) {
				return nil, configConflict
			}
			changes = append(changes, change{path, st, b, data})
		}
	}
	return changes, nil
}

// Previous signed-off release contents. Local edits are never replaced.
func knownSkill(b []byte) bool {
	switch digest(b) {
	case "e0afeeb84d68dc44a5791214625b4965d4e7c9b058b5cc47ebc2d4f333df1ed9",
		"9c4754dccca56cd06e2def727f47b7e2ba0d2cd75461965e27bc2f884f954748",
		"1b89310558d18ceac341a04e9fcde64925b45035a390f97241376d1952a3d80a",
		"5a622eda0ef13c3afeba2b268e975a65715b3ec5253cd9b628daefef725dfd49",
		"b3c88eb9d59557fbf8372c76943696f68fda32f3cb1bb44b0f8faa321bccc732",
		"f0f5b87c3b947ef45f5c5b6325df3cea9c511b8ea4aeb64c227c0329dfa830b7",
		"b4c69b61e0c3c4a551892798699fdb9c6db5f6ad8fb8ba26ad16a6474eeb9091",
		"f67fbb4498728b9587368a85fe0f5bcefed0203914974491a3de7ac75f2883c8",
		"0b18a496d3dd6044d31c262d2fb47bd5f409ca095ee7a66e1c648c0806a7d662",
		"ed4b75c4b8edebf1fc7956000e3b31b9c159630595ac375c06d43cb8ebc7c691",
		"36286690c667bed0faefafb202967ed2e64d470fd2ba348d0c2a8f4b704ceaa9",
		"6ea6d861d5ef378540fe935de75317f3d94a55f234b545096f5ae755cc1ff216",
		"28eb66eea3da312804ea3d0298c0b21fd6a054594d66c66e609684b687efc757",
		"054bb010036be9ea792633749174a578d1136700c2079588c26f4edcb74bff75",
		"18f8e571fafc05501d6c85b5dcb9f709da286324041ea8e67edd856b1c410e13":
		return true
	}
	return false
}

type setupPaths struct{ skill, config string }

func clientPaths(home, client string) (setupPaths, error) {
	var skill, config string
	switch client {
	case "qoder-cli":
		skill = ".qoder"
		config = filepath.Join(home, skill, "settings.json")
	case "codebuddy-cli":
		skill = ".codebuddy"
		config = filepath.Join(home, skill, ".mcp.json")
		legacy := filepath.Join(home, skill, "mcp.json")
		if _, e := os.Lstat(legacy); e == nil {
			if _, e := os.Lstat(config); !os.IsNotExist(e) {
				return setupPaths{}, configConflict
			}
			config = legacy
		} else if !os.IsNotExist(e) {
			return setupPaths{}, configUnsafe
		}
	case "claude-desktop":
		return setupPaths{"", filepath.Join(userConfigRoot(home), "Claude", "claude_desktop_config.json")}, nil
	case "vscode":
		skill = ".agents"
		config = filepath.Join(userConfigRoot(home), "Code", "User", "mcp.json")
	case "windsurf":
		return setupPaths{"", filepath.Join(home, ".codeium", "windsurf", "mcp_config.json")}, nil
	case "openclaw":
		if os.Getenv("OPENCLAW_CONFIG_PATH") != "" || os.Getenv("OPENCLAW_STATE_DIR") != "" {
			return setupPaths{}, configUnsafe
		}
		skill = ".openclaw"
		config = filepath.Join(home, skill, "openclaw.json")
	case "codex", "codex-desktop":
		root := os.Getenv("CODEX_HOME")
		if root == "" {
			root = filepath.Join(home, ".codex")
		}
		config = filepath.Join(root, "config.toml")
		skill = ".agents"
	case "workbuddy":
		skill = ".workbuddy"
		config = filepath.Join(home, skill, "mcp.json")
	case "gemini":
		skill = ".gemini"
		config = filepath.Join(home, skill, "settings.json")
	case "cursor":
		skill = ".cursor"
		config = filepath.Join(home, skill, "mcp.json")
	case "claude":
		skill = ".claude"
		config = filepath.Join(home, ".claude.json")
	case "opencode":
		root := os.Getenv("XDG_CONFIG_HOME")
		if root == "" {
			root = filepath.Join(home, ".config")
		}
		dir := filepath.Join(root, "opencode")
		config = filepath.Join(dir, "opencode.json")
		if _, e := os.Lstat(config + "c"); !os.IsNotExist(e) {
			return setupPaths{}, configConflict
		}
		return setupPaths{filepath.Join(dir, "skills", "subqcl", "SKILL.md"), config}, nil
	default:
		return setupPaths{}, problem("target_required")
	}
	return setupPaths{filepath.Join(home, skill, "skills", "subqcl", "SKILL.md"), config}, nil
}

func (a app) managedPath() (string, []byte, error) {
	src, e := os.Executable()
	if e != nil {
		return "", nil, storage
	}
	buf, e := os.ReadFile(src)
	if e != nil {
		return "", nil, storage
	}
	file := "subqcl-" + digest(buf)[:24]
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	return filepath.Join(a.dir, "bin", file), buf, nil
}
func ensureNative(path string, buf []byte, install bool) error {
	st, e := os.Lstat(path)
	if os.IsNotExist(e) && install {
		if e = commitConfig(path, nil, nil, buf); e != nil {
			return e
		}
		if e = os.Chmod(path, 0700); e != nil {
			return storage
		}
		st, e = os.Lstat(path)
	}
	if e != nil || !st.Mode().IsRegular() || !private(st) || st.Size() != int64(len(buf)) {
		return configUnsafe
	}
	raw, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(raw, buf) {
		return configConflict
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0100 == 0 {
		if !install {
			return configUnsafe
		}
		if os.Chmod(path, 0700) != nil {
			return storage
		}
	}
	return nil
}

// A standalone transport check can prove that the local server works, not
// that a running host has refreshed its own tool registry.
func (a app) checkMCP(path string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, a.scopedArgs("mcp")...)
	cli := mcp.NewClient(&mcp.Implementation{Name: "subqcl-check", Version: version}, nil)
	session, e := cli.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if e != nil {
		return 0, problem("mcp_start_failed")
	}
	defer session.Close()
	tools, e := session.ListTools(ctx, nil)
	if e != nil || (len(tools.Tools) != publicToolCount() && len(tools.Tools) != len(commands)) {
		return 0, problem("mcp_discovery_failed")
	}
	seen := map[string]bool{}
	for _, tool := range tools.Tools {
		if _, ok := commands[tool.Name]; !ok || seen[tool.Name] {
			return 0, problem("mcp_discovery_failed")
		}
		seen[tool.Name] = true
	}
	for name := range commands {
		if !adminTool(name) && !seen[name] {
			return 0, problem("mcp_discovery_failed")
		}
	}
	// Never start a pairing or call a model during installation.
	reply, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "gateway_status", Arguments: result{}})
	if e != nil || reply.IsError || len(reply.Content) != 1 {
		return 0, problem("mcp_read_failed")
	}
	text, ok := reply.Content[0].(*mcp.TextContent)
	var status struct {
		Site    string `json:"site"`
		Version string `json:"version"`
	}
	if !ok || json.Unmarshal([]byte(text.Text), &status) != nil || status.Site != a.site || status.Version != version {
		return 0, problem("mcp_read_failed")
	}
	return len(seen), nil
}

func (a app) mcpEntry(client, path string) result {
	if client == "opencode" {
		return result{"type": "local", "command": append([]string{path}, a.scopedArgs("mcp")...), "enabled": true}
	}
	row := result{"command": path, "args": a.scopedArgs("mcp")}
	if client == "claude" || client == "vscode" || client == "qoder-cli" || client == "codebuddy-cli" {
		row["type"] = "stdio"
	}
	return row
}
func (a app) ownedEntry(client, path string, v any) bool {
	if sameJSON(v, a.mcpEntry(client, path)) {
		return true
	}
	var row map[string]any
	b, e := json.Marshal(v)
	if e != nil || json.Unmarshal(b, &row) != nil {
		return false
	}
	exe, _ := row["command"].(string)
	if client == "opencode" {
		parts, _ := row["command"].([]any)
		if len(parts) != 1+len(a.scopedArgs("mcp")) {
			return false
		}
		exe, _ = parts[0].(string)
	}
	if filepath.Dir(exe) != filepath.Dir(path) || !strings.HasPrefix(filepath.Base(exe), "subqcl-") {
		return false
	}
	tag := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(exe), "subqcl-"), ".exe")
	if len(tag) != 24 || strings.Trim(tag, "0123456789abcdef") != "" {
		return false
	}
	return sameJSON(v, a.mcpEntry(client, exe))
}

func (a app) mcpConfig(client string, old []byte, exe string) ([]byte, error) {
	name := a.mcpName()
	entry := a.mcpEntry(client, exe)
	if isCodex(client) {
		var doc struct {
			Servers map[string]any `toml:"mcp_servers"`
		}
		if toml.Unmarshal(old, &doc) != nil {
			return nil, configUnsafe
		}
		if v, ok := doc.Servers[name]; ok {
			if sameJSON(v, entry) {
				return old, nil
			}
			if !a.ownedEntry(client, exe, v) {
				return nil, configConflict
			}
			row := v.(map[string]any)
			prior := row["command"].(string)
			escaped, e := toml.Marshal(map[string]string{"command": prior})
			if e != nil || bytes.Count(old, escaped) != 1 {
				return nil, configConflict
			}
			replacement, e := toml.Marshal(map[string]string{"command": exe})
			if e != nil {
				return nil, configUnsafe
			}
			data := bytes.Replace(old, escaped, replacement, 1)
			var next struct {
				Servers map[string]any `toml:"mcp_servers"`
			}
			if toml.Unmarshal(data, &next) != nil || !sameJSON(next.Servers[name], entry) {
				return nil, configConflict
			}
			return data, nil
		}
		block, e := toml.Marshal(map[string]any{"mcp_servers": map[string]any{name: entry}})
		if e != nil {
			return nil, configUnsafe
		}
		block = bytes.TrimPrefix(block, []byte("[mcp_servers]\n"))
		data := append(append(bytes.Clone(old), '\n'), block...)
		var next struct {
			Servers map[string]any `toml:"mcp_servers"`
		}
		if toml.Unmarshal(data, &next) != nil || !sameJSON(next.Servers[name], entry) {
			return nil, configConflict
		}
		return data, nil
	}
	doc, e := configObject(old)
	if e != nil {
		return nil, e
	}
	field := mcpField(client)
	root := doc
	if client == "openclaw" {
		if root["$include"] != nil {
			return nil, configConflict
		}
		doc, e = configObject(root["mcp"])
		if e != nil || doc["$include"] != nil {
			return nil, configConflict
		}
		field = "servers"
	}
	servers, e := configObject(doc[field])
	if e != nil {
		return nil, e
	}
	if raw, ok := servers[name]; ok {
		var v map[string]any
		if json.Unmarshal(raw, &v) != nil || !a.ownedEntry(client, exe, v) {
			return nil, configConflict
		}
		if sameJSON(v, entry) {
			return old, nil
		}
	}
	servers[name], _ = json.Marshal(entry)
	doc[field], _ = json.Marshal(servers)
	if client == "openclaw" {
		root["mcp"], _ = json.Marshal(doc)
	}
	return formattedJSON(root)
}

func checkSetupParent(home, path string, create bool) error {
	dir := filepath.Dir(path)
	if dir == home {
		return nil
	}
	if create {
		return ensureDir(home, dir)
	}
	rel, e := filepath.Rel(home, dir)
	if e != nil || !filepath.IsLocal(rel) {
		return configUnsafe
	}
	cur := home
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		cur = filepath.Join(cur, part)
		st, e := os.Lstat(cur)
		if errors.Is(e, os.ErrNotExist) {
			return nil
		}
		if e != nil || !st.IsDir() || !trustedConfigPath(st) {
			return configUnsafe
		}
	}
	return nil
}

func (a app) setupClient(action, client string) (result, error) {
	home, e := os.UserHomeDir()
	if e != nil {
		return nil, storage
	}
	if client == "" || client == "auto" {
		client, e = resolveTarget("auto")
		if e != nil {
			return result{"state": "choose_client", "next_action": "choose_client", "clients": localClients}, nil
		}
	}
	if guided(client) {
		return a.hostInstructions(client), nil
	}
	paths, e := clientPaths(home, client)
	if e != nil {
		return nil, e
	}
	readOnly := action == "mcp check" || action == "doctor"
	skill := !strings.HasPrefix(action, "mcp ")
	local := !strings.HasPrefix(action, "skills ")
	if local && isCodex(client) && os.Getenv("T3_ACP_MCP_NODE") != "" {
		return nil, problem("host_managed_mcp")
	}
	if e = checkSetupParent(home, filepath.Join(a.dir, "session.json"), !readOnly); e != nil {
		return nil, e
	}
	out := result{"target": "assistant-" + client, "client": client, "state": "checked", "session_tools": "unknown", "fallback": a.cli(), "site": a.site}
	changes := []change{}
	if paths.skill == "" {
		if !local {
			return nil, problem("feature_not_supported")
		}
		skill = false
		out["skill"] = "host_managed"
	}
	if skill {
		if e = checkSetupParent(home, paths.skill, !readOnly); e != nil {
			return nil, e
		}
		b, info, e := readConfig(paths.skill)
		if e != nil {
			return nil, e
		}
		switch {
		case bytes.Equal(b, skillSource):
			out["skill"] = "current"
		case info != nil && !knownSkill(b):
			out["skill"] = "custom_preserved"
		case readOnly:
			out["skill"] = "missing_or_old"
		default:
			changes = append(changes, change{paths.skill, info, b, skillSource})
			out["skill"] = "saved"
		}
		if out["skill"] != "custom_preserved" {
			refs, err := skillReferences(home, filepath.Dir(paths.skill), readOnly)
			if err != nil {
				return nil, err
			}
			if len(refs) > 0 {
				if readOnly {
					out["skill"] = "missing_or_old"
				} else {
					changes = append(refs, changes...)
					out["skill"] = "saved"
				}
			}
		}
	}
	if local {
		exe, bin, e := a.managedPath()
		if e != nil {
			return nil, e
		}
		if e = checkSetupParent(home, paths.config, !readOnly); e != nil {
			return nil, e
		}
		b, info, e := readConfig(paths.config)
		if e != nil {
			return nil, e
		}
		data, e := a.mcpConfig(client, b, exe)
		if e != nil {
			return nil, e
		}
		if e = checkSetupParent(home, exe, !readOnly); e != nil {
			return nil, e
		}
		if readOnly && (!bytes.Equal(b, data) || ensureNative(exe, bin, false) != nil) {
			out["state"] = "repair_required"
			out["next"] = a.cli() + " mcp repair --client " + client
			return out, nil
		}
		if e = ensureNative(exe, bin, !readOnly); e != nil {
			return nil, e
		}
		count, e := a.checkMCP(exe)
		if e != nil {
			return nil, e
		}
		out["server_name"] = a.mcpName()
		if installation, err := a.installationID(true); err == nil {
			out["installation_id"] = installation
		}
		// npx only lends us its PATH during bootstrap. Keep the verified
		// executable and site arguments together for all subsequent commands.
		delete(out, "fallback")
		out["executable"] = exe
		prefix := append([]string{exe}, a.siteArgs()...)
		out["cli_argv"] = prefix
		out["fallback_argv"] = append(prefix, "account", "overview")
		out["cli_installations"] = installations()
		out["mcp"] = "handshake_and_read_verified"
		out["tools"] = count
		if !bytes.Equal(b, data) {
			changes = append(changes, change{paths.config, info, b, data})
		}
	}
	if readOnly {
		return out, nil
	}
	lock, e := lockDir(a.dir)
	if e != nil {
		return nil, e
	}
	defer lock()
	out["state"] = "installed"
	return a.applyChanges(out, "", changes)
}

func (a app) setupArgs(args []string) (result, error) {
	action := args[0]
	tail := args[1:]
	if action == "skills" || action == "mcp" {
		if len(tail) == 0 {
			return nil, problem("invalid_arguments")
		}
		action += " " + tail[0]
		tail = tail[1:]
	}
	if !slices.Contains([]string{"install", "setup", "doctor", "skills install", "skills sync", "mcp install", "mcp repair", "mcp check"}, action) {
		return nil, problem("invalid_arguments")
	}
	client := ""
	if len(tail) == 2 && tail[0] == "--client" {
		client = tail[1]
	} else if len(tail) != 0 {
		return nil, problem("invalid_arguments")
	}
	out, e := a.setupClient(action, client)
	if e == nil && out["state"] == "installed" && out["mcp"] == "handshake_and_read_verified" {
		a.recordInstalled(packageVersion)
	}
	if e != nil || action != "setup" || out["state"] != "installed" {
		return out, e
	}
	status, e := a.run([]string{"status"})
	if e != nil {
		return out, e
	}
	if status["state"] == "not_authorized" {
		status, e = a.run([]string{"login", "--start"})
		if e != nil {
			return out, e
		}
	}
	out["connection"] = status
	switch status["state"] {
	case "authorized":
		out["next_action"] = "account_overview"
		out["hint"] = "已连接。用 account_overview 查询一次概况。当前会话未加载本地 MCP 时按参数数组执行 fallback_argv。"
	case "authorization_pending":
		out["next_action"] = status["next_action"]
		out["hint"] = status["hint"]
	}
	return out, nil
}
