package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Run the actual stdio entry point with an isolated home and TestMain's
// loopback-only TLS transport. Each call must consume exactly its own requests.
func TestMCPStdioMatrix(t *testing.T) {
	type exchange struct {
		path, body, reply string
	}
	pending := make(chan exchange, 6)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var want exchange
		select {
		case want = <-pending:
		default:
			t.Errorf("unexpected HTTP request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		method, auth := "POST", "Bearer "+testToken("a")
		switch {
		case want.body == "":
			method = "GET"
		case strings.HasPrefix(want.body, "{"):
			var body, expected result
			if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&body) != nil ||
				json.Unmarshal([]byte(want.body), &expected) != nil || !reflect.DeepEqual(body, expected) {
				t.Errorf("%s: unexpected body %v, want %s", want.path, body, want.body)
			}
		default:
			auth = ""
			if r.ParseForm() != nil || r.PostForm.Encode() != want.body {
				t.Errorf("%s: unexpected device form", want.path)
			}
		}
		path := "/api/v1/device/" + want.path
		if want.path == "/docs/ai.json" {
			path, auth = want.path, ""
		}
		if r.Method != method || r.URL.RequestURI() != path || r.Header.Get("Authorization") != auth {
			t.Errorf("%s: unexpected route or credentials: %s %s", want.path, r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch want.reply {
		case `{"error":"admin_required"}`, `{"error":"key_module_required","message":"never-display"}`:
			w.WriteHeader(http.StatusForbidden)
		case `{"error":"never-display"}`:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		io.WriteString(w, want.reply)
	}))
	defer server.Close()

	home := t.TempDir()
	dir := filepath.Join(home, ".config", "subqcl")
	envPath := filepath.Join(dir, "keys", "55.env")
	claudePath := filepath.Join(home, ".claude", "settings.json")
	cert := filepath.Join(home, "fixture.pem")
	if err := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "mcp")
	cmd.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "SUBQCL_TEST_TLS=" + cert, "SUBQCL_TEST_ORIGIN=" + server.URL}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	client, err := mcp.NewClient(&mcp.Implementation{Name: "matrix", Version: "1"}, nil).Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
		if strings.Contains(stderr.String(), testConfigKey) || strings.Contains(stderr.String(), "never-display") {
			t.Error("sensitive field in MCP stderr")
		}
	}()
	list, err := client.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, tool := range list.Tools {
		covered[tool.Name] = false
		if tool.Name == "key_reveal" {
			t.Fatal("terminal-only command exposed over MCP")
		}
		if tool.Name == "key_configure" && (tool.Annotations == nil || tool.Annotations.ReadOnlyHint ||
			!strings.Contains(tool.Description, "env") || !strings.Contains(tool.Description, "claude")) {
			t.Fatal("key_configure must document both targets and declare a write")
		}
	}
	if len(covered) != publicToolCount() || len(covered) != len(list.Tools) {
		t.Fatalf("expected %d distinct tools, got %d out of %d", len(commands), len(covered), len(list.Tools))
	}
	call := func(name, args, wantError string, requests ...exchange) result {
		t.Helper()
		if len(requests) > cap(pending) {
			t.Fatalf("%s: too many requests for the fixture queue", name)
		}
		for _, req := range requests {
			pending <- req
		}
		out, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(pending) != 0 || len(out.Content) != 1 {
			t.Fatalf("%s: %d unconsumed requests, %d content blocks", name, len(pending), len(out.Content))
		}
		content, ok := out.Content[0].(*mcp.TextContent)
		var data result
		if !ok || json.Unmarshal([]byte(content.Text), &data) != nil || data == nil {
			t.Fatalf("%s: expected a JSON object", name)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{testToken("a"), testToken("r"), testToken("d"), "never-display", testConfigKey} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Fatalf("%s: sensitive field in MCP output", name)
			}
		}
		if out.IsError != (wantError != "") || (wantError != "" && data["error"] != wantError) {
			t.Fatalf("%s: expected error %q, got %v", name, wantError, data)
		}
		if !out.IsError {
			if _, listed := covered[name]; !listed {
				t.Fatalf("%s missing from tools/list", name)
			}
			covered[name] = true
		}
		return data
	}
	check := func(got result, want string) {
		t.Helper()
		var expected result
		if json.Unmarshal([]byte(want), &expected) != nil || !reflect.DeepEqual(got, expected) {
			t.Fatalf("got %v, want %s", got, want)
		}
	}

	const unauthorized = `{"state":"not_authorized"}`
	const keyArgs = `{"key_id":55}`
	const claudeArgs = `{"key_id":55,"target":"claude"}`
	check(call("status", "{}", ""), unauthorized)
	if got := call("update_notice", `{"action":"current"}`, ""); got["version"] != packageVersion {
		t.Fatal(got)
	}
	call("update_notice", `{"action":"install"}`, "invalid_arguments")
	call("key_configure", keyArgs, "login_required")
	call("login_resume", "{}", "login_required")
	call("model_probe", "{}", "login_required")
	code := exchange{"code", "client_id=subqcl", fmt.Sprintf(`{"device_code":"%s","verification_uri":"%s/devices","user_code":"ABCD-EFGH-2345","interval":1,"expires_in":120}`, testToken("d"), server.URL)}
	handoff := call("login_start", "{}", "", code)
	if expires, ok := handoff["expires_at"].(float64); !ok || int64(expires) <= time.Now().Unix() {
		t.Fatal("missing or expired handoff")
	}
	if handoff["next_action"] != "show_authorization" || handoff["retry_at"] == nil || handoff["hint"] == nil {
		t.Fatal("missing non-blocking pairing instructions")
	}
	check(handoff, fmt.Sprintf(`{"next_action":"show_authorization","retry_at":%.0f,"hint":%q,"state":"authorization_pending","user_code":"ABCD-EFGH-2345","verification_uri":"%s/devices","verification_uri_complete":"%s/devices#code=ABCD-EFGH-2345","expires_at":%.0f}`, handoff["retry_at"], handoff["hint"], server.URL, server.URL, handoff["expires_at"]))
	if !reflect.DeepEqual(handoff, call("status", "{}", "")) || !reflect.DeepEqual(handoff, call("login_start", "{}", "")) {
		t.Fatal("did not reuse pending login")
	}
	call("keys", "{}", "authorization_pending")
	call("key_configure", claudeArgs, "authorization_pending")
	token := exchange{"token", "client_id=subqcl&device_code=" + testToken("d") + "&grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code", fmt.Sprintf(`{"access_token":"%s","refresh_token":"%s","access_expires_at":4102444800,"expires_at":4102445800}`, testToken("a"), testToken("r"))}
	status := exchange{"status", "", `{"state":"active","id":"0123456789abcdef0123456789abcdef","expires_at":4102445800,"balance":true,"usage":true,"paid_chat":true,"assistant":true}`}
	const authorized = `{"state":"authorized","device":"01234567","expires_at":4102445800,"scope":["me","balance","usage","records","keys","models","paid_chat"],"permissions":["查看账号信息","查看账户余额","查看用量","查看消费明细","查看密钥摘要","查询模型和报价","通过助手发起付费对话"]}`
	if !reflect.DeepEqual(handoff, call("login_resume", "{}", "")) {
		t.Fatal("early resume should reuse the pending request")
	}
	makePairDue(t, app{site: server.URL, dir: dir})
	check(call("login_resume", "{}", "", token, status), authorized)
	check(call("status", "{}", "", status), authorized)
	check(call("login_start", "{}", "", status), authorized)
	check(call("me", "{}", "", exchange{"me", "", `{"id":42,"private":"never-display"}`}), `{"id":42}`)
	check(call("me", "{}", "", exchange{"me", "", `{"id":42,"display_name":"Demo","role":"admin","email":"never-display","private":"never-display"}`}), `{"id":42,"display_name":"Demo","role":"admin"}`)

	for _, invalid := range []struct{ name, args string }{
		{"keys", `{"key":"never-display"}`}, {"models", `{"id":55}`},
		{"models", "{}"}, {"models", `{"group_id":9}`}, {"models", `{"key_id":"55"}`}, {"models", `{"key_id":0}`},
		{"key_create", `{"name":"sample","group_id":9,"quota":-1}`}, {"key_delete", `{"key_id":55,"user_id":42}`},
		{"key_configure", "{}"}, {"key_configure", `{"key_id":-1}`},
		{"key_configure", `{"key_id":55,"target":"../never-display"}`},
		{"key_configure", `{"key_id":55,"file":"never-display"}`},
		{"chat", `{"model":"demo","key_id":55,"prompt":" "}`}, {"records", `{"page":101}`},
		{"report", `{"group_by":"user"}`}, {"export", `{"start":"invalid"}`},
		{"admin_credit", `{"target_id":9,"amount":"1","confirm":true}`},
	} {
		out := call(invalid.name, invalid.args, "invalid_arguments")
		usage, ok := out["usage"].(map[string]any)
		if !ok || usage["command"] != invalid.name {
			t.Fatalf("%s: missing argument guidance", invalid.name)
		}
		if invalid.name == "models" {
			example, _ := usage["example"].(map[string]any)
			if !reflect.DeepEqual(usage["required"], []any{"key_id"}) || example["key_id"] == nil {
				t.Fatalf("missing models key_id guidance: %v", usage)
			}
		}
	}

	if _, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "key_reveal", Arguments: json.RawMessage(keyArgs)}); err == nil {
		t.Fatal("key_reveal must be rejected by MCP dispatch")
	}
	// The standalone CLI uses the same authorized grant, but must refuse
	// redirected output before making a request to read the key.
	revealCLI := exec.CommandContext(ctx, os.Args[0], "key_reveal", keyArgs)
	revealCLI.Env = cmd.Env
	var cliErr bytes.Buffer
	revealCLI.Stderr = &cliErr
	stdout, err := revealCLI.Output()
	var rejection result
	if err == nil || len(stdout) != 0 || json.Unmarshal(cliErr.Bytes(), &rejection) != nil ||
		rejection["error"] != "invalid_arguments" || strings.Contains(cliErr.String(), "never-display") {
		t.Fatal("non-interactive key_reveal must fail without exposing credentials")
	}
	const reveal = "actions/configure_module"
	preflight := exchange{"actions/models", keyArgs, `{"models":[{"id":"demo"}]}`}
	const envRequest = `{"key_id":55,"target":"env","model":"","group_id":0}`
	const claudeRequest = `{"key_id":55,"target":"claude","model":"demo","group_id":7}`
	claudeCaps := exchange{"actions/model_capabilities", `{"key_id":55,"model":"demo"}`, `{"key_id":55,"group_id":7,"model":"demo","basis":"key_group","candidate_endpoints":["messages"]}`}
	call("key_configure", claudeArgs, "protocol_mismatch", preflight, exchange{claudeCaps.path, claudeCaps.body, `{"key_id":55,"group_id":7,"model":"demo","basis":"non_text","candidate_endpoints":[]}`})
	call("key_configure", claudeArgs, "protocol_mismatch", preflight, exchange{claudeCaps.path, claudeCaps.body, `{"key_id":55,"group_id":7,"model":"demo","basis":"key_group","candidate_endpoints":["chat"]}`})
	denied := call("key_configure", claudeArgs, "", preflight, claudeCaps, exchange{reveal, claudeRequest, `{"error":"key_module_required","message":"never-display"}`})
	if hint, _ := denied["hint"].(string); hint == "" || denied["state"] != "module_required" {
		t.Fatal("missing device-specific authorization guidance")
	}
	for _, reply := range []string{
		`{"id":56,"key":"` + testConfigKey + `"}`,
		`{"id":55,"key":""}`,
		`{"id":55,"key":"never-display\nEXTRA=1"}`,
		`{"id":55,"key":"$(never-display)"}`,
	} {
		call("key_configure", keyArgs, "unexpected_response", preflight, exchange{reveal, envRequest, reply})
	}
	for _, path := range []string{envPath, claudePath} {
		if _, err := os.Lstat(filepath.Dir(path)); !os.IsNotExist(err) {
			t.Fatal("failed configuration created a directory")
		}
	}
	enabled := status
	enabled.reply = strings.Replace(status.reply, `"assistant":true`, `"assistant":true,"key_module":true`, 1)
	check(call("status", "{}", "", enabled), strings.Replace(strings.Replace(authorized, `"paid_chat"`, `"key_module","paid_chat"`, 1), `"通过助手发起付费对话"`, `"管理 API 密钥","通过助手发起付费对话"`, 1))
	readKey := exchange{reveal, envRequest, `{"id":55,"key":"` + testConfigKey + `","operation_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","group_id":7,"private":"never-display"}`}
	// Only release the key after model visibility and protocol checks.
	listModels := exchange{"actions/models", keyArgs, `{"models":[{"id":"demo"},{"id":"demo-flash"}]}`}
	catalog := exchange{"actions/model_capabilities", `{"key_id":55,"model":"demo"}`, `{"key_id":55,"group_id":7,"model":"demo","basis":"key_group","candidate_endpoints":["chat","responses"]}`}
	call("model_capabilities", catalog.body, "", catalog)
	const codexArgs = `{"key_id":55,"target":"codex","model":"demo"}`
	call("key_configure", `{"key_id":55,"target":"codex"}`, "model_required", listModels)
	call("key_configure", codexArgs, "protocol_mismatch", exchange{catalog.path, catalog.body, `{"key_id":55,"group_id":7,"model":"demo","basis":"key_group","candidate_endpoints":["chat"]}`})
	checkWrite := func(target string) exchange {
		return exchange{"actions/connection_check", fmt.Sprintf(`{"target":"%s","model":"demo","key_id":55,"group_id":7,"credential_digest":"%s"}`, target, digest([]byte(testConfigKey))), fmt.Sprintf(`{"target":"%s","model":"demo","key_id":55,"state":"check_failed","error":"gateway_unavailable"}`, target)}
	}
	for _, target := range []string{"workbuddy", "opencode", "codex"} {
		args := strings.Replace(codexArgs, "codex", target, 1)
		out := call("key_configure", args, "", catalog, exchange{reveal, strings.TrimSuffix(args, "}") + `,"group_id":7}`, readKey.reply}, checkWrite(target))
		if out["model_check"] != "candidate" || out["target"] != target || out["state"] != "configured" || out["model"] != "demo" {
			t.Fatal("target configuration failed", target)
		}
	}
	verifyWrite := func(r result, path string) {
		t.Helper()
		if r["state"] != "configured" || r["file"] != path || r["file_verified"] != true || r["restore_file"] == nil || r["rollback"] == nil {
			t.Fatal("missing recovery metadata")
		}
	}
	verifyWrite(call("key_configure", keyArgs, "", preflight, readKey), envPath)
	if string(readPrivateConfig(t, envPath)) != "TOK_API_KEY="+testConfigKey+"\n" {
		t.Fatal("wrong environment file")
	}
	verifyWrite(call("key_configure", claudeArgs, "", preflight, claudeCaps, exchange{reveal, claudeRequest, readKey.reply}, checkWrite("claude")), claudePath)
	checkClaudeConfig(t, claudePath, server.URL, "1")
	conflict := call("key_configure", claudeArgs, "config_conflict", preflight, claudeCaps, exchange{reveal, claudeRequest, `{"id":55,"key":"never-display","operation_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","group_id":7}`})
	if hint, _ := conflict["hint"].(string); hint == "" {
		t.Fatal("missing configuration conflict guidance")
	}
	checkClaudeConfig(t, claudePath, server.URL, "1")

	// Look up models and chat with the existing key before creating a different one.
	for _, step := range []struct{ name, args, reply string }{
		{"wallet", `{}`, `{"source":"wallet"}`},
		{"transactions", `{}`, `{"source":"transactions"}`},
		{"redeem_history", `{}`, `{"source":"redeem_history"}`},
		{"recharges", `{}`, `{"source":"recharges"}`},
		{"billing", `{}`, `{"source":"billing"}`},
		{"quotas", `{}`, `{"source":"quotas"}`},
		{"subscriptions", `{}`, `{"source":"subscriptions"}`},
		{"model_offers", `{}`, `{"offers":[]}`},
		{"model_compare", `{"input_tokens":100,"output_tokens":10}`, `{"comparison":[]}`},
		{"account_overview", `{}`, `{"account_id":17}`},
		{"billing_export", `{"export_id":"example"}`, `{"status":"pending"}`},
		{"available_models", `{}`, `{"source":"available_models"}`},
		{"diagnose", `{"key_id": 55}`, `{"source":"diagnose"}`},
		{"pricing", `{"search": "demo"}`, `{"source":"pricing"}`},
		{"capabilities", `{}`, `{"source":"capabilities"}`},
		{"balance", "{}", `{"balance":12.25,"currency":"USD"}`},
		{"usage", "{}", `{"requests":1,"tokens":15,"actual_cost":0.12,"currency":"USD"}`},
		{"keys", `{"page":1}`, `{"keys":[{"id":55,"name":"existing","status":"active","group_id":9,"quota":1,"quota_used":0.12}],"total":1}`},
		{"models", `{"key_id":55}`, `{"models":[{"id":"demo"}]}`},
		{"chat", `{"key_id":55,"model":"demo","prompt":"ping","max_tokens":10}`, `{"model":"demo","content":"pong"}`},
		{"groups", "{}", `{"groups":[{"id":9,"name":"sample","platform":"openai"}]}`},
		{"key_create", `{"name":"new","group_id":9,"quota":0.5}`, `{"id":56,"name":"new","group_id":9,"status":"active","quota":0.5,"quota_used":0}`},
		{"key_update", `{"key_id":56,"status":"inactive"}`, `{"id":56,"name":"new","group_id":9,"status":"inactive","quota":0.5,"quota_used":0}`},
		{"key_delete", `{"key_id":56}`, `{"deleted":56}`},
	} {
		req := exchange{"actions/" + step.name, step.args, step.reply}
		if step.name == "balance" || step.name == "usage" {
			req = exchange{step.name, "", step.reply}
		}
		check(call(step.name, step.args, "", req), step.reply)
	}

	const targetOnly = `{"target":"workbuddy"}`
	expected := fmt.Sprintf(`{"target":"workbuddy","model":"demo","key_id":55,"group_id":7,"credential_digest":"%s"}`, digest([]byte(testConfigKey)))
	diag := call("gateway_diagnose", targetOnly, "", exchange{"actions/connection_check", expected, `{"target":"workbuddy","model":"demo","key_id":55,"group_id":7,"state":"gateway_visible","history":"no_matching_record"}`})
	backupID := diag["backup_id"].(string)
	probeArgs := strings.TrimSuffix(expected, "}") + `,"binding":"` + backupID + `"}`
	rotateArgs := `{"target":"workbuddy","key_id":70,"backup_id":"` + backupID + `"}`
	rotateCaps := exchange{catalog.path, `{"key_id":70,"model":"demo"}`, `{"key_id":70,"group_id":7,"model":"demo","basis":"key_group","candidate_endpoints":["chat"]}`}
	call("gateway_rotate", rotateArgs, "", rotateCaps, exchange{reveal, `{"target":"workbuddy","model":"demo","key_id":70,"group_id":7}`, `{"error":"key_module_required","message":"never-display"}`})
	call("gateway_probe", targetOnly, "", exchange{"actions/probe_module", probeArgs, `{"target":"workbuddy","model":"demo","key_id":55,"state":"probe_inconclusive","error":"gateway_timeout"}`})
	call("gateway_diagnose", "{}", "invalid_arguments")
	call("gateway_probe", "{}", "invalid_arguments")

	call("gateway_status", "{}", "")
	call("gateway_check", `{"target":"codex"}`, "")
	// A failed paid request must not be replayed or echo the upstream error.
	const chat = `{"key_id":55,"model":"demo","prompt":"ping"}`
	call("chat", chat, "service_unavailable", exchange{"actions/chat", chat, `{"error":"never-display"}`})
	pending <- exchange{"me", "", `{"id":42,"role":"admin"}`}
	list, err = client.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != len(commands) {
		t.Fatal("admin discovery failed", err)
	}
	for _, tool := range list.Tools {
		if adminTool(tool.Name) {
			covered[tool.Name] = false
		}
	}
	const adminPreview = `{"operation":"users.list","preview":true}`
	check(call("admin_execute", adminPreview, "", exchange{"actions/admin_execute", adminPreview, `{"state":"preview"}`}), `{"state":"preview"}`)
	const catalogResult = `{"operations":["GET /api/v1/admin/users"],"total":1,"more":false}`
	check(call("admin_catalog", "{}", "", exchange{"actions/admin_catalog", "{}", catalogResult}), catalogResult)
	for name, args := range map[string]string{"admin_create_user": "{}", "admin_request": `{"operation":"GET /api/v1/admin/users"}`} {
		req := exchange{"actions/" + name, args, `{"state":"confirmation_required","request_id":"0123456789abcdef0123456789abcdef"}`}
		check(call(name, args, "", req), fmt.Sprintf(`{"state":"confirmation_required","url":"%s/device-review?request=0123456789abcdef0123456789abcdef"}`, server.URL))
	}
	const target = `{"target_id":9}`
	call("admin_disable", target, "admin_required", exchange{"actions/admin_disable", target, `{"error":"admin_required"}`})
	for _, name := range []string{"admin_credit", "admin_enable", "admin_disable"} {
		args := target
		if name == "admin_credit" {
			args = `{"target_id":9,"amount":"1.25"}`
		}
		req := exchange{"actions/" + name, args, `{"state":"confirmation_required","request_id":"0123456789abcdef0123456789abcdef"}`}
		check(call(name, args, "", req), fmt.Sprintf(`{"state":"confirmation_required","url":"%s/device-review?request=0123456789abcdef0123456789abcdef"}`, server.URL))
	}

	const period = `"start":"2026-12-02T00:00:00Z","end":"2026-12-03T00:00:00Z","key_id":55`
	const row = `{"id":7,"time":"2026-12-02T17:00:00Z","key_id":55,"group_id":9,"model":"demo","endpoint":"/v1/chat/completions","input":10,"output":2,"cache_read":1,"cache_write":2,"total_cost":0.19,"actual_cost":0.12}`
	records := func(purpose string) exchange {
		return exchange{"actions/records", `{` + period + `,"page":1,"purpose":"` + purpose + `"}`, `{"total":1,"rows":[` + row + `]}`}
	}
	check(call("records", `{`+period+`}`, "", records("query")), `{"currency":"USD","period":"[start,end)","day_timezone":"Asia/Shanghai","filters":{`+period+`,"page":1,"source_total":1,"more":false},"rows":[`+row+`]}`)
	baseline := exchange{"actions/records", `{"start":"2026-12-01T00:00:00Z","end":"2026-12-02T00:00:00Z","key_id":55,"page":1,"purpose":"report"}`, `{"total":0,"rows":[]}`}
	report := call("report", `{`+period+`,"group_by":"day","baseline_start":"2026-12-01T00:00:00Z","baseline_end":"2026-12-02T00:00:00Z"}`, "", records("report"), baseline)
	current, _ := report["current"].(map[string]any)
	groups, _ := current["groups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("expected a single day in report: %v", report)
	}
	group, _ := groups[0].(map[string]any)
	if group["name"] != "2026-12-03" || group["tokens"] != float64(15) || report["actual_cost_change"] != "0.12000000" {
		t.Fatalf("incorrect daily report: %v", report)
	}
	export := call("export", `{`+period+`}`, "", records("export"))
	path, ok := export["file"].(string)
	if !ok || filepath.Dir(path) != filepath.Join(dir, "exports") || export["rows"] != float64(1) {
		t.Fatalf("invalid CSV export: %v", export)
	}
	csv, err := os.ReadFile(path)
	if err != nil || string(csv) != "time,key_id,group_id,model,endpoint,input,output,cache_read,cache_write,total_cost_usd,actual_cost_usd\n2026-12-03T01:00:00+08:00,55,9,demo,/v1/chat/completions,10,2,1,2,0.19,0.12\n" {
		t.Fatalf("incorrect export: %v %s", err, csv)
	}

	const planID = "abcdef0123456789abcdef0123456789"
	planArgs := `{"key_id":55,"models":"demo"}`
	preview := call("model_probe", planArgs, "", exchange{"actions/model_probe_plan", planArgs, `{"state":"confirmation_required","plan_id":"` + planID + `","count":1,"paid_calls":0}`})
	if preview["paid_calls"] != float64(0) || preview["plan_id"] != planID {
		t.Fatal(preview)
	}
	call("model_probe", `{"confirm":"`+planID+`","key_id":55}`, "invalid_arguments")
	verified := call("model_probe", `{"confirm":"`+planID+`"}`, "", exchange{"actions/model_probe_run", `{"confirm":"` + planID + `","index":0}`, `{"index":0,"count":1,"state":"probe_succeeded","model":"demo","key_id":55,"billable_call_verified":true}`})
	if verified["verified_models"] != float64(1) {
		t.Fatal(verified)
	}
	call("chat", chat, "empty_completion", exchange{"actions/chat", chat, `{"content":"   ","model":"demo"}`})
	check(call("revoke", "{}", "", exchange{"revoke", "client_id=subqcl&token=" + testToken("r"), `{"revoked":true}`}), `{"state":"revoked"}`)
	check(call("status", "{}", ""), unauthorized)
	if got := call("update_notice", `{"action":"current"}`, ""); got["version"] != packageVersion {
		t.Fatal(got)
	}
	call("update_notice", `{"action":"install"}`, "invalid_arguments")
	call("models", `{"key_id":55}`, "login_required")
	if _, err := os.Stat(filepath.Join(dir, "session.json")); !os.IsNotExist(err) {
		t.Fatal("session not removed")
	}
	for name, called := range covered {
		if !called {
			t.Errorf("no successful stdio call for %s", name)
		}
	}
}
