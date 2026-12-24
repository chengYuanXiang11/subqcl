package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestInteractionAliases(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"admin", "catalog", "--search", "users"}, "admin_catalog"},
		{[]string{"admin", "create-user"}, "admin_create_user"},
		{[]string{"admin", "request", "--operation", "GET /api/v1/admin/users"}, "admin_request"},
		{[]string{"account", "overview"}, "account_overview"},
		{[]string{"models", "compare", "--input-tokens", "100000", "--output-tokens", "20000"}, "model_compare"},
		{[]string{"models", "offers", "--all"}, "model_offers"},
		{[]string{"gateway", "connect", "--target", "claude", "--dry-run"}, "gateway"},
		{[]string{"ccswitch", "import", "--target", "claude", "--dry-run"}, "gateway_check"},
	} {
		a, e := normalizeCommands(tc.args)
		if e != nil || a[0] != tc.want {
			t.Fatal(tc, e, a)
		}
		if tc.want == "gateway" {
			if a[1] != "check" {
				t.Fatal(a)
			}
			continue
		}
		in, e := commands[a[0]].arguments(a[1:])
		if e != nil {
			t.Fatal(e)
		}
		if tc.want == "gateway_check" && in["mode"] != "ccswitch" {
			t.Fatal(in)
		}
	}
	for _, args := range [][]string{{"--format", "csv"}, {"key_delete", "--format", "pretty"}, {"--format=json", "--format=table"}} {
		if _, _, e := outputArgs(args); e == nil {
			t.Fatalf("accepted %+v", args)
		}
	}
	for _, state := range []string{"in_trash", "unregistered", "other", "unknown", "missing", "registered"} {
		a := app{switchLookup: func() string { return state }}
		out, e := a.run([]string{"ccswitch", "status"})
		if e != nil || out["writes"] != false || out["ccswitch_hint"] == nil || out["ccswitch_detected"] != (state == "registered") {
			t.Fatal(e, out)
		}
	}
}
func TestReadableAccountRole(t *testing.T) {
	for _, format := range []string{"pretty", "markdown", "table"} {
		if _, _, err := outputArgs([]string{"me", "--format", format}); err != nil {
			t.Fatal(err)
		}
		for _, op := range []string{"me", "account_overview", "wallet", "status"} {
			data := result{"display_name": "管理员甲", "role": "admin", "device": "private-device", "permissions": []string{"查看账号信息"}}
			if op == "me" {
				data["id"] = 17
			} else {
				data["account_id"] = 17
			}
			out := displayResult(op, data, format)
			for _, want := range []string{"管理员甲", "17", "账号角色", "管理员"} {
				if !strings.Contains(out, want) || strings.Contains(out, "private-device") {
					t.Fatal(out)
				}
			}
			delete(data, "role")
			delete(data, "display_name")
			if out := displayResult(op, data, format); !strings.Contains(out, "未核实") || strings.Contains(out, "普通用户") {
				t.Fatal(out)
			}
		}
	}
}

func TestReadableOutput(t *testing.T) {
	status := result{"state": "authorized", "scope": []string{"me", "usage"}, "permissions": permissionNames([]string{"me", "usage", "keys"})}
	for _, format := range []string{"pretty", "markdown", "table"} {
		v := displayResult("status", status, format)
		if !strings.Contains(v, "查看密钥摘要") || strings.Contains(v, "usage") || strings.Contains(v, "管理 API") {
			t.Fatal(v)
		}
		v = displayResult("quotas", result{"rpm": 0, "tpm": 0, "concurrency": 5}, format)
		if !strings.Contains(v, "本层未设置上限") || !strings.Contains(v, "5") {
			t.Fatal(v)
		}
	}
	r := result{"offer_groups": []result{{"models": []string{"demo|a\nline"}, "quote": result{"group_name": "g", "key_ids": []int{7}, "price": result{"tiers": []result{{"min_tokens": 0, "input": 1.6, "output": 6.4, "input_ratio_to_official": .8}}}}}}}
	v := displayResult("model_offers", r, "markdown")
	if !strings.Contains(v, "8 折 / 未知") || !strings.Contains(v, "demo\\|a line") {
		t.Fatal(v)
	}
	if money(.0000012) != "$0.0000012" {
		t.Fatal(money(.0000012))
	}
}

func TestExportWaitOnlyPollsExistingID(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var body result
		if r.URL.Path != "/api/v1/device/actions/billing_export" || json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("unexpected export call")
		}
		switch calls.Add(1) {
		case 1:
			if body["billing_type"] != "balance" {
				t.Error("missing initial filter")
			}
			fmt.Fprint(w, `{"export_id":"task1","status":"queued"}`)
		case 2:
			if len(body) != 1 || body["export_id"] != "task1" {
				t.Error("must only query the existing job")
			}
			fmt.Fprint(w, `{"export_id":"task1","status":"completed"}`)
		default:
			t.Error("replayed export")
		}
	}))
	defer srv.Close()
	a := app{dir: filepath.Join(t.TempDir(), "session"), client: srv.Client(), site: srv.URL}
	if e := os.Mkdir(a.dir, 0700); e != nil {
		t.Fatal(e)
	}
	if err := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); err != nil {
		t.Fatal(err)
	}
	out, err := a.waitExport([]string{"billing_export", "--billing-type", "balance"}, time.Millisecond)
	if err != nil || calls.Load() != 2 || out["status"] != "completed" {
		t.Fatal(err, out, calls.Load())
	}
}
