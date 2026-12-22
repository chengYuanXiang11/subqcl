package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The raw value must never become an MCP tool result.
func lookupCommand(name string) (command, bool) {
	if name == "key_reveal" {
		return command{"仅供本人在交互式终端按编号查看密钥，不可由 AI 执行。配置请用 key_configure。", "!key_id:int", true, false}, true
	}
	spec, ok := commands[name]
	return spec, ok
}

const (
	configConflict = problem("config_conflict")
	configUnsafe   = problem("unsafe_config")
)

var safeKey = regexp.MustCompile("^[A-Za-z0-9_-]+$")

func (a app) useKey(op string, in result, s *session) (result, error) {
	id, _ := in["key_id"].(json.Number).Int64()
	target, _ := in["target"].(string)
	var prior *snapshot
	purpose := ""
	var cap modelCapability
	var model, verification string
	if op == "key_reveal" {
		if !interactiveTerminal(os.Stdin) || !interactiveTerminal(os.Stdout) {
			return nil, problem("terminal_required")
		}
	} else {
		var err error
		target, err = resolveTarget(target)
		if err != nil {
			return nil, err
		}
		if target == "project" {
			if _, err = projectDir(); err != nil {
				return nil, err
			}
		}
		requested, _ := in["model"].(string)
		if op == "gateway_rotate" {
			binding, _ := in["backup_id"].(string)
			prior, err = a.rotationSource(target, binding)
			if err != nil {
				return nil, err
			}
			if target == "env" && id != prior.KeyID {
				return nil, configConflict
			}
			requested = prior.Model
			purpose = "rotate"
		}
		model, verification, err = a.selectModel(id, target, requested, s, &cap)

		if err != nil {
			return nil, err
		}
		previewID := id
		if prior != nil {
			previewID = prior.KeyID
			a.selectedToken = prior.Token
		}
		if err = a.directPreview(previewID, target, model, result{}, cap.Tools); err != nil {
			return nil, err
		}
	}
	var reply struct {
		ID      int64     `json:"id"`
		Key     string    `json:"key"`
		Request *approval `json:"request"`
		Receipt string    `json:"request_id"`
		Check   bool      `json:"check_after_write"`
		Group   int64     `json:"group_id"`
	}
	method, body := "key_reveal", result{"key_id": id}
	if op == "gateway_rotate" || op == "key_configure" {
		method = "configure_once"
		if request, ok := in["request_id"].(string); ok {
			if !idPattern.MatchString(request) {
				return nil, problem("invalid_arguments")
			}
			body["request_id"] = request
		}
		if prior != nil {
			body["previous_key_id"] = prior.KeyID
			body["binding"] = prior.ID
		} else if target == "project" {
			dir, e := projectDir()
			if e != nil {
				return nil, e
			}
			body["binding"] = digest([]byte(dir))
		}
		body["target"] = target
		body["model"] = model
	}
	if err := a.call(method, body, s, &reply); err != nil {
		return nil, err
	}
	if r := reply.Request; r != nil {
		if resume, _ := in["request_id"].(string); resume != "" && resume != r.RequestID || r.Purpose != purpose || prior != nil && (r.Binding != prior.ID || r.Previous != prior.KeyID) || op == "key_reveal" || r.ID != id || r.Target != target || r.Model != model || !idPattern.MatchString(r.RequestID) || reply.Key != "" {
			return nil, protocol
		}
		if r.State == "denied" {
			return nil, problem("configuration_denied")
		}
		if r.State != "pending" {
			return nil, protocol
		}
		return a.pendingApproval(*r), nil
	}
	if reply.ID != id || !safeKey.MatchString(reply.Key) {
		return nil, protocol
	}
	if op == "key_reveal" {
		return result{"id": id, "key": reply.Key}, nil
	}
	if reply.Group > 0 && cap.Group > 0 && cap.Group != reply.Group {
		return nil, problem("configuration_changed")
	}
	a.boundGroup = cap.Group
	var out result
	var err error
	if prior != nil {
		out, err = a.replaceCredential(*prior, id, reply.Key)
	} else {
		out, err = a.installWithCapabilities(id, target, model, reply.Key, cap.Tools)
	}
	if err == nil && agentProtocols[target] != "" && model != "" {
		out["runtime_verified"] = false
		out["billable_call_verified"] = false
		out["next"] = "subqcl gateway diagnose " + target
		if reply.Check {
			// Preserve the restore command even when the remote read-only check fails.
			check, checkErr := a.connection("connection_check", target, id, model, digest([]byte(reply.Key)), cap.Group, "", "", s)
			if checkErr != nil {
				check = commandError("connection_check", checkErr)
			}
			out["post_check"] = check
			if check["state"] == "gateway_visible" && out["backup_id"] != nil {
				out["optional_paid_test"] = "subqcl gateway probe " + target + " " + out["backup_id"].(string)
			}
		} else {
			out["post_check"] = result{"state": "server_upgrade_required"}
		}
	}
	if err == nil && verification != "" {
		out["model_check"] = verification
		if cap.Group > 0 {
			out["group_id"] = cap.Group
			out["key_name"] = cap.KeyName
			out["group_name"] = cap.GroupName
		}
	}
	if reply.Check && idPattern.MatchString(reply.Receipt) {
		state := "client_failed"
		if err == nil {
			state = "client_written"
			if check, ok := out["post_check"].(result); ok && check["state"] == "gateway_visible" {
				state = "client_checked"
			}
		}
		var ack struct{ State string }
		ackErr := a.call("configuration_result", result{"request_id": reply.Receipt, "state": state}, s, &ack)
		if err == nil {
			out["receipt_sent"] = ackErr == nil && ack.State == "recorded"
		}
	}
	return out, err
}

func (a app) installKey(id int64, target, secret string) (result, error) {
	return a.installTarget(id, target, "", secret)
}

func (a app) installTarget(id int64, target, model, secret string) (result, error) {
	return a.installWithCapabilities(id, target, model, secret, nil)
}
func (a app) installWithCapabilities(id int64, target, model, secret string, tools *bool) (result, error) {
	if !safeKey.MatchString(secret) || id <= 0 {
		return nil, protocol
	}
	if model != "" && !modelID.MatchString(model) {
		return nil, problem("invalid_arguments")
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, storage
	}
	path, err := a.targetPath(home, id, target)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	if model == "" && (target == "codex" || target == "opencode" || target == "workbuddy") {
		return nil, problem("model_required")
	}
	if target != "project" {
		if err = ensureDir(home, dir); err != nil {
			return nil, err
		}
	} else if st, e := os.Lstat(dir); e != nil || !trustedConfigPath(st) {
		return nil, configUnsafe
	}
	if target == "codex" {
		if err = checkCodexBase(dir); err != nil {
			return nil, err
		}
	}
	old, original, err := readConfig(path)
	if err != nil {
		return nil, err
	}
	out := result{"key_id": id, "target": target, "file": path, "state": "configured"}
	if model != "" {
		out["model"] = model
	}
	var data []byte
	token := a.clientToken(id, target, path)
	switch target {
	case "env":
		data = []byte("TOK_API_KEY=" + secret + "\n")
		if original != nil && !bytes.Equal(old, data) {
			return nil, configConflict
		}
	case "claude":
		data, err = claudeSettings(old, a.site, secret, model)
	case "project":
		data, err = projectSettings(old, a.site, model, secret)
	case "codex":
		data, out["launch"], err = codexSettings(old, a.site, model, token)
	case "opencode":
		if strings.ContainsAny(token, "{}\r\n") {
			return nil, configUnsafe
		}
		data, err = openCodeSettings(old, a.site, model, token)
	case "workbuddy":
		data, err = workBuddySettings(old, a.site, model, secret, tools)
		out["supports_tools"] = tools
	}
	if err != nil {
		return nil, err
	}
	changes := []change{}
	if target == "codex" || target == "opencode" {
		if e := ensureDir(home, filepath.Dir(token)); e != nil {
			return nil, e
		}
		prev, info, e := readConfig(token)
		if e != nil {
			return nil, e
		}
		if info != nil && !bytes.Equal(prev, []byte(secret)) {
			return nil, configConflict
		}
		if info == nil || !private(info) {
			changes = append(changes, change{token, info, prev, []byte(secret)})
		}
	} else {
		token = ""
	}
	if original == nil || !bytes.Equal(old, data) || !private(original) {
		changes = append(changes, change{path, original, old, data})
	}
	return a.applyChanges(out, token, changes)
}

// Walk only the selected user directory. Do not follow a symlink in any component.
func ensureDir(home, dir string) error {
	rel, err := filepath.Rel(home, dir)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return configUnsafe
	}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		home = filepath.Join(home, part)
		info, e := os.Lstat(home)
		if errors.Is(e, os.ErrNotExist) {
			if os.Mkdir(home, 0700) != nil {
				return storage
			}
			info, e = os.Lstat(home)
		}
		if e != nil || !info.IsDir() || !trustedConfigPath(info) {
			return configUnsafe
		}
	}
	return nil
}

func readConfig(path string) ([]byte, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || !trustedConfigPath(info) || info.Size() > 1<<20 {
		return nil, nil, configUnsafe
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, storage
	}
	return b, info, nil
}

func privateTemp(dir, pattern string, data []byte) (string, error) {
	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", storage
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if tmp.Close() != nil || err != nil {
		os.Remove(tmp.Name())
		return "", storage
	}
	return tmp.Name(), nil
}

func commitConfig(path string, original os.FileInfo, old, data []byte) error {
	tmp, err := privateTemp(filepath.Dir(path), ".tok-*", data)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if original == nil {
		if os.Link(tmp, path) != nil {
			return storage
		}
	} else {
		latest, current, e := readConfig(path)
		if e != nil || current == nil || !os.SameFile(original, current) || !bytes.Equal(latest, old) {
			return configConflict
		}
		if os.Rename(tmp, path) != nil {
			return storage
		}
	}
	return nil
}

// Refuse ambiguous settings instead of silently losing duplicate fields on merge.
func configObject(raw []byte) (map[string]json.RawMessage, error) {
	fields := make(map[string]json.RawMessage)
	if raw == nil {
		return fields, nil
	}
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return nil, configUnsafe
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if delim, err := dec.Token(); err != nil || delim != json.Delim('{') {
		return nil, configUnsafe
	}
	for dec.More() {
		token, err := dec.Token()
		name, ok := token.(string)
		if err != nil || !ok || fields[name] != nil {
			return nil, configUnsafe
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return nil, configUnsafe
		}
		fields[name] = value
	}
	return fields, nil
}

func claudeSettings(old []byte, site, secret, model string) ([]byte, error) {
	doc, err := configObject(old)
	if err != nil {
		return nil, err
	}
	env, err := configObject(doc["env"])
	if err != nil {
		return nil, err
	}
	if _, ok := env["ANTHROPIC_API_KEY"]; ok {
		return nil, configConflict
	}
	values := map[string]string{"ANTHROPIC_AUTH_TOKEN": secret, "ANTHROPIC_BASE_URL": site, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"}
	if model != "" {
		values["ANTHROPIC_MODEL"] = model
	}
	for name, value := range values {
		if raw, exists := env[name]; exists {
			if name == "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC" {
				continue
			}
			var current string
			if json.Unmarshal(raw, &current) != nil || current != value {
				return nil, configConflict
			}
		}
		env[name], _ = json.Marshal(value)
	}
	doc["env"], _ = json.Marshal(env)
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, configUnsafe
	}
	return append(b, '\n'), nil
}

func (a app) targetPath(home string, id int64, target string) (string, error) {
	var err error
	dir := filepath.Join(a.dir, "keys")
	file := strconv.FormatInt(id, 10) + ".env"
	switch target {
	case "env":
	case "project":
		dir, err = projectDir()
		file = ".env.local"
	case "claude":
		dir = filepath.Join(home, ".claude")
		file = "settings.json"
	case "codex":
		dir = filepath.Join(home, ".codex")
		file = "tok.config.toml"
		if v := os.Getenv("CODEX_HOME"); v != "" {
			dir = filepath.Clean(v)
		}
	case "workbuddy":
		dir = filepath.Join(home, ".workbuddy")
		file = "models.json"
	case "opencode":
		root := filepath.Join(home, ".config")
		if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
			root = filepath.Clean(v)
		}
		dir = filepath.Join(root, "opencode")
		file = "opencode.json"
		if _, e := os.Lstat(filepath.Join(dir, "opencode.jsonc")); e == nil {
			if _, e = os.Lstat(filepath.Join(dir, file)); !errors.Is(e, os.ErrNotExist) {
				return "", configConflict
			}
			file = "opencode.jsonc"
		}
	default:
		return "", problem("invalid_arguments")
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, file), nil
}
