package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStandalone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("QA_DEV_TOKEN", "must-never-be-used")
	var calls int
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Authorization"), "must-never") {
			t.Error("reused SubQA credentials")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/device/code":
			fmt.Fprintf(w, `{"device_code":"%s","user_code":"ABCD-EFGH-2345","verification_uri":"%s/devices","interval":1,"expires_in":120}`, testToken("d"), server.URL)
		case "/api/v1/device/token":
			calls++
			if calls == 1 && r.FormValue("device_code") != testToken("d") {
				t.Error("bad device")
			}
			if calls == 2 && r.FormValue("refresh_token") != testToken("r") {
				t.Error("bad refresh")
			}
			fmt.Fprintf(w, `{"access_token":"%s","refresh_token":"%s","access_expires_at":4102444800,"expires_at":4102445800}`, testToken("a"), testToken("r"))
		case "/api/v1/device/status":
			fmt.Fprint(w, `{"state":"active","id":"0123456789abcdef0123456789abcdef","expires_at":4102445800,"balance":false,"usage":false}`)
		case "/api/v1/device/me":
			if calls == 1 {
				w.WriteHeader(401)
				fmt.Fprint(w, `{"error":"access_expired"}`)
				return
			}
			fmt.Fprint(w, `{"id":42,"private":"never-display"}`)
		case "/api/v1/device/revoke":
			fmt.Fprint(w, `{"revoked":true}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer server.Close()
	a := app{site: server.URL, client: server.Client(), dir: filepath.Join(home, ".config", "subqcl")}
	for _, step := range []struct{ command, check string }{
		{"status", "not_authorized"}, {"login --start", "ABCD-EFGH-2345"}, {"login --resume", "authorized"}, {"me", `"id":42`}, {"revoke", "revoked"}, {"status", "not_authorized"},
	} {
		if step.command == "login --resume" {
			makePairDue(t, a)
		}
		result, e := a.run(strings.Fields(step.command))
		if e != nil {
			t.Fatal(step.command, e)
		}
		buf, _ := json.Marshal(result)
		out := string(buf)
		if !strings.Contains(out, step.check) || strings.Contains(out, "never-display") || strings.Contains(out, ".aaaaaaaa") || strings.Contains(out, ".rrrrrrrr") || strings.Contains(out, ".dddddddd") {
			t.Fatal("unexpected or sensitive output", step.command)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	if _, e := os.Stat(filepath.Join(a.dir, "session.json")); !os.IsNotExist(e) {
		t.Fatal("credentials not removed")
	}
}
func testToken(ch string) string { return strings.Repeat("a", 32) + "." + strings.Repeat(ch, 43) }

// Interop mode only exists in the test binary. Trust the loopback fixture's
// certificate without changing platform trust or skipping TLS verification.
func TestMain(m *testing.M) {
	args := os.Args[1:]
	if len(args) >= 2 && args[0] == "--env" {
		args = args[2:]
	}
	if len(args) == 1 && args[0] == "mcp" && os.Getenv("SUBQCL_TEST_TLS") == "" {
		main()
		os.Exit(0)
	}
	// The recovery launcher copies this test executable instead of the installed binary.
	if len(args) == 3 && args[0] == "rollback" && args[1] == "--id" && os.Getenv("SUBQCL_TEST_TLS") == "" {
		main()
		os.Exit(0)
	}
	if cert := os.Getenv("SUBQCL_TEST_TLS"); cert != "" {
		origin = os.Getenv("SUBQCL_TEST_ORIGIN")
		if !strings.HasPrefix(origin, "https://127.0.0.1:") {
			os.Exit(2)
		}
		pem, err := os.ReadFile(cert)
		roots := x509.NewCertPool()
		if err != nil || !roots.AppendCertsFromPEM(pem) {
			os.Exit(2)
		}
		http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
		if file := os.Getenv("SUBQCL_TEST_SWITCH"); file != "" {
			runCLI(func() string {
				if _, e := os.Stat(file); e == nil {
					return "registered"
				}
				return "missing"
			})
			os.Exit(0)
		}
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestPairingHandoff(t *testing.T) {
	a := app{site: origin}
	help, err := a.run([]string{"login", "--help"})
	if err != nil {
		t.Fatal(err)
	}
	start := help["modes"].(result)["--start"].(string)
	for _, field := range []string{"chat", "verification_uri_complete", "verification_uri ", "user_code", "expires_at"} {
		if !strings.Contains(start, field) {
			t.Errorf("login help missing %s", field)
		}
	}
	for _, field := range []string{"聊天", "verification_uri_complete", "verification_uri ", "user_code", "expires_at"} {
		if !strings.Contains(commands["login_start"].description, field) {
			t.Errorf("login_start missing %s", field)
		}
	}
	if !strings.Contains(commands["login_resume"].description, "已确认") {
		t.Error("login_resume missing buffered delivery handling")
	}
}
