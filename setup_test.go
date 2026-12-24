package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func setupFixture(t *testing.T, name string) (app, setupPaths) {
	t.Helper()
	a, _ := localConfig(t, "env")
	a.site = origin
	for _, k := range []string{"T3_ACP_MCP_NODE", "CODEX_HOME", "XDG_CONFIG_HOME", "SUBQCL_TEST_TLS"} {
		t.Setenv(k, "")
	}
	paths, e := clientPaths(os.Getenv("HOME"), name)
	if e != nil {
		t.Fatal(e)
	}
	return a, paths
}
func TestSetupNextActionWithExistingGrant(t *testing.T) {
	a, _ := setupFixture(t, "workbuddy")
	a.client = &http.Client{Transport: registryStub(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/device/status" {
			t.Fatalf("unexpected API call: %s", r.URL.Path)
		}
		body := `{"state":"active","id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","expires_at":4102445800,"balance":true,"usage":true}`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if err := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); err != nil {
		t.Fatal(err)
	}
	out, err := a.runUserCommand([]string{"setup", "--client", "workbuddy"}, false)
	if err != nil || out["next_action"] != "account_overview" || out["hint"] == nil {
		t.Fatal("missing overview handoff", err)
	}
	exe, _ := out["executable"].(string)
	if !filepath.IsAbs(exe) || !slices.Equal(out["fallback_argv"].([]string), []string{exe, "account", "overview"}) {
		t.Fatal("unusable fallback")
	}
}

func TestSetupMatrix(t *testing.T) {
	for _, client := range []string{"codex", "claude", "workbuddy", "opencode", "cursor", "gemini"} {
		t.Run(client, func(t *testing.T) {
			a, p := setupFixture(t, client)
			original := []byte(`{"theme":"unchanged","counter":9007199254740993,"mcpServers":{"other":{"command":"not-executed"}}}`)
			if client == "codex" {
				original = []byte("# preserve\nmodel='demo'\n[mcp_servers.other]\ncommand='not-executed'\n")
			}
			if e := os.MkdirAll(filepath.Dir(p.config), 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(p.config, original, 0600); e != nil {
				t.Fatal(e)
			}
			res, e := a.run([]string{"install", "--client", client})
			if e != nil || res["tools"] != publicToolCount() || res["session_tools"] != "unknown" || res["changed"] != true {
				t.Fatal(res, e)
			}
			if _, e := os.Lstat(a.path()); !os.IsNotExist(e) {
				t.Fatal("installation requested a login")
			}
			if !bytes.Equal(readPrivateConfig(t, p.skill), skillSource) {
				t.Fatal("skill mismatch")
			}
			var assets []string
			for _, dir := range []string{"references", "clients"} {
				files, err := skillAssets.ReadDir("skill/" + dir)
				if err != nil {
					t.Fatal(err)
				}
				for _, entry := range files {
					relative := dir + "/" + entry.Name()
					if !bytes.Contains(skillSource, []byte("("+relative+")")) {
						t.Fatal("missing skill link", relative)
					}
					asset := filepath.Join(filepath.Dir(p.skill), relative)
					expected, err := skillAssets.ReadFile("skill/" + relative)
					if err != nil || !bytes.Equal(expected, readPrivateConfig(t, asset)) {
						t.Fatal("bad reference", relative)
					}
					assets = append(assets, asset)
				}
			}
			if len(assets) != 16 {
				t.Fatal(len(assets))
			}
			data := readPrivateConfig(t, p.config)
			if !bytes.Contains(data, []byte("not-executed")) || !bytes.Contains(data, []byte("tok-local")) {
				t.Fatal("lost another service")
			}
			checked, e := a.run([]string{"mcp", "check", "--client", client})
			if e != nil || checked["tools"] != publicToolCount() {
				t.Fatal(e, checked)
			}
			again, e := a.run([]string{"install", "--client", client})
			if e != nil || again["changed"] != false {
				t.Fatal(e, again)
			}
			if _, e = a.run([]string{"rollback", "--id", res["backup_id"].(string)}); e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(readPrivateConfig(t, p.config), original) {
				t.Fatal("restore changed unrelated configuration")
			}
			for _, file := range assets {
				if _, err := os.Stat(file); !os.IsNotExist(err) {
					t.Fatal("reference left behind", file)
				}
			}
			if _, e = os.Stat(p.skill); !os.IsNotExist(e) {
				t.Fatal("new skill remained after rollback")
			}
		})
	}
}
func TestSkillCustomAndMCPConflict(t *testing.T) {
	a, p := setupFixture(t, "workbuddy")
	if e := os.MkdirAll(filepath.Dir(p.skill), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p.skill, []byte("custom"), 0600); e != nil {
		t.Fatal(e)
	}
	r, e := a.run([]string{"skills", "sync", "--client", "workbuddy"})
	if e != nil || r["skill"] != "custom_preserved" || string(readPrivateConfig(t, p.skill)) != "custom" {
		t.Fatal(e, r)
	}
	for _, body := range []string{`{"mcpServers":{"tok-local":{"command":"other"}}}`, `{"mcpServers":null}`, `{"mcpServers":{},"mcpServers":{}}`, "{"} {
		if e := os.WriteFile(p.config, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
		if _, err := a.run([]string{"mcp", "repair", "--client", "workbuddy"}); err == nil {
			t.Fatal("unsafe repair")
		}
		if string(readPrivateConfig(t, p.config)) != body {
			t.Fatal("overwrote foreign settings")
		}
	}
}
func TestSetupSafety(t *testing.T) {
	a, p := setupFixture(t, "codex")
	t.Setenv("T3_ACP_MCP_NODE", "host-owned")
	if _, err := a.run([]string{"install", "--client", "codex"}); err != problem("host_managed_mcp") {
		t.Fatal(err)
	}
	if _, e := os.Stat(p.config); !os.IsNotExist(e) {
		t.Fatal("rewrote managed config")
	}
	t.Setenv("T3_ACP_MCP_NODE", "")
	t.Setenv("CODEX_HOME", t.TempDir())
	if _, err := a.run([]string{"install", "--client", "codex"}); err != configUnsafe {
		t.Fatal(err)
	}
}
func TestCompareRelease(t *testing.T) {
	parts := strings.Split(packageVersion, ".")
	patch, err := strconv.Atoi(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	nextPatch := strings.Join(parts[:2], ".") + "." + strconv.Itoa(patch+1)
	for v, want := range map[string]int{"0.10.2": -1, packageVersion: 0, nextPatch: 1, "1.0.0": 1} {
		diff, err := compareRelease(v)
		if err != nil || diff*want <= 0 && !(diff == 0 && want == 0) {
			t.Fatal(v, diff, err)
		}
	}
	for _, v := range []string{"latest", "0.12.0-beta.0", "0.12.0+test", "00.1.0"} {
		if _, err := compareRelease(v); err == nil {
			t.Fatal("untrusted registry version", v)
		}
	}
}
func TestManagerMatrix(t *testing.T) {
	for _, name := range strings.Fields("claude claude-desktop codex grokbuild gemini agy opencode openclaw hermes pi mcode kimi dsh omp copilot workbuddy zcode") {
		a, _ := setupFixture(t, "workbuddy")
		out, e := a.run([]string{"gateway", "connect", `{"target":"` + name + `"}`})
		if e != nil || out["state"] != "choose_method" {
			t.Fatal(name, out, e)
		}
		b, _ := json.Marshal(out)
		if !bytes.Contains(b, []byte("ccswitch")) {
			t.Fatal(name)
		}
	}
}

func TestRollbackWhileHostEditsPreferences(t *testing.T) {
	a, p := setupFixture(t, "claude")
	installed, e := a.run([]string{"mcp", "install", "--client", "claude"})
	if e != nil {
		t.Fatal(e)
	}
	doc, e := configObject(readPrivateConfig(t, p.config))
	if e != nil {
		t.Fatal(e)
	}
	doc["afterLaunch"] = json.RawMessage("true")
	changed, _ := json.Marshal(doc)
	if e = os.WriteFile(p.config, changed, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = a.run([]string{"rollback", "--id", installed["backup_id"].(string)}); e != nil {
		t.Fatal(e)
	}
	raw := readPrivateConfig(t, p.config)
	if bytes.Contains(raw, []byte("tok-local")) || !bytes.Contains(raw, []byte("afterLaunch")) {
		t.Fatal("lost user preferences")
	}
}
