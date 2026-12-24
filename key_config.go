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

const (
	configConflict = problem("config_conflict")
	configUnsafe   = problem("unsafe_config")
)

var safeKey = regexp.MustCompile("^[A-Za-z0-9_-]+$")

func (a app) useKey(op string, in result, s *session) (result, error) {
	id, _ := in["key_id"].(json.Number).Int64()
	target, _ := in["target"].(string)
	var prior *snapshot
	var cap modelCapability
	var model, verification string
	{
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
		ID        int64  `json:"id"`
		Key       string `json:"key"`
		Name      string `json:"key_name"`
		Operation string `json:"operation_id"`
		Group     int64  `json:"group_id"`
	}
	body := result{"key_id": id, "target": target, "model": model, "group_id": cap.Group}
	if e := a.call("configure_module", body, s, &reply); e != nil {
		return nil, e
	}
	if reply.ID != id || !safeKey.MatchString(reply.Key) || !idPattern.MatchString(reply.Operation) {
		return nil, protocol
	}
	if cap.Group > 0 && reply.Group != cap.Group {
		return nil, problem("configuration_changed")
	}
	if strings.Contains(reply.Name, reply.Key) {
		reply.Name = ""
	}
	reply.Name = safeLabel(reply.Name)
	a.keyName = reply.Name
	a.boundGroup = cap.Group
	var out result
	var err error
	if prior != nil {
		out, err = a.replaceCredential(*prior, id, reply.Key)
	} else {
		out, err = a.installWithCapabilities(id, target, model, reply.Key, cap.Tools)
	}
	if err == nil && directClient(target) && model != "" {
		out["runtime_verified"] = false
		out["billable_call_verified"] = false
		out["display_name"] = modelLabel(model, reply.Name)
		a.activation(target, model, out)
		next := a.cli() + " gateway diagnose " + target
		backup, _ := out["backup_id"].(string)
		if backup != "" {
			next += " " + backup
		}
		out["next"] = next
		check, checkErr := a.connection("connection_check", target, id, model, digest([]byte(reply.Key)), cap.Group, "", "", s)
		if checkErr != nil {
			check = a.commandError("connection_check", checkErr)
		}
		out["post_check"] = check
		switch {
		case out["changed"] != true || out["credential_changed"] == false:
			out["test_state"] = "unchanged"
		case check["state"] != "gateway_visible" || backup == "":
			out["test_state"] = "check_failed"
		case in["skip_probe"] == true:
			out["test_state"] = "skipped"
			out["test"] = result{"reason": "user_requested_no_probe"}
		default:
			// Bind the test to the newly verified entry. No guessed key, fallback or replay.
			verified, e := a.connectionFromSnapshot("gateway_probe", result{"target": target, "backup_id": backup, "operation_id": reply.Operation}, s)
			if e != nil {
				out["test_state"] = "unconfirmed"
				switch e {
				case problem("pricing_unavailable"), problem("probe_budget_exceeded"), problem("key_module_required"), problem("sensitive_access_required"), problem("configuration_changed"):
					out["test_state"] = "skipped"
				}
				detail := a.commandError("gateway_probe", e)
				if e == problem("sensitive_access_required") {
					detail["manage"] = a.sensitiveURL(s.grantID())
				}
				out["test"] = detail
			} else {
				out["test_state"] = verified["state"]
				out["test"] = verified
				out["billable_call_verified"] = verified["billable_call_verified"]
			}
		}
	}
	if err == nil && verification != "" {
		out["model_check"] = verification
		if cap.Group > 0 {
			out["group_id"] = cap.Group
			out["key_name"] = reply.Name
			out["group_name"] = cap.GroupName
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
	if model == "" && (isCodex(target) || target == "opencode" || target == "workbuddy") {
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
		if err = checkCodexBase(dir, a.site); err != nil {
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
	case "codex-desktop":
		data, err = desktopSettings(old, a.site, token, "")
	case "codex":
		data, out["launch"], err = codexSettings(old, a.site, model, token)
	case "opencode":
		if strings.ContainsAny(token, "{}\r\n") {
			return nil, configUnsafe
		}
		data, err = openCodeSettings(old, a.site, model, token)
	case "workbuddy":
		data, err = workBuddySettings(old, a.site, model, secret, tools, a.keyName)
		out["supports_tools"] = tools
	}
	if err != nil {
		return nil, err
	}
	changes := []change{}
	if isCodex(target) || target == "opencode" {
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
	case "codex", "codex-desktop":
		dir = filepath.Join(home, ".codex")
		file = "tok" + siteSuffix(a.site) + ".config.toml"
		if target == "codex-desktop" {
			file = "config.toml"
		}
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
