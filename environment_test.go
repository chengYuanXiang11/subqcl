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

func TestEnvironmentBoundary(t *testing.T) {
	t.Setenv("SUBQCL_ENV", "dev")
	t.Setenv("SUBQCL_BASE_URL", "https://untrusted.invalid")
	for _, args := range [][]string{{"--env"}, {"--env", ""}, {"--env", "DEV"}, {"--env", "https://untrusted.invalid"}, {"--env", "pre", "--env", "dev", "status"}, {"status", "--env", "dev"}, {"--env=dev", "status"}} {
		if _, _, e := selectSite(args); e == nil {
			t.Fatal(args)
		}
	}
	home := t.TempDir()
	dirs := map[string]bool{}
	for env, want := range map[string]string{"dev": developmentSite, "pre": previewSite, "prod": productionSite} {
		site, args, e := selectSite([]string{"--env", env, "status"})
		if e != nil || site != want || len(args) != 1 || args[0] != "status" {
			t.Fatal(env, site, args, e)
		}
		a := app{site: site, dir: stateDir(home, site)}
		if dirs[a.dir] {
			t.Fatal("shared state")
		}
		dirs[a.dir] = true
		if site != productionSite && !strings.Contains(a.cli(), "--env "+env) {
			t.Fatal(a.cli())
		}
		if a.commandError("keys", problem("key_module_required"))["manage"] != want+"/profile/devices" {
			t.Fatal(site)
		}
		if got, _, err := selectSite([]string{"status"}); err != nil || got != "https://tok.my" {
			t.Fatal("sticky environment", got)
		}
	}
}
func TestScopedMCP(t *testing.T) {
	for _, client := range []string{"codex-desktop", "opencode", "openclaw", "vscode", "claude-desktop", "windsurf", "codebuddy-cli", "qoder-cli"} {
		t.Run(client, func(t *testing.T) {
			_, paths := setupFixture(t, client)
			var data []byte
			for _, site := range []string{productionSite, developmentSite, previewSite} {
				a := app{site: site, dir: stateDir(os.Getenv("HOME"), site)}
				out, e := a.run([]string{"install", "--client", client})
				if e != nil || out["server_name"] != a.mcpName() || out["mcp"] != "handshake_and_read_verified" {
					t.Fatal(site, e, out)
				}
				if check, err := a.run([]string{"mcp", "check", "--client", client}); err != nil || check["tools"] != publicToolCount() {
					t.Fatal(err, check)
				}
				prior := data
				data = readPrivateConfig(t, paths.config)
				if !bytes.Contains(data, []byte(a.mcpName())) || (site != productionSite && !bytes.Contains(data, []byte("--env"))) {
					t.Fatal("wrong server")
				}
				if site == previewSite {
					if _, e := a.run([]string{"rollback", "--id", out["backup_id"].(string)}); e != nil || !bytes.Equal(readPrivateConfig(t, paths.config), prior) {
						t.Fatal("rollback leaked", e)
					}
				}
			}
		})
	}
}
func TestDesktopProviderPreservesDefaults(t *testing.T) {
	original := []byte("# keep\nmodel_provider='user'\nmodel='mine'\n[model_providers.user]\nname='Existing'\n")
	data := original
	for _, site := range []string{productionSite, developmentSite, previewSite} {
		token := filepath.Join(t.TempDir(), "token")
		next, e := desktopSettings(data, site, token, "")
		if e != nil || !bytes.HasPrefix(next, data) {
			t.Fatal(e)
		}
		if b, e := desktopSettings(next, site, token, ""); e != nil || !bytes.Equal(next, b) {
			t.Fatal("not idempotent", e)
		}
		if _, e := desktopSettings(next, site, token+"other", ""); e != configConflict {
			t.Fatal("existing provider replaced")
		}
		data = next
	}
	var cfg struct {
		Provider  string `toml:"model_provider"`
		Model     string
		Providers map[string]any `toml:"model_providers"`
	}
	if toml.Unmarshal(data, &cfg) != nil || cfg.Provider != "user" || cfg.Model != "mine" || len(cfg.Providers) != 4 {
		t.Fatal("defaults changed")
	}
}
func TestGuidedClientsDoNotWrite(t *testing.T) {
	a, _ := setupFixture(t, "codex")
	a.site = previewSite
	for _, client := range guidedClients {
		out, e := a.run([]string{"setup", "--client", client})
		b, _ := json.Marshal(out)
		if e != nil || out["state"] != "manual_setup_required" || out["writes"] != false || !bytes.Contains(b, []byte("tok-local-pre")) {
			t.Fatal(client, out, e)
		}
	}
}

func TestScopedAuthorizationAndRecovery(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	seen := map[string]bool{}
	for _, site := range []string{developmentSite, previewSite, productionSite} {
		a := app{site: site, dir: stateDir(home, site)}
		status, e := a.run([]string{"status"})
		if e != nil || status["state"] != "not_authorized" {
			t.Fatal("unexpected grant", e)
		}
		if e := a.save(session{Access: testToken("a"), Refresh: testToken("b"), Expires: 4102444800}); e != nil {
			t.Fatal(e)
		}
		profile, e := a.targetPath(home, 1, "codex")
		if e != nil || seen[profile] {
			t.Fatal("shared CLI profile", profile, e)
		}
		seen[profile] = true
		out, e := a.installTarget(1, "codex", fixtureModel, testConfigKey)
		if e != nil {
			t.Fatal(e)
		}
		if !strings.HasPrefix(out["rollback"].(string), a.cli()+" rollback ") {
			t.Fatal("unscoped rollback")
		}
		raw, err := os.ReadFile(out["restore_file"].(string))
		if err != nil {
			t.Fatal(err)
		}
		script := string(raw)
		if !strings.Contains(script, strings.Join(a.scopedArgs("rollback"), " ")+" --id ") {
			t.Fatal("wrong launcher scope")
		}
		if !strings.Contains(string(readPrivateConfig(t, profile)), site+"/v1") {
			t.Fatal("wrong base URL")
		}
	}
	for _, site := range []string{developmentSite, previewSite, productionSite} {
		a := app{site: site, dir: stateDir(home, site)}
		if grant, e := a.load(); e != nil || grant.Site != site {
			t.Fatal("session not isolated", e)
		}
		other := a
		if site == productionSite {
			other.site = previewSite
		} else {
			other.site = productionSite
		}
		if _, e := other.load(); e == nil {
			t.Fatal("cross-site grant accepted")
		}
	}
}
