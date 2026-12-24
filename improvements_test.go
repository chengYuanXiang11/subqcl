package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkBuddyHelpReplay(t *testing.T) {
	a := app{dir: t.TempDir(), site: developmentSite}
	for _, cmd := range []string{"gateway connect", "gateway check", "gateway_verify", "gateway verify", "gateway status", "gateway probe", "gateway_rotate", "gateway_diagnose", "permissions", "backup list", "uninstall", "model offers", "models probe", "key create", "account overview", "switch-account", "preflight"} {
		out, e := a.run(strings.Fields(cmd + " --help"))
		if e != nil || len(out) == 0 {
			t.Fatalf("help %s: %v", cmd, e)
		}
	}
	h, e := a.run([]string{"gateway", "check", "--help"})
	if e != nil || len(h["flag_options"].(result)) != 5 {
		t.Fatal(h, e)
	}
	for _, cmd := range []string{"gateway check --target claude-code", "gateway_check --target claude"} {
		out, e := a.run(strings.Fields(cmd))
		if e != nil || out["target"] != "claude" {
			t.Fatal(cmd, e, out)
		}
	}
	for _, tc := range []struct {
		args string
		want bool
	}{{"--skip-probe", true}, {"--skip_probe true", true}, {"--skip-probe=false", false}, {"--skip-probe false", false}} {
		in, e := commands["gateway_check"].arguments(strings.Fields("--target workbuddy " + tc.args))
		if e != nil || in["skip_probe"] != tc.want {
			t.Fatal(tc, e)
		}
	}
	for _, tc := range []struct{ args, field string }{
		{"gateway check --target workbuddy --mode direct --model demo", "key_id"},
		{"gateway_check --target never-display", "target"},
		{"gateway_check --target workbuddy --skip-probe never-display", "skip_probe"},
		{"models offers --page never-display", "page"},
		{"billing --group-by key", "group_by"},
		{"models offers --fake never-display", "flag"},
	} {
		args := strings.Fields(tc.args)
		data := a.commandError(commandName(args), a.explainArguments(args))
		b, _ := json.Marshal(data)
		if data["field"] != tc.field || strings.Contains(string(b), "never-display") {
			t.Fatal(tc, string(b))
		}
	}
}

func TestIntentPermissionsAndOutput(t *testing.T) {
	a := app{site: developmentSite}
	st := result{"state": "authorized", "role": "user", "key_module": true, "paid_chat": false}
	if a.taskAccess("test_connection", st)["state"] != "ready" || a.taskAccess("regression", st)["state"] != "permission_required" || a.taskAccess("admin_write", st)["state"] != "admin_required" {
		t.Fatal("wrong task policy")
	}
	st["two_level"] = true
	st["role"] = "admin"
	st["admin_read"] = true
	if a.taskAccess("admin_read", st)["state"] != "ready" || a.taskAccess("admin_write", st)["next_action"] != "authorize_sensitive" {
		t.Fatal("unexpected grant")
	}
	d := result{"data": map[string]any{"items": []any{1}}, "expires_at": int64(1798100000), "test_state": "skipped", "target": "workbuddy", "backup_id": "test"}
	a.enrich(d, "key_configure")
	if d["returned_count"] != 1 || d["expires_at_local"] == nil || d["test_action"].(result)["tool"] != "gateway_probe" {
		t.Fatal(d)
	}
	args, fields, e := extractFields([]string{"admin_execute", "--fields", "returned_count"})
	if e != nil || len(args) != 1 {
		t.Fatal(args, e)
	}
	d["partial"] = true
	view := projectFields(d, fields)
	if view["data"] != nil || view["returned_count"] != 1 || view["partial"] != true {
		t.Fatal(view)
	}
}

func TestSavedAccountIsolation(t *testing.T) {
	a := app{dir: t.TempDir()}
	if err := os.Chmod(a.dir, 0700); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Unix() + 3600
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/device/code" {
			fmt.Fprintf(w, `{"device_code":%q,"verification_uri":%q,"user_code":"ABCD-EFGH-2345","expires_in":180,"interval":2}`, testToken("d"), a.site+"/devices")
			return
		}
		if r.URL.Path != "/api/v1/device/status" {
			t.Error(r.URL.Path)
			w.WriteHeader(400)
			return
		}
		id := 1
		if r.Header.Get("Authorization") == "Bearer "+testToken("b") {
			id = 2
		}
		fmt.Fprintf(w, `{"state":"active","balance":true,"assistant":true,"id":%q,"account_id":%d,"role":"user","expires_at":%d}`, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")[:32], id, expires)
	}))
	defer server.Close()
	a.site = server.URL
	a.client = server.Client()
	for _, x := range []struct {
		app app
		tok string
	}{{a, "a"}, {a.slot(2), "b"}} {
		if e := x.app.save(session{Access: testToken(x.tok), Refresh: testToken("r"), Until: expires - 10, Expires: expires}); e != nil {
			t.Fatal(e)
		}
	}
	for _, id := range []int{2, 1} {
		v, e := a.run([]string{"switch-account", "--account-id", fmt.Sprint(id)})
		if e != nil || v["account_id"] != int64(id) || v["previous_saved"] != true {
			t.Fatal(v, e)
		}
	}
	saved, err := a.run([]string{"accounts", "list"})
	if err != nil || saved["installation_id"] == nil || len(saved["saved"].([]result)) != 1 {
		t.Fatal("saved account discovery failed", err)
	}
	if _, e := a.run([]string{"accounts", "switch", "--account-id", "9"}); e != problem("account_not_saved") {
		t.Fatal(e)
	}
	next, e := a.run([]string{"switch-account", "--new"})
	if e != nil || next["state"] != "authorization_pending" || next["installation_id"] != saved["installation_id"] {
		t.Fatal(e, next)
	}
	repeated, e := a.run([]string{"switch-account", "--new"})
	if e != nil || repeated["user_code"] != next["user_code"] {
		t.Fatal(e)
	}
	if _, e = a.run([]string{"switch-account", "--account-id", "2"}); e != problem("device_busy") {
		t.Fatal(e)
	}
}

func TestManagedUninstall(t *testing.T) {
	for _, client := range []string{"workbuddy", "codex", "opencode", "claude", "gemini", "vscode", "openclaw"} {
		t.Run(client, func(t *testing.T) {
			a, p := setupFixture(t, client)
			if err := os.MkdirAll(filepath.Dir(p.config), 0700); err != nil {
				t.Fatal(err)
			}
			original := []byte(`{"unrelated":true}`)
			if client == "codex" {
				original = []byte("# unrelated\nmodel='demo'\n")
			}
			if err := os.WriteFile(p.config, original, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := a.run([]string{"install", "--client", client}); err != nil {
				t.Fatal(err)
			}
			args := []string{"uninstall", "--client", client, "--remove-skill"}
			v, err := a.run(args)
			if err != nil || v["remove_mcp"] != true || v["changed"] != false {
				t.Fatal(v, err)
			}
			if _, err = os.Stat(p.skill); err != nil {
				t.Fatal(err)
			}
			v, err = a.run(append(args, "--confirm"))
			if err != nil || v["changed"] != true {
				t.Fatal(v, err)
			}
			after, err := os.ReadFile(p.config)
			if err != nil || !strings.Contains(string(after), "unrelated") || strings.Contains(string(after), a.mcpName()) {
				t.Fatal("unrelated configuration modified", err)
			}
			if _, err = os.Lstat(p.skill); !os.IsNotExist(err) {
				t.Fatal("skill not detached")
			}
			if _, err = os.Stat(filepath.Join(v["skill_backup"].(string), "SKILL.md")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestArgumentAdviceAndSecretRedaction(t *testing.T) {
	a := app{site: developmentSite, dir: t.TempDir()}
	for _, tc := range []struct{ args, field, suggest string }{
		{"gateway_probed --help", "command", "gateway_probe"},
		{"models offers --key-idd never-display", "flag", "key_id"},
		{"gateway connect --target workbuddy --mode direct --model never-display", "key_id", ""},
		{"billing --kind breakdown --group-by key", "group_by", ""},
	} {
		args := strings.Fields(tc.args)
		r, err := a.runUserCommand(args, false)
		if err == nil {
			t.Fatalf("invalid command passed: %s", tc.field)
		}
		d := a.userError(commandName(args), r, err)
		b, _ := json.Marshal(d)
		if d["field"] != tc.field || tc.suggest != "" && d["did_you_mean"] != tc.suggest || strings.Contains(string(b), "never-display") {
			t.Fatal(tc.field, d["field"], d["did_you_mean"])
		}
	}
	if _, err := a.run([]string{"admin_catalog", "--help"}); err != problem("admin_required") {
		t.Fatal(err)
	}
}

func TestUninstallPreservesForeignServerAndCustomSkill(t *testing.T) {
	a, p := setupFixture(t, "workbuddy")
	if err := os.MkdirAll(filepath.Dir(p.config), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"mcpServers":{"tok-local":{"command":"other-bin"}}}`)
	if err := os.WriteFile(p.config, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.run([]string{"uninstall", "--client", "workbuddy", "--confirm"}); err != configConflict {
		t.Fatal(err)
	}
	if string(readPrivateConfig(t, p.config)) != string(original) {
		t.Fatal("unexpected write")
	}
	if err := os.MkdirAll(filepath.Dir(p.skill), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.skill, []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	if unchangedSkill(os.Getenv("HOME"), filepath.Dir(p.skill)) {
		t.Fatal("custom skill claimed")
	}
}

func TestExportWaitPreservesPollFailure(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body result
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("decode")
		}
		w.Header().Set("Content-Type", "application/json")
		if body["export_id"] == "job" && len(body) == 1 {
			w.WriteHeader(422)
			fmt.Fprint(w, `{"error":"billing_unavailable"}`)
			return
		}
		fmt.Fprint(w, `{"status":"running","export_id":"job"}`)
	}))
	defer server.Close()
	a := app{dir: t.TempDir(), client: server.Client(), site: server.URL}
	if e := os.Chmod(a.dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); e != nil {
		t.Fatal(e)
	}
	r, e := a.waitExport([]string{"billing_export", "--billing-type", "balance"}, time.Millisecond)
	if e != nil || r["partial"] != true || r["export_id"] != "job" || r["poll_error"] != problem("billing_unavailable") {
		t.Fatal(r, e)
	}
}
