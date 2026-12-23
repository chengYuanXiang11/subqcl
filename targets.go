package main

import (
	"bytes"
	"encoding/json"
	"fmt"

	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

var modelID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_./:+@-]{0,255}$`)

func resolveTarget(target string) (string, error) {
	switch target {
	case "":
		return "env", nil
	case "env", "claude", "workbuddy", "opencode", "codex", "codex-desktop", "project":
		return target, nil
	case "auto":
		var matches []string
		for name, flag := range map[string]string{"codex": "CODEX_THREAD_ID", "claude": "CLAUDECODE", "opencode": "OPENCODE", "workbuddy": "WORKBUDDY"} {
			if os.Getenv(flag) != "" {
				matches = append(matches, name)
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		return "", problem("target_required")
	}
	return "", problem("invalid_arguments")
}

// Protocol selection uses the authenticated key's route, never the public catalog.
type modelCapability struct {
	KeyName   string   `json:"key_name"`
	GroupName string   `json:"group_name"`
	ID        int64    `json:"key_id"`
	Group     int64    `json:"group_id"`
	Model     string   `json:"model"`
	Endpoints []string `json:"candidate_endpoints"`
	Basis     string   `json:"basis"`
	Tools     *bool    `json:"supports_tools"`
}

func (a app) selectModel(id int64, target, model string, s *session, cap *modelCapability) (string, string, error) {
	endpoint := protocolFor(target)
	if model != "" && !modelID.MatchString(model) {
		return "", "", problem("invalid_arguments")
	}
	if model == "" || endpoint == "" {
		var available struct {
			Models []struct {
				ID string `json:"id"`
			} `json:"models"`
		}
		if err := a.call("models", result{"key_id": id}, s, &available); err != nil {
			return "", "", err
		}
		if len(available.Models) == 0 {
			return "", "", problem("model_unavailable")
		}
		if model == "" && endpoint == "" {
			return "", "visible", nil
		}
		if model == "" {
			if len(available.Models) != 1 {
				return "", "", problem("model_required")
			}
			model = available.Models[0].ID
		}
		if !modelID.MatchString(model) {
			return "", "", protocol
		}
		if endpoint == "" {
			for _, m := range available.Models {
				if m.ID == model {
					return model, "visible", nil
				}
			}
			return "", "", problem("model_unavailable")
		}
	}
	if err := a.call("model_capabilities", result{"key_id": id, "model": model}, s, cap); err != nil {
		return "", "", err
	}
	if cap.ID != id || cap.Group <= 0 || cap.Model != model {
		return "", "", protocol
	}
	if cap.Basis == "non_text" {
		return "", "", problem("protocol_mismatch")
	}
	if len(cap.Endpoints) == 0 || cap.Basis != "key_group" && cap.Basis != "group_routes" {
		return "", "", problem("protocol_unverified")
	}
	if !slices.Contains(cap.Endpoints, endpoint) {
		return "", "", problem("protocol_mismatch")
	}
	return model, "candidate", nil
}

func codexSettings(old []byte, site, model, token string) ([]byte, string, error) {
	cfg := map[string]any{}
	if !utf8.Valid(old) || toml.Unmarshal(old, &cfg) != nil {
		return nil, "", configUnsafe
	}
	provider, err := codexProvider(site, token)
	if err != nil {
		return nil, "", err
	}
	id := "tok" + siteSuffix(site)
	desired := map[string]any{"model_provider": id, "model": model, "model_providers": result{id: provider}}
	launch := "codex --profile " + id
	if old != nil {
		if !sameJSON(cfg, desired) {
			return nil, "", configConflict
		}
		return old, launch, nil
	}
	data, err := toml.Marshal(desired)
	if err != nil {
		return nil, "", configUnsafe
	}
	return data, launch, nil
}

// Codex 0.134+ overlays tok.config.toml. A same-name legacy profile
// blocks startup, and merged provider options could change authentication.
func checkCodexBase(dir, site string) error {
	raw, _, e := readConfig(filepath.Join(dir, "config.toml"))
	if e != nil {
		return e
	}
	var cfg struct {
		Profile   string
		Profiles  map[string]any
		Providers map[string]any `toml:"model_providers"`
	}
	if !utf8.Valid(raw) || toml.Unmarshal(raw, &cfg) != nil {
		return configUnsafe
	}
	id := "tok" + siteSuffix(site)
	if cfg.Profile == id || cfg.Profiles[id] != nil || cfg.Providers[id] != nil {
		return configConflict
	}
	return nil
}

func sameJSON(a, b any) bool {
	x, err := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err == nil && err2 == nil && bytes.Equal(x, y)
}

var credentialLabel = regexp.MustCompile("(?i)(^|[^a-z0-9])sk-|sk-[a-z0-9_-]{20,}")

func safeLabel(name string) string {
	if credentialLabel.MatchString(name) {
		return ""
	}
	return strings.Join(strings.Fields(name), " ")
}

func modelLabel(model, name string) string {
	name = safeLabel(name)
	if name == "" {
		return model
	}
	return model + " · " + name
}
func workBuddySettings(old []byte, site, model, secret string, tools *bool, keyName string) ([]byte, error) {
	rows := []json.RawMessage{}
	if old != nil && (!utf8.Valid(old) || json.Unmarshal(old, &rows) != nil || rows == nil) {
		return nil, configUnsafe
	}
	matched := false
	for _, row := range rows {
		fields, e := configObject(row)
		if e != nil {
			return nil, e
		}
		var id string
		if json.Unmarshal(fields["id"], &id) != nil || id == "" {
			return nil, configUnsafe
		}
		if id != model {
			continue
		}
		if matched {
			return nil, configConflict
		}
		matched = true
		if raw, found := fields["useCustomProtocol"]; found && string(raw) != "false" {
			return nil, configConflict
		}
		if raw, found := fields["supportsToolCall"]; found {
			var existing *bool
			if json.Unmarshal(raw, &existing) != nil || existing == nil {
				return nil, configUnsafe
			}
			if tools != nil && *existing != *tools {
				return nil, configConflict
			}
		}
		for k, want := range map[string]string{"vendor": "Custom", "url": site + "/v1/chat/completions", "apiKey": secret} {
			var got string
			if json.Unmarshal(fields[k], &got) != nil || got == "" || (k != "apiKey" || secret != "") && got != want {
				return nil, configConflict
			}
		}
	}
	if matched {
		return old, nil
	}
	entry := result{"id": model, "name": modelLabel(model, keyName), "vendor": "Custom", "url": site + "/v1/chat/completions", "apiKey": secret, "useCustomProtocol": false}
	if tools != nil {
		entry["supportsToolCall"] = *tools
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return nil, configUnsafe
	}
	return formattedJSON(append(rows, b))
}

func formattedJSON(v any) ([]byte, error) {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return nil, configUnsafe
	}
	return append(b, '\n'), nil
}

func openCodeSettings(old []byte, site, model, token string) ([]byte, error) {
	doc, err := configObject(old)
	if err != nil {
		return nil, err
	}
	name := "providers"
	cfg := result{"package": "@opencode/ai/providers/openai-compatible", "settings": result{"baseURL": site + "/v1", "apiKey": "{file:" + filepath.ToSlash(token) + "}"}, "models": result{model: result{"modelID": model}}}
	if doc["provider"] != nil && doc[name] != nil {
		return nil, configConflict
	}
	if doc[name] == nil {
		name = "provider"
		cfg = result{"npm": "@ai-sdk/openai-compatible", "name": providerLabel(site), "options": cfg["settings"], "models": result{model: result{"name": model}}}
	}
	providers, err := configObject(doc[name])
	if err != nil {
		return nil, err
	}
	if v, exists := providers["tok"+siteSuffix(site)]; exists {
		var previous result
		if json.Unmarshal(v, &previous) != nil || !sameJSON(previous, cfg) {
			return nil, configConflict
		}
		return old, nil
	}
	providers["tok"+siteSuffix(site)], _ = json.Marshal(cfg)
	doc[name], _ = json.Marshal(providers)
	if doc["model"] == nil {
		doc["model"], _ = json.Marshal("tok" + siteSuffix(site) + "/" + model)
	}
	return formattedJSON(doc)
}

func projectDir() (string, error) {
	dir, e := os.Getwd()
	if e != nil {
		return "", configUnsafe
	}
	// The target is fixed to the current project, never a supplied path.
	cmd := exec.Command("git", "--no-optional-locks", "-c", "core.fsmonitor=false", "check-ignore", "-q", "--", ".env.local")
	cmd.Dir = dir
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	if cmd.Run() != nil {
		return "", problem("project_not_private")
	}
	return dir, nil
}

func projectSettings(old []byte, site, model, secret string) ([]byte, error) {
	if !utf8.Valid(old) || bytes.IndexByte(old, 0) >= 0 {
		return nil, configUnsafe
	}
	values := []string{"TOK_API_KEY=" + secret, "TOK_BASE_URL=" + site + "/v1"}
	if model != "" {
		values = append(values, "TOK_MODEL="+model)
	}
	data := old
	sep := "\n"
	if bytes.Contains(old, []byte("\r\n")) {
		sep = "\r\n"
	}
	for _, kv := range values {
		name, _, _ := strings.Cut(kv, "=")
		found := false
		for _, line := range strings.Split(string(old), "\n") {
			line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
			k, _, _ := strings.Cut(line, "=")
			if strings.TrimSpace(k) != name {
				continue
			}
			if found || line != kv {
				return nil, configConflict
			}
			found = true
		}
		if !found {
			if len(data) > 0 && data[len(data)-1] != '\n' {
				data = append(data, sep...)
			}
			data = append(data, kv+sep...)
		}
	}
	return data, nil
}

func tokenPath(dir string, id int64) string {
	return filepath.Join(dir, "keys", fmt.Sprintf("%d.token", id))
}
