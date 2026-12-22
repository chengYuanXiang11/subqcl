package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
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
	case "env", "claude", "workbuddy", "opencode", "codex", "project":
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

// Verify key visibility before requesting a secret. Public endpoint hints rule
// out known mismatches; an absent hint is not evidence of a working model.
func (a app) selectModel(id int64, target, model string, s *session) (string, string, error) {
	endpoint := "chat"
	switch target {
	case "codex":
		endpoint = "responses"
	case "claude":
		endpoint = "messages"
	case "env", "project":
		endpoint = ""
	}

	if model != "" && !modelID.MatchString(model) {
		return "", "", problem("invalid_arguments")
	}
	type listed struct {
		ID string `json:"id"`
	}
	var available struct {
		Models []listed `json:"models"`
	}
	if e := a.call("models", result{"key_id": id}, s, &available); e != nil {
		return "", "", e
	}
	if model == "" && (endpoint == "" || target == "claude") {
		if len(available.Models) == 0 {
			return "", "", problem("model_unavailable")
		}
		return "", "visible", nil
	}
	if model == "" {
		if len(available.Models) != 1 {
			return "", "", problem("model_required")
		}
		model = available.Models[0].ID
	}
	if !modelID.MatchString(model) || !slices.ContainsFunc(available.Models, func(m listed) bool { return m.ID == model }) {
		return "", "", problem("model_unavailable")
	}
	if endpoint == "" {
		return model, "visible", nil
	}
	var doc struct {
		Models []struct {
			ID     string `json:"id"`
			Routes []struct {
				Platform  string   `json:"platform"`
				Endpoints []string `json:"candidate_endpoints"`
			} `json:"routes"`
		} `json:"models"`
	}
	req, err := http.NewRequest("GET", a.site+"/docs/ai.json", nil)
	if err != nil {
		return "", "", protocol
	}
	if a.send(req, &doc) == nil {
		for _, m := range doc.Models {
			if m.ID != model {
				continue
			}
			for _, route := range m.Routes {
				if target == "gemini" && route.Platform != "gemini" && route.Platform != "antigravity" {
					continue
				}
				if slices.Contains(route.Endpoints, endpoint) {
					return model, "candidate", nil
				}
			}
			if len(m.Routes) > 0 {
				return "", "", problem("protocol_mismatch")
			}
		}
	}
	return model, "unverified", nil
}

func codexSettings(old []byte, site, model, token string) ([]byte, string, error) {
	cfg := map[string]any{}
	if !utf8.Valid(old) || toml.Unmarshal(old, &cfg) != nil {
		return nil, "", configUnsafe
	}
	command, args, err := tokenReader(token)
	if err != nil {
		return nil, "", err
	}
	provider := result{"name": "TOK", "base_url": site + "/v1", "wire_api": "responses", "auth": result{"command": command, "args": args}}
	desired := map[string]any{"model_provider": "tok", "model": model, "model_providers": result{"tok": provider}}
	const launch = "codex --profile tok"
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
func checkCodexBase(dir string) error {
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
	if cfg.Profile == "tok" || cfg.Profiles["tok"] != nil || cfg.Providers["tok"] != nil {
		return configConflict
	}
	return nil
}

func sameJSON(a, b any) bool {
	x, err := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err == nil && err2 == nil && bytes.Equal(x, y)
}

func workBuddySettings(old []byte, site, model, secret string) ([]byte, error) {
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
		for k, want := range map[string]string{"vendor": "Custom", "url": site + "/v1/chat/completions", "apiKey": secret} {
			var got string
			if json.Unmarshal(fields[k], &got) != nil || got != want {
				return nil, configConflict
			}
		}
	}
	if matched {
		return old, nil
	}
	b, err := json.Marshal(result{"id": model, "name": "TOK · " + model, "vendor": "Custom", "url": site + "/v1/chat/completions", "apiKey": secret, "supportsToolCall": true, "useCustomProtocol": false})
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
		cfg = result{"npm": "@ai-sdk/openai-compatible", "name": "TOK", "options": cfg["settings"], "models": result{model: result{"name": model}}}
	}
	providers, err := configObject(doc[name])
	if err != nil {
		return nil, err
	}
	if v, exists := providers["tok"]; exists {
		var previous result
		if json.Unmarshal(v, &previous) != nil || !sameJSON(previous, cfg) {
			return nil, configConflict
		}
		return old, nil
	}
	providers["tok"], _ = json.Marshal(cfg)
	doc[name], _ = json.Marshal(providers)
	if doc["model"] == nil {
		doc["model"], _ = json.Marshal("tok/" + model)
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
