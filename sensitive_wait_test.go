package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSensitiveGatewayWait(t *testing.T) {
	for _, tc := range []struct {
		mode                   string
		configs, probes, polls int32
	}{
		{"connect", 2, 1, 1},
		{"rotate", 2, 1, 1},
		{"probe", 0, 2, 1},
		{"denied_after_write", 1, 1, 0},
		{"device_changed", 0, 1, 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			a, _ := targetFixture(t, "workbuddy", "[]")
			var configs, probes, polls atomic.Int32
			id := strings.Repeat("a", 32)
			deny := func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"error":"sensitive_access_required"}`)
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/device/status":
					polls.Add(1)
					device := id
					if tc.mode == "device_changed" {
						device = id[:8] + strings.Repeat("b", 24)
					}
					fmt.Fprintf(w, `{"state":"active","id":"%s","expires_at":4102445800,"assistant":true,"two_level":true,"balance":true,"sensitive_access":true,"key_module":true}`, device)
				case "/api/v1/device/actions/model_capabilities":
					fmt.Fprint(w, `{"key_id":55,"group_id":7,"model":"demo","basis":"key_group","candidate_endpoints":["chat"]}`)
				case "/api/v1/device/actions/configure_module":
					if configs.Add(1) == 1 && tc.mode != "denied_after_write" {
						deny(w)
						return
					}
					fmt.Fprintf(w, `{"id":55,"key":"%s","group_id":7,"operation_id":"%s"}`, testConfigKey, id)
				case "/api/v1/device/actions/connection_check":
					fmt.Fprint(w, `{"target":"workbuddy","model":"demo","key_id":55,"group_id":7,"state":"gateway_visible"}`)
				case "/api/v1/device/actions/probe_module":
					if probes.Add(1) == 1 && tc.mode != "connect" && tc.mode != "rotate" {
						deny(w)
						return
					}
					fmt.Fprint(w, `{"target":"workbuddy","model":"demo","key_id":55,"group_id":7,"state":"probe_succeeded","billable_call_verified":true,"response":"OK"}`)
				default:
					t.Errorf("unexpected route %s", r.URL.Path)
				}
			}))
			defer server.Close()
			a.site, a.client = server.URL, server.Client()
			s := session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}
			if err := a.save(s); err != nil {
				t.Fatal(err)
			}
			var progress bytes.Buffer
			a.loginProgress = &progress
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			a.ctx = ctx
			args := strings.Fields("gateway connect --target workbuddy --mode direct --key-id 55 --model demo --wait")
			switch tc.mode {
			case "probe", "rotate", "device_changed":
				keyID := int64(55)
				if tc.mode == "rotate" {
					keyID = 70
				}
				snap, err := a.installTarget(keyID, "workbuddy", "demo", "old-private-key")
				if err != nil {
					t.Fatal(err)
				}
				backup := snap["backup_id"].(string)
				args = []string{"gateway", "probe", "workbuddy", backup, "--wait"}
				if tc.mode == "rotate" {
					args = []string{"gateway", "rotate", "--target", "workbuddy", "--backup-id", backup, "--key-id", "55", "--wait"}
				}
			}
			out, err := a.run(args)
			if configs.Load() != tc.configs || probes.Load() != tc.probes || polls.Load() != tc.polls {
				t.Fatalf("configure=%d probe=%d status=%d err=%v test=%v", configs.Load(), probes.Load(), polls.Load(), err, out["test_state"])
			}
			manage := server.URL + "/profile/devices#sensitive-" + id
			if tc.mode == "denied_after_write" {
				detail, _ := out["test"].(result)
				if err != nil || out["changed"] != true || out["test_state"] != "skipped" || detail["manage"] != manage || progress.Len() != 0 {
					t.Fatal("post-write denial must skip without waiting or retrying", err)
				}
				return
			}
			if !strings.Contains(progress.String(), manage) || strings.Contains(progress.String(), s.Access) || strings.Contains(progress.String(), testConfigKey) {
				t.Fatal("unsafe or incomplete handoff")
			}
			if tc.mode == "device_changed" {
				if err != problem("device_changed") {
					t.Fatal("resumed for a different device", err)
				}
				return
			}
			if err != nil || out["billable_call_verified"] != true {
				t.Fatal("did not resume original command", err)
			}
		})
	}
}

func TestSensitivePreflightLink(t *testing.T) {
	a, _ := targetFixture(t, "workbuddy", "[]")
	id := strings.Repeat("a", 32)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/device/status" {
			t.Errorf("unexpected route %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"state":"active","id":"%s","expires_at":4102445800,"assistant":true,"two_level":true,"balance":true}`, id)
	}))
	defer server.Close()
	a.site, a.client = server.URL, server.Client()
	if err := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); err != nil {
		t.Fatal(err)
	}
	out, err := a.run([]string{"preflight", "--task", "test_connection"})
	if err != nil || out["state"] != "permission_required" || out["device"] != id[:8] || out["manage"] != server.URL+"/profile/devices#sensitive-"+id {
		t.Fatal("preflight did not point to the current grant", err)
	}
}

func TestAdminShortcutFlagGuidance(t *testing.T) {
	a := app{site: "https://example.invalid"}
	for _, flag := range []string{"--bad", "--page-siz"} {
		args := []string{"admin", "users", "list", flag, "private-value"}
		data, err := a.runUserCommand(args, false)
		out := a.userError(commandName(args), data, err)
		if out["field"] != "flag" || out["reason"] != "unknown_flag" || !strings.Contains(fmt.Sprint(out["allowed"]), "page_size") || strings.Contains(fmt.Sprint(out), "private-value") {
			t.Fatalf("unexpected admin argument issue: field=%v reason=%v", out["field"], out["reason"])
		}
		if flag == "--page-siz" && out["did_you_mean"] != "page_size" {
			t.Fatal("missing suggestion", out["did_you_mean"])
		}
	}
}
