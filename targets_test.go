package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

const fixtureModel = "gpt-5.4"

func targetFixture(t *testing.T, target, original string) (app, string) {
	t.Helper()
	a, _ := localConfig(t, "env")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	rel := map[string]string{
		"codex":     ".codex/config.toml",
		"workbuddy": ".workbuddy/models.json",
		"opencode":  ".config/opencode/opencode.json",
	}[target]
	path := filepath.Join(os.Getenv("HOME"), rel)
	if original != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return a, path
}

func configureTwice(t *testing.T, a app, target, path string) []byte {
	t.Helper()
	original, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var first []byte
	for i := range 2 {
		out, err := a.installTarget(55, target, fixtureModel, testConfigKey)
		if err != nil {
			t.Fatal(err)
		}
		reply, err := json.Marshal(out)
		if err != nil || out["target"] != target || out["file"] != path || out["model"] != fixtureModel || bytes.Contains(reply, []byte(testConfigKey)) {
			t.Fatal("invalid result or credential exposed")
		}
		if target == "codex" && out["launch"] != "codex --profile tok" {
			t.Fatal("missing Codex profile launch command")
		}
		if i == 0 && original != nil {
			backup, _ := out["backup"].(string)
			if filepath.Dir(backup) != filepath.Join(a.dir, "backups") || !bytes.Equal(readPrivateConfig(t, backup), original) {
				t.Fatal("missing or incomplete private backup")
			}
		} else if out["backup"] != nil {
			t.Fatal("unexpected backup for a new or unchanged configuration")
		}
		raw := readPrivateConfig(t, path)
		if target != "workbuddy" && bytes.Contains(raw, []byte(testConfigKey)) {
			t.Fatal("expected a credential reference")
		}
		if first != nil && !bytes.Equal(first, raw) {
			t.Fatal("configuration changed on second install")
		}
		first = raw
	}
	return first
}

func targetCredentialPath(t *testing.T, a app) string {
	t.Helper()
	path := filepath.Join(a.dir, "keys", "55.token")
	if string(readPrivateConfig(t, path)) != testConfigKey {
		t.Fatal("expected a private credential file under the temporary subqcl directory")
	}
	return path
}

func codexProfilePath(main string) string {
	return filepath.Join(filepath.Dir(main), "tok.config.toml")
}

func TestTargetCodex(t *testing.T) {
	const original = `# keep my choice
model_provider = "other"
model = "my-model"
[model_providers]
[model_providers.other]
name = "Existing" # keep this comment
base_url = "https://other.invalid/v1"
[profiles]
[profiles.custom]
model = "my-model"
`
	a, main := targetFixture(t, "codex", original)
	raw := configureTwice(t, a, "codex", codexProfilePath(main))
	if string(readPrivateConfig(t, main)) != original {
		t.Fatal("main Codex configuration changed")
	}
	var cfg struct {
		Provider  string `toml:"model_provider"`
		Model     string
		Profiles  map[string]any
		Providers map[string]struct {
			BaseURL string `toml:"base_url"`
			WireAPI string `toml:"wire_api"`
			Auth    struct {
				Command string
				Args    []string
			}
		} `toml:"model_providers"`
	}
	if err := toml.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != "tok" || cfg.Model != fixtureModel || cfg.Profiles != nil || len(cfg.Providers) != 1 {
		t.Fatal("invalid standalone Codex profile")
	}
	tok := cfg.Providers["tok"]
	if tok.BaseURL != a.site+"/v1" || tok.WireAPI != "responses" || tok.Auth.Command == "" || len(tok.Auth.Args) == 0 {
		t.Fatal("invalid Codex provider")
	}
	token := targetCredentialPath(t, a)
	if os.PathSeparator == '/' {
		if tok.Auth.Command != "/bin/cat" || len(tok.Auth.Args) != 1 || tok.Auth.Args[0] != token {
			t.Fatal("unexpected Codex credential command")
		}
	} else if !strings.Contains(strings.Join(tok.Auth.Args, " "), strings.ReplaceAll(token, "'", "''")) {
		t.Fatal("missing Codex credential path")
	}
}

func TestTargetCodexDefaults(t *testing.T) {
	a, main := targetFixture(t, "codex", "")
	raw := configureTwice(t, a, "codex", codexProfilePath(main))
	if _, err := os.Lstat(main); !os.IsNotExist(err) {
		t.Fatal("unexpected default Codex configuration")
	}
	var cfg map[string]any
	if toml.Unmarshal(raw, &cfg) != nil || cfg["model_provider"] != "tok" || cfg["model"] != fixtureModel {
		t.Fatal("new Codex configuration did not select the requested model")
	}
}

func TestTargetCodexExistingProfile(t *testing.T) {
	a, main := targetFixture(t, "codex", "# unrelated settings\n")
	path := codexProfilePath(main)
	const original = "model = 'other-model'\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := a.installTarget(55, "codex", fixtureModel, testConfigKey); err != configConflict || out != nil {
		t.Fatalf("expected a profile conflict, got %v", err)
	}
	if string(readPrivateConfig(t, path)) != original {
		t.Fatal("existing standalone profile was overwritten")
	}
}

func TestTargetWorkBuddy(t *testing.T) {
	a, path := targetFixture(t, "workbuddy", `[{"id":"other","apiKey":"keep","counter":9007199254740993}]`)
	raw := configureTwice(t, a, "workbuddy", path)
	var models []struct {
		ID, Vendor, URL, APIKey string
		Counter                 int64
	}
	if json.Unmarshal(raw, &models) != nil || len(models) != 2 {
		t.Fatal("expected the native models array")
	}
	if models[0].ID != "other" || models[0].APIKey != "keep" || models[0].Counter != 9007199254740993 {
		t.Fatal("existing model was modified")
	}
	if m := models[1]; m.ID != fixtureModel || m.Vendor != "Custom" || m.URL != a.site+"/v1/chat/completions" || m.APIKey != testConfigKey {
		t.Fatal("invalid WorkBuddy model")
	}
}

func TestTargetOpenCode(t *testing.T) {
	for _, tc := range []struct{ name, providers, options, original string }{
		{"new", "provider", "options", ""},
		{"current", "providers", "settings", `{"model":"other/a","providers":{"other":{"counter":9007199254740993}}}`},
		{"legacy", "provider", "options", `{"model":"other/a","provider":{"other":{"counter":9007199254740993}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, path := targetFixture(t, "opencode", tc.original)
			raw := configureTwice(t, a, "opencode", path)
			var doc, providers, tok map[string]json.RawMessage
			var settings map[string]string
			if json.Unmarshal(raw, &doc) != nil || json.Unmarshal(doc[tc.providers], &providers) != nil ||
				json.Unmarshal(providers["tok"], &tok) != nil || json.Unmarshal(tok[tc.options], &settings) != nil ||
				settings["baseURL"] != a.site+"/v1" {
				t.Fatal("invalid OpenCode provider")
			}
			token := targetCredentialPath(t, a)
			if settings["apiKey"] != "{file:"+filepath.ToSlash(token)+"}" {
				t.Fatal("invalid OpenCode credential reference")
			}
			var models map[string]json.RawMessage
			if json.Unmarshal(tok["models"], &models) != nil || models[fixtureModel] == nil {
				t.Fatal("missing OpenCode model")
			}
			if tc.original == "" && string(doc["model"]) != `"tok/`+fixtureModel+`"` {
				t.Fatal("new configuration did not select the requested model")
			}
			if tc.original != "" && (string(doc["model"]) != `"other/a"` || !bytes.Contains(providers["other"], []byte("9007199254740993"))) {
				t.Fatal("lost existing OpenCode settings")
			}
		})
	}
}

func TestTargetRefusesOverwrite(t *testing.T) {
	for _, tc := range []struct {
		name, target, original string
		want                   problem
	}{
		{"codex-provider", "codex", "[model_providers.tok]\nname = 'Other'", configConflict},
		{"codex-broken", "codex", `[model_providers`, configUnsafe},
		{"codex-profile", "codex", "[profiles.tok]\nmodel = 'other'", configConflict},
		{"codex-selected", "codex", "profile = 'tok'", configConflict},
		{"workbuddy-model", "workbuddy", `[{"id":"gpt-5.4","apiKey":"old"}]`, configConflict},
		{"workbuddy-duplicate", "workbuddy", `[
			{"id":"gpt-5.4","vendor":"Custom","url":"https://127.0.0.1:8443/v1/chat/completions","apiKey":"` + testConfigKey + `"},
			{"id":"gpt-5.4","apiKey":"old"}
		]`, configConflict},
		{"workbuddy-object", "workbuddy", `{"models":[]}`, configUnsafe},
		{"opencode-provider", "opencode", `{"providers":{"tok":{"settings":{"baseURL":"https://other.invalid"}}}}`, configConflict},
		{"opencode-legacy", "opencode", `{"provider":{"tok":{"options":{"apiKey":"old"}}}}`, configConflict},
		{"opencode-duplicate", "opencode", `{"providers":{"other":{},"other":{}}}`, configUnsafe},
		{"opencode-mixed", "opencode", `{"providers":{},"provider":{}}`, configConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, path := targetFixture(t, tc.target, tc.original)
			if out, err := a.installTarget(55, tc.target, fixtureModel, testConfigKey); err != tc.want || out != nil {
				t.Fatalf("expected %v and no result, got %v", tc.want, err)
			}
			if string(readPrivateConfig(t, path)) != tc.original {
				t.Fatal("existing config changed after failure")
			}
			if tc.target == "codex" {
				if _, err := os.Lstat(codexProfilePath(path)); !os.IsNotExist(err) {
					t.Fatal("unexpected profile created after conflict in main Codex configuration")
				}
			}
			if _, err := os.Lstat(filepath.Join(a.dir, "keys", "55.token")); !os.IsNotExist(err) {
				t.Fatal("credential file left behind after failure")
			}
		})
	}
}

func TestTargetPreservesCredential(t *testing.T) {
	for _, target := range []string{"codex", "opencode", "workbuddy"} {
		t.Run(target, func(t *testing.T) {
			a, path := targetFixture(t, target, "")
			if target == "codex" {
				path = codexProfilePath(path)
			}
			before := configureTwice(t, a, target, path)
			if out, err := a.installTarget(55, target, fixtureModel, "another-fixture-key"); err != configConflict || out != nil {
				t.Fatalf("expected credential conflict and no result, got %v", err)
			}
			if !bytes.Equal(readPrivateConfig(t, path), before) {
				t.Fatal("configuration changed after credential conflict")
			}
			if target != "workbuddy" {
				targetCredentialPath(t, a)
			}
		})
	}
}
