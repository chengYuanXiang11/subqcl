package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Native/default formats in CC Switch's provider import contract. A different
// format requiring a local proxy must be selected in the manager itself.
var agentProtocols = map[string]string{
	"codex": "responses", "grokbuild": "responses", "claude": "messages", "claude-desktop": "messages",
	"gemini": "gemini", "agy": "gemini", "workbuddy": "chat", "opencode": "chat",
	"openclaw": "chat", "hermes": "chat", "pi": "chat", "mcode": "chat", "kimi": "chat",
	"dsh": "chat", "omp": "chat", "copilot": "chat", "zcode": "chat",
}

func protocolFor(target string) string {
	if target == "codex-desktop" {
		return "responses"
	}
	return agentProtocols[target]
}
func gatewayMethods(target string) []string {
	switch target {
	case "env", "project":
		return []string{"direct", "manual"}
	case "codex-desktop":
		return []string{"direct", "manual"}
	case "codex", "workbuddy", "claude", "opencode":
		return []string{"direct", "ccswitch", "manual"}
	case "cursor", "windsurf", "vscode", "qoder-cli", "codebuddy-cli":
		return []string{"manual"}
	}
	if slices.Contains(guidedClients, target) {
		return []string{"manual"}
	}
	if protocolFor(target) != "" {
		return []string{"ccswitch", "manual"}
	}
	return nil
}

// A leftover data directory does not imply an installed application.
// Never read the manager database or invoke its URL handler during discovery.
func (a app) switchStatus() (string, bool) {
	home, e := os.UserHomeDir()
	var profile bool
	if e == nil {
		st, err := os.Lstat(filepath.Join(home, ".cc-switch"))
		profile = err == nil && st.IsDir()
	}
	if a.switchLookup != nil {
		return a.switchLookup(), profile
	}
	return registeredSwitch(), profile
}
func (a app) reportSwitch(out result) {
	state, profile := a.switchStatus()
	out["ccswitch_profile_present"] = profile
	out["ccswitch_handler"] = state
	out["ccswitch_detected"] = state == "registered"
	if state != "registered" {
		out["ccswitch_install_url"] = "https://github.com/farion1231/cc-switch/releases"
		out["ccswitch_hint"] = "无法确认 CC Switch 协议归属。请先核实安装及注册，或改选直连或手动说明。"
	}
	switch state {
	case "missing":
		out["ccswitch_hint"] = "未找到可用的 CC Switch，请安装或打开一次后重试。"
		if profile {
			out["ccswitch_hint"] = "发现旧配置，但无法唤起 CC Switch。请检查应用安装位置，恢复或重新安装后打开一次。"
		}
	case "in_trash":
		out["ccswitch_hint"] = "CC Switch 位于废纸篓，请恢复至应用程序目录后打开一次，再重新检查。"
	case "unregistered":
		out["ccswitch_hint"] = "已找到应用，导入协议未注册。请先打开 CC Switch 后重新检查。"
	case "other":
		out["ccswitch_hint"] = "导入协议当前指向其他应用。请修复 CC Switch 的关联后再导入。"
	case "registered":
		out["ccswitch_hint"] = "已检测到导入入口。导入后请在供应商列表确认，保留原默认项。"
	}
	out["next_action"] = "check_installation"
	if state == "registered" {
		out["next_action"] = "preview_import"
	}
}
func (a app) offline(args []string) (result, error) {
	st, e := os.Lstat(a.dir)
	if os.IsNotExist(e) {
		switch args[0] {
		case "gateway_status":
			return a.gatewayStatus()
		case "backup":
			if len(args) == 2 && args[1] == "list" {
				return result{"backups": []result{}}, nil
			}
		}
		return nil, problem("backup_not_found")
	}
	if e != nil || !st.IsDir() || !private(st) {
		return nil, storage
	}
	unlock, e := lockDir(a.dir)
	if e != nil {
		return nil, e
	}
	defer unlock()
	if args[0] == "gateway_status" {
		return a.gatewayStatus()
	}
	return a.recovery(args)
}

// Choices are hints for the next preview, never authorization to write.
func (a app) preferences() (map[string]string, error) {
	prefs := map[string]string{}
	b, fi, e := readConfig(filepath.Join(a.dir, "gateway-preferences.json"))
	if e != nil {
		return nil, e
	}
	if fi != nil && (!private(fi) || json.Unmarshal(b, &prefs) != nil || prefs == nil) {
		return nil, configUnsafe
	}
	return prefs, nil
}
func (a app) remember(target, mode string) (result, error) {
	methods := gatewayMethods(target)
	if methods == nil || mode != "clear" && !slices.Contains(methods, mode) {
		return nil, problem("invalid_arguments")
	}
	home, e := os.UserHomeDir()
	if e != nil || ensureDir(home, a.dir) != nil {
		return nil, storage
	}
	unlock, e := lockDir(a.dir)
	if e != nil {
		return nil, e
	}
	defer unlock()
	path := filepath.Join(a.dir, "gateway-preferences.json")
	b, st, e := readConfig(path)
	if e != nil {
		return nil, e
	}
	prefs, e := a.preferences()
	if e != nil {
		return nil, e
	}
	if mode == "clear" {
		delete(prefs, target)
	} else {
		prefs[target] = mode
	}
	data, e := json.Marshal(prefs)
	if e != nil {
		return nil, storage
	}
	if e = commitConfig(path, st, b, data); e != nil {
		return nil, e
	}
	return result{"target": target, "preference": mode}, nil
}

// A later model can change the shared file while leaving this entry intact.
func entrySummary(fileMatches, entryMatches bool) string {
	switch {
	case fileMatches:
		return "配置与备份匹配，尚未确认客户端加载。"
	case entryMatches:
		return "本模型条目匹配，文件其他内容有变化，无需为此恢复。尚未确认客户端加载。"
	default:
		return "未能验证当前条目，请按模型核对恢复点，不要展示配置文件。"
	}
}

func (a app) gatewayStatus() (result, error) {
	list, e := a.snapshots()
	if e != nil {
		return nil, e
	}
	rows := []result{}
	assistants := []result{}
	for _, s := range list {
		if s.State == "reverted" {
			continue
		}
		matches := a.matchesSnapshot(s)
		if strings.HasPrefix(s.Target, "assistant-") {
			assistants = append(assistants, result{"target": s.Target, "backup_id": s.ID, "files_match": matches})
			continue
		}
		entry := matches || a.entryMatches(s)
		rows = append(rows, result{"file": s.ConfigPath, "configuration_summary": entrySummary(matches, entry), "display_name": s.DisplayName, "group_id": s.GroupID, "key_id": s.KeyID, "target": s.Target, "model": s.Model, "site": s.Site, "state": s.State, "files_match": matches, "entry_matches": entry, "backup_id": s.ID, "restore_file": s.Launcher})
	}
	prefs, e := a.preferences()
	if e != nil {
		return nil, e
	}
	out := result{"hint": "按条目核对模型和 backup_id。禁止打开、打印或粘贴含凭据的配置文件。", "version": version, "preferences": prefs, "site": a.site, "direct": rows, "assistant_installations": assistants, "runtime_verified": false}
	a.reportSwitch(out)
	return out, nil
}

func (a app) gatewayCheck(in result, s *session) (result, error) {
	target, _ := in["target"].(string)
	mode, _ := in["mode"].(string)
	model, _ := in["model"].(string)
	key, _ := in["key_id"].(json.Number)
	id, _ := key.Int64()
	if target == "auto" {
		var e error
		target, e = resolveTarget(target)
		if e != nil {
			return nil, e
		}
	}
	methods := gatewayMethods(target)
	if methods == nil {
		return nil, problem("invalid_arguments")
	}
	out := result{"target": target, "choices": methods, "site": a.site, "writes": false}
	if mode == "" || mode == "ccswitch" {
		a.reportSwitch(out)
	}
	if (mode == "" || mode == "ccswitch") && slices.Contains(methods, "ccswitch") && out["ccswitch_handler"] != "registered" {
		methods = slices.DeleteFunc(methods, func(m string) bool { return m == "ccswitch" })
		out["choices"] = methods
		if mode == "" && out["ccswitch_profile_present"] != true && slices.Contains(methods, "direct") {
			out["recommended"] = "direct"
		}
		if mode == "ccswitch" {
			out["state"] = "ccswitch_unavailable"
			out["mode"] = mode
			return out, nil
		}
	}
	if mode == "" {
		if target == "project" {
			out["credential_hint"] = "项目直连需要 TOK_API_KEY。只在本机或服务端配置，禁止粘贴到聊天。缺失时请到本站密钥页配置，不能用其他客户端的密钥代替。助手查询沿用设备授权。"
			out["keys_url"] = a.site + "/keys"
		}
		out["state"] = "choose_method"
		prefs, e := a.preferences()
		if e != nil {
			return nil, e
		}
		if prefs[target] != "" {
			out["saved_preference"] = prefs[target]
		}
		if slices.Contains(methods, prefs[target]) {
			out["preference"] = prefs[target]
		}
		list, e := a.snapshots()
		if e != nil {
			return nil, e
		}
		for _, p := range list {
			if p.Target == target && p.State == "active" && p.Site == a.site {
				out["previous_method"] = "direct"
				break
			}
		}
		return out, nil
	}
	if !slices.Contains(methods, mode) || mode != "manual" && (id <= 0 || model == "") {
		return nil, problem("invalid_arguments")
	}
	if mode == "manual" {
		out["mode"] = mode
		out["state"] = "instructions_only"
		out["url"] = a.site + "/keys"
		out["guide"] = a.site + "/docs/INSTALL.md"
		return out, nil
	}
	var cap modelCapability
	model, verification, e := a.selectModel(id, target, model, s, &cap)
	if e != nil {
		return nil, e
	}
	out["mode"] = mode
	out["key_id"] = id
	out["model"] = model
	out["model_check"] = verification
	if cap.Group > 0 {
		out["display_name"] = modelLabel(model, cap.KeyName)
		out["key_name"] = safeLabel(cap.KeyName)
		out["group_name"] = cap.GroupName
		out["group_id"] = cap.Group
		out["supports_tools"] = cap.Tools
		out["protocol"] = protocolFor(target)
		out["basis"] = cap.Basis
	}
	out["billable_call_verified"] = false

	out["state"] = "checked"
	switch mode {
	case "ccswitch":
		out["state"] = "import_confirmation_required"
		out["next_action"] = "confirm_import"
		out["preserve_default"] = true
		out["hint"] = "仅新增，保留现有默认供应商。请本人在网页确认，然后在 CC Switch 查看列表。未收到导入或启用回执。"
		q := url.Values{"app": {target}, "key": {strconv.FormatInt(id, 10)}, "model": {model}}
		q.Set("group", strconv.FormatInt(cap.Group, 10))
		q.Set("until", strconv.FormatInt(time.Now().Add(5*time.Minute).Unix(), 10))
		out["url"] = a.site + "/profile/devices#tok-import?" + q.Encode()
		out["activation_state"] = "unknown"
		out["import_state"] = "not_confirmed"
		out["verification_source"] = "protocol_registration_only"
		out["rollback"] = "请在 CC Switch 核对默认供应商后，仅移除本次新增项。"

	case "direct":
		if e := a.directPreview(id, target, model, out, cap.Tools); e != nil {
			return nil, e
		}
	}
	return out, nil
}
func (a app) directPreview(id int64, target, model string, out result, tools *bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return storage
	}
	path, err := a.targetPath(home, id, target)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if target != "project" {
		rel, err := filepath.Rel(home, dir)
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			return configUnsafe
		}
		for cursor := dir; cursor != filepath.Clean(home); cursor = filepath.Dir(cursor) {
			st, err := os.Lstat(cursor)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil || !st.IsDir() || !trustedConfigPath(st) {
				return configUnsafe
			}
		}
	}
	if target == "codex" {
		if err = checkCodexBase(dir, a.site); err != nil {
			return err
		}
	}
	old, st, err := readConfig(path)
	if err != nil {
		return err
	}
	if st != nil {
		switch target {
		case "workbuddy":
			if _, e := workBuddySettings(old, a.site, model, "", tools, ""); e != nil {
				return e
			}
		case "claude", "opencode":
			if _, err = configObject(old); err != nil {
				return err
			}
		case "codex-desktop":
			if _, err = desktopSettings(old, a.site, a.clientToken(id, target, path), ""); err != nil {
				return err
			}
		case "codex":
			if _, _, err = codexSettings(old, a.site, model, a.clientToken(id, target, path)); err != nil {
				return err
			}
		}
	}
	out["file"] = path
	out["exists"] = st != nil
	out["change"] = "create"
	if st != nil {
		out["change"] = "merge_or_reuse"
	}
	out["credential_conflict_check"] = "before_write"
	out["next"] = "key_configure"
	out["rollback"] = a.cli() + " rollback --target " + target
	return nil
}

func (a app) matchSnapshot(verify result) error {
	status, e := a.offline([]string{"gateway_status"})
	if e != nil {
		return e
	}
	if verify["mode"] == "ccswitch" {
		delete(verify, "url")
		if verify["state"] == "import_confirmation_required" {
			verify["state"] = "client_confirmation_needed"
		}
		return nil
	}
	verify["runtime_verified"] = false
	if verify["mode"] == "direct" {
		verify["state"] = "not_configured"
		for _, rec := range status["direct"].([]result) {
			if rec["file"] != verify["file"] || rec["target"] != verify["target"] || rec["site"] != a.site || rec["state"] != "active" {
				continue
			}
			if rec["model"] != verify["model"] || rec["key_id"] != verify["key_id"] {
				if verify["state"] == "not_configured" {
					verify["state"] = "different_configuration"
				}
				continue
			}
			verify["state"] = "configuration_changed"
			if rec["files_match"] == true || rec["entry_matches"] == true {
				verify["state"] = "files_verified"
			}
			verify["backup_id"] = rec["backup_id"]
			break
		}
	}
	return nil
}

func (a app) matchesSnapshot(s snapshot) bool {
	matches := true
	if s.Token != "" {
		home, e := os.UserHomeDir()
		if e != nil || !a.validCredentialPath(s) || checkSetupParent(home, s.Token, false) != nil {
			matches = false
		} else {
			token, st, err := readConfig(s.Token)
			if err != nil || st == nil || !private(st) || digest(token) != s.TokenDigest {
				matches = false
			}
		}
	}
	for _, f := range s.Files {
		parent, e := filepath.EvalSymlinks(filepath.Dir(f.Path))
		if e != nil || parent != f.Parent {
			matches = false
			break
		}
		b, info, e := readConfig(f.Path)
		if e != nil || info == nil || !private(info) || digest(b) != f.After {
			matches = false
			break
		}
	}

	return matches
}
