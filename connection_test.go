package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSwitchNotAvailable(t *testing.T) {
	a, _ := setupFixture(t, "workbuddy")
	for _, status := range []string{"unknown", "missing", "other"} {
		a.switchLookup = func() string { return status }
		for _, mode := range []string{"", "ccswitch"} {
			in := result{"target": "workbuddy", "mode": mode}
			out, e := a.gatewayCheck(in, nil)
			if e != nil || out["url"] != nil || out["ccswitch_handler"] != status || slices.Contains(out["choices"].([]string), "ccswitch") {
				t.Fatalf("%s %s %v %v", status, mode, out, e)
			}
		}
	}
}

func TestConnectionAlwaysUsesInstalledWorkBuddyKey(t *testing.T) {
	a, path := targetFixture(t, "workbuddy", "[]")
	t.Setenv("GEMINI_API_KEY", "wrong-gemini")
	t.Setenv("GEMINI_MODEL", "other")
	var count atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		var d result
		json.NewDecoder(r.Body).Decode(&d)
		if d["credential_digest"] != digest([]byte(testConfigKey)) || d["key_id"] != float64(70) || d["model"] != "glm-5.3" || r.URL.Path != "/api/v1/device/actions/connection_check" {
			t.Error("wrong credential or route")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"state":"gateway_visible","key_id":70,"key_name":"模型回归","group_id":4,"model":"glm-5.3","target":"workbuddy","history":"no_matching_record","private":"private-body"}`))
	}))
	defer server.Close()
	a.client = server.Client()
	a.site = server.URL
	if _, e := a.installTarget(70, "workbuddy", "glm-5.3", testConfigKey); e != nil {
		t.Fatal(e)
	}
	s := session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}
	if e := a.save(s); e != nil {
		t.Fatal(e)
	}
	out, e := a.run([]string{"gateway", "diagnose", "workbuddy"})
	if e != nil || out["key_id"] != int64(70) || out["key_name"] != "模型回归" || out["billable_call_verified"] != false {
		t.Fatal(e)
	}
	data, _ := json.Marshal(out)
	for _, value := range []string{testConfigKey, "private-body", "wrong-gemini", digest([]byte(testConfigKey))} {
		if strings.Contains(string(data), value) {
			t.Fatal("leak")
		}
	}
	if os.WriteFile(path, []byte("[]"), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, e = a.run([]string{"gateway", "probe", "workbuddy"}); e != problem("configuration_changed") || count.Load() != 1 {
		t.Fatal(e, count.Load())
	}
}
func TestPendingWaitSequence(t *testing.T) {
	for _, mode := range []string{"cancel", "denied", "approved", "drift"} {
		t.Run(mode, func(t *testing.T) {
			a, path := targetFixture(t, "workbuddy", "[]")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a.ctx = ctx
			const rid = "cccccccccccccccccccccccccccccccc"
			var calls, polls atomic.Int32
			var binding string
			var progress bytes.Buffer
			a.loginProgress = &progress
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				var in result
				json.NewDecoder(r.Body).Decode(&in)
				q := result{"request_id": rid, "purpose": "probe", "target": "workbuddy", "model": "glm-5.3", "key_id": 70, "binding": binding, "state": "pending", "until": time.Now().Unix() + 60}
				switch r.URL.Path {
				case "/api/v1/device/actions/probe_once":
					if in["binding"] != binding || in["key_id"] != float64(70) {
						t.Error("incorrect recovery point")
					}
					if in["request_id"] == nil {
						json.NewEncoder(w).Encode(result{"request": q})
						return
					}
					calls.Add(1)
					json.NewEncoder(w).Encode(result{"key_id": 70, "target": "workbuddy", "model": "glm-5.3", "state": "probe_succeeded", "billable_call_verified": true})
				case "/api/v1/device/actions/approval_status":
					step := polls.Add(1)
					if mode == "cancel" {
						cancel()
						return
					}
					if mode == "drift" {
						os.WriteFile(path, []byte("[]"), 0600)
						q["state"] = "approved"
					}
					if mode == "denied" {
						q["state"] = "denied"
					}
					if mode == "approved" && step >= 2 {
						q["state"] = "approved"
					}
					json.NewEncoder(w).Encode(q)
				default:
					t.Error("unexpected request")
				}
			}))
			defer server.Close()
			a.client = server.Client()
			a.site = server.URL
			if _, e := a.installTarget(181, "workbuddy", "other-model", "test-key"); e != nil {
				t.Fatal(e)
			}
			out, e := a.installTarget(70, "workbuddy", "glm-5.3", testConfigKey)
			if e != nil {
				t.Fatal(e)
			}
			binding = out["backup_id"].(string)
			if e = a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); e != nil {
				t.Fatal(e)
			}
			status, e := a.run([]string{"gateway", "probe", "workbuddy", binding, "--wait"})
			if polls.Load() == 0 || !strings.Contains(progress.String(), "/profile/devices#"+rid) {
				t.Fatal("no pending link or poll", e)
			}
			switch mode {
			case "approved":
				if e != nil || status["state"] != "probe_succeeded" || calls.Load() != 1 || polls.Load() != 2 {
					t.Fatal(e, status)
				}
			case "denied":
				if e != problem("configuration_denied") {
					t.Fatal(e)
				}
			case "drift":
				if e != problem("configuration_changed") {
					t.Fatal(e)
				}
			case "cancel":
				if e == nil || ctx.Err() == nil {
					t.Fatal("wait ignored cancellation")
				}
			}
			if mode != "approved" && calls.Load() != 0 {
				t.Fatal("unexpected charge")
			}
		})
	}
	hint := commandError("gateway", problem("configuration_expired"))["hint"].(string)
	if strings.Contains(hint, "未执行") || !strings.Contains(hint, "禁止自动重试") {
		t.Fatal(hint)
	}
}

func TestProjectWaitBoundToOrigin(t *testing.T) {
	a, _ := setupFixture(t, "workbuddy")
	const id = "cccccccccccccccccccccccccccccccc"
	origin := t.TempDir()
	t.Chdir(origin)
	actual, _ := os.Getwd()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/device/actions/approval_status" {
			t.Error("must stop before collecting the approved secret")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result{"key_id": 70, "model": "demo", "target": "project", "request_id": id, "until": time.Now().Unix() + 60, "state": "approved", "binding": digest([]byte(actual))})
	}))
	defer srv.Close()
	a.site = srv.URL
	a.client = srv.Client()
	if e := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); e != nil {
		t.Fatal(e)
	}
	other := t.TempDir()
	for _, d := range []string{origin, other} {
		t.Chdir(d)
		if exec.Command("git", "init", "-q").Run() != nil || os.WriteFile(".gitignore", []byte(".env.local\n"), 0600) != nil {
			t.Fatal("git fixture")
		}
		if _, e := projectDir(); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := a.run([]string{"gateway", "wait", id}); e != problem("configuration_changed") {
		t.Fatal(e)
	}
	for _, d := range []string{origin, other} {
		if _, e := os.Stat(filepath.Join(d, ".env.local")); !os.IsNotExist(e) {
			t.Fatal("wrote to an incorrect project")
		}
	}
}
