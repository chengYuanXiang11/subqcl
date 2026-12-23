package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOfflineLauncher(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires cmd.exe interactive session")
	}
	const old = `[{"id":"keep","apiKey":"original-private"}]`
	a, path := targetFixture(t, "workbuddy", old)
	a.site = origin
	a.dir = stateDir(os.Getenv("HOME"), a.site)
	res, err := a.installTarget(55, "workbuddy", fixtureModel, testConfigKey)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(a.path(), []byte("invalid credentials"), 0600); err != nil {
		t.Fatal(err)
	}
	listing, e := a.run([]string{"backup", "list"})
	if e != nil {
		t.Fatal(e)
	}
	for _, out := range []result{listing, res} {
		b, _ := json.Marshal(out)
		if bytes.Contains(b, []byte(testConfigKey)) || bytes.Contains(b, []byte("original-private")) {
			t.Fatal("secret in report")
		}
	}
	script := res["restore_file"].(string)
	code, e := os.ReadFile(script)
	if e != nil || bytes.Contains(code, []byte(testConfigKey)) {
		t.Fatal("invalid script")
	}
	cmd := exec.Command(script)
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=/nonexistent"}
	output, e := cmd.CombinedOutput()
	if e != nil || !strings.Contains(string(output), "restored") {
		t.Fatalf("launcher: %v %s", e, output)
	}
	if string(readPrivateConfig(t, path)) != old {
		t.Fatal("old bytes not restored")
	}
	again, e := a.run([]string{"rollback", "--id", res["backup_id"].(string)})
	if e != nil || again["state"] != "already_restored" {
		t.Fatal(again, e)
	}
}
func TestRollbackSharedCredentialAndDrift(t *testing.T) {
	a, main := targetFixture(t, "codex", "# preserve\n")
	first, e := a.installTarget(55, "codex", fixtureModel, testConfigKey)
	if e != nil {
		t.Fatal(e)
	}
	second, e := a.installTarget(55, "opencode", fixtureModel, testConfigKey)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.run([]string{"rollback", "--target", "codex"}); e != problem("credential_in_use") {
		t.Fatal(e)
	}
	p := second["file"].(string)
	data := readPrivateConfig(t, p)
	if os.WriteFile(p, []byte("user-changed"), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, e = a.run([]string{"rollback"}); e != configConflict {
		t.Fatal(e)
	}
	if string(readPrivateConfig(t, p)) != "user-changed" {
		t.Fatal("clobbered user change")
	}
	if os.WriteFile(p, data, 0600) != nil {
		t.Fatal("fixture")
	}
	if _, e = a.run([]string{"rollback"}); e != nil {
		t.Fatal(e)
	}
	if _, e = a.run([]string{"rollback", "--target", "codex"}); e != nil {
		t.Fatal(e)
	}
	for _, f := range []string{first["file"].(string), p, tokenPath(a.dir, 55)} {
		if _, e := os.Stat(f); !os.IsNotExist(e) {
			t.Fatal("new file retained", f)
		}
	}
	if string(readPrivateConfig(t, main)) != "# preserve\n" {
		t.Fatal("main profile changed")
	}
}
func TestFailureUnwindsWrittenFile(t *testing.T) {
	a, _ := localConfig(t, "env")
	first, second := filepath.Join(a.dir, "first"), filepath.Join(a.dir, "second")
	if os.WriteFile(second, []byte("new"), 0600) != nil {
		t.Fatal("fixture")
	}
	_, err := a.applyChanges(result{"target": "env", "file": second}, "", []change{{path: first, after: []byte("temporary")}, {path: second, after: []byte("conflict")}})
	if err == nil {
		t.Fatal("expected conflict")
	}
	if _, e := os.Stat(first); !os.IsNotExist(e) {
		t.Fatal("partial first write")
	}
	if string(readPrivateConfig(t, second)) != "new" {
		t.Fatal("unexpected overwrite")
	}
}
func TestCorruptBackupBlocksRestore(t *testing.T) {
	a, path := targetFixture(t, "workbuddy", "[]")
	out, e := a.installTarget(55, "workbuddy", fixtureModel, testConfigKey)
	if e != nil {
		t.Fatal(e)
	}
	if os.WriteFile(out["backup"].(string), []byte("bad"), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, e = a.run([]string{"rollback"}); e != configUnsafe {
		t.Fatal(e)
	}
	if !bytes.Contains(readPrivateConfig(t, path), []byte(fixtureModel)) {
		t.Fatal("replaced current file")
	}
}
func TestGatewayPaths(t *testing.T) {
	a, path := targetFixture(t, "workbuddy", "[]")
	a.switchLookup = func() string { return "registered" }
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/device/actions/models":
			w.Write([]byte(`{"models":[{"id":"demo"}]}`))
		case "/api/v1/device/actions/model_capabilities":
			if r.Header.Get("Authorization") == "" {
				t.Error("authenticated endpoint required")
			}
			w.Write([]byte(`{"key_id":55,"model":"demo","group_id":18,"basis":"key_group","candidate_endpoints":["chat"]}`))
		default:
			t.Error("unexpected write or paid endpoint")
		}
	}))
	defer server.Close()
	a.client = server.Client()
	a.site = server.URL
	if err := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"ccswitch", "manual", "direct"} {
		in := `{"target":"workbuddy","mode":"` + mode + `","key_id":55,"model":"demo"}`
		res, e := a.run([]string{"gateway", "check", in})
		if e != nil || res["writes"] != false || mode != "manual" && res["model_check"] != "candidate" {
			t.Fatal(e, res)
		}
		if mode == "ccswitch" {
			link := res["url"].(string)
			if !strings.Contains(link, "/profile/devices#tok-import?app=workbuddy&group=18&key=55&model=demo") || strings.Contains(link, "apiKey") {
				t.Fatal("invalid link")
			}
		} else if mode == "direct" && res["file"] != path {
			t.Fatal("no change preview")
		}
	}
	if string(readPrivateConfig(t, path)) != "[]" {
		t.Fatal("check wrote config")
	}
	if os.WriteFile(path, []byte("{"), 0600) != nil {
		t.Fatal("fixture")
	}
	_, err := a.run([]string{"gateway", "connect", `{"target":"workbuddy","mode":"direct","key_id":55,"model":"demo"}`})
	if err != configUnsafe {
		t.Fatal("malformed target must stop before configure_module", err)
	}
}

func TestGatewayPreferenceDoesNotApply(t *testing.T) {
	a, path := targetFixture(t, "workbuddy", "[]")
	if _, e := a.run([]string{"gateway", "remember", "workbuddy", "ccswitch"}); e != nil {
		t.Fatal(e)
	}
	out, e := a.gatewayCheck(result{"target": "workbuddy"}, nil)
	if e != nil || out["saved_preference"] != "ccswitch" || out["state"] != "choose_method" {
		t.Fatal(out, e)
	}
	if _, e = a.run([]string{"gateway", "remember", "workbuddy", "clear"}); e != nil {
		t.Fatal(e)
	}
	if string(readPrivateConfig(t, path)) != "[]" {
		t.Fatal("preference changed settings")
	}
}
