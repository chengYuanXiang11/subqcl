package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPAndCLIShareOneIdentity(t *testing.T) {
	var calls int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/device/me" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"id": 12,"role":"user"}`))
			return
		}
		if r.URL.Path != "/api/v1/device/actions/keys" || r.Header.Get("Authorization") != "Bearer "+testToken("a") {
			t.Error("wrong scope or destination")
		}
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"keys":[{"id":55}],"total":1}`))
	}))
	defer server.Close()
	a := app{site: server.URL, client: server.Client(), dir: filepath.Join(t.TempDir(), "store")}
	_, err := a.run([]string{"status"})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); err != nil {
		t.Fatal(err)
	}
	if _, err = a.run([]string{"keys"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	one, two := mcp.NewInMemoryTransports()
	srv, err := a.server().Connect(ctx, one, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, two, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	list, err := client.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != publicToolCount() {
		t.Fatal("bad MCP tools", err)
	}
	for _, step := range []struct {
		name string
		args result
		fail bool
	}{
		{"keys", result{}, false}, {"key_delete", result{"user_id": 12, "key_id": 4}, true}, {"admin_credit", result{"confirm": true, "target_id": 9, "amount": "1"}, true},
	} {
		out, err := client.CallTool(ctx, &mcp.CallToolParams{Name: step.name, Arguments: step.args})
		if err != nil || out.IsError != step.fail {
			t.Fatal(step.name, err)
		}
	}
	if calls != 2 {
		t.Fatal("unexpected network request")
	}
}
func TestReportAndCSV(t *testing.T) {
	v := record{Key: 7, Input: 10, Output: 2, Read: 1, Write: 3, Total: json.Number("0.19"), Actual: json.Number("0.10000001"), Model: " =evil"}
	rows := []record{v, v}
	out, err := aggregate(rows, "key")
	if err != nil || out["sum"].(result)["actual_cost"] != "0.20000002" || out["sum"].(result)["tokens"] != int64(32) {
		t.Fatal(out, err)
	}
	a := app{dir: t.TempDir()}
	f, err := a.exportCSV(rows)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(f)
	if err != nil || !strings.Contains(string(b), "' =evil") {
		t.Fatal("unsafe CSV")
	}
}
func TestNoAutomaticChargeRetry(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(503)
		w.Write([]byte(`{"error":"unknown"}`))
	}))
	defer server.Close()
	a := app{site: server.URL, client: server.Client()}
	_, err := a.execute("chat", result{"key_id": 12}, &session{Access: testToken("a"), Until: 4102444800})
	if err == nil || calls != 1 {
		t.Fatal(calls, err)
	}
}

func TestKeyCommandGuidance(t *testing.T) {
	for _, raw := range []string{"{}", `{"group_id":9}`, `{"id":9}`, `{"key_id":"9"}`, `{"key_id":0}`} {
		if _, err := commands["models"].parse([]byte(raw)); err != problem("invalid_arguments") {
			t.Fatalf("unexpected result for %s: %v", raw, err)
		}
	}
	for _, raw := range []string{"{}", `{"page":2}`} {
		if _, err := commands["keys"].parse([]byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := commands["models"].parse([]byte(`{"key_id":9}`)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"keys", "key_create"} {
		if !strings.Contains(commands[name].description, "/keys") || !strings.Contains(commands[name].description, "不返回明文") {
			t.Errorf("%s lacks guidance for existing keys", name)
		}
	}
	if !strings.Contains(commands["models"].description, "key_id") {
		t.Error("model guidance missing key_id")
	}
}

func TestCommandErrorsGuideWithoutEchoingInput(t *testing.T) {
	a := app{}
	for _, name := range []string{"keys", "models", "key_create", "chat", "private-input"} {
		_, err := a.run([]string{name, `{"unknown":"private-input"}`})
		if err != problem("invalid_arguments") {
			t.Fatalf("expected argument error, got %v", err)
		}
		body := (app{site: origin}).commandError(name, err)
		raw, _ := json.Marshal(body)
		if strings.Contains(string(raw), "private-input") {
			t.Fatal("echoed untrusted input")
		}
		if name == "private-input" {
			if body["help"] != "subqcl --help" {
				t.Error("missing top-level help")
			}
			continue
		}
		hint, ok := body["usage"].(result)
		if !ok || hint["command"] != name || hint["fields"] == nil {
			t.Fatal("missing usage")
		}
		if name == "models" && hint["example"].(result)["key_id"] != "<selected key_id>" {
			t.Fatal("invalid models example")
		}
	}
	if len((app{site: origin}).commandError("chat", network)) != 1 {
		t.Fatal("network errors are not usage errors")
	}
}
