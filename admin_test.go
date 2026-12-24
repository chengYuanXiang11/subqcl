package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAdminAliasesAndPublicReference(t *testing.T) {
	for _, name := range commandNames(false) {
		if strings.HasPrefix(name, "admin") {
			t.Fatal(name)
		}
	}
	docs := app{}.reference()["commands"].(result)
	for k := range docs {
		if adminTool(k) {
			t.Fatal(k)
		}
	}
	for _, tc := range []struct{ args, op, params string }{
		{"users list --search demo --page 2", "users.list", `{"query":{"page":2,"search":"demo"}}`},
		{"users create --email demo@example.org", "users.create", `{"body":{"email":"demo@example.org"}}`},
		{"users update --id 12 --status disabled", "users.update", `{"body":{"status":"disabled"},"path":{"id":12}}`},
		{"users get --id 17", "users.get", `{"path":{"id":17}}`},
		{"orders list --user-id 4", "orders.list", `{"query":{"user_id":4}}`},
		{"ops status", "ops.status", `{"query":{}}`},
	} {
		args, err := normalizeCommands(strings.Fields("admin " + tc.args + " --preview"))
		if err != nil || args[0] != "admin_execute" {
			t.Fatal(args, err)
		}
		var x result
		if json.Unmarshal([]byte(args[1]), &x) != nil || x["preview"] != true || x["operation"] != tc.op || x["params"] != tc.params {
			t.Fatal(x)
		}
	}
	for _, raw := range []string{"admin users update --id 7", "admin users create --password secret", "admin users get --id -2"} {
		if _, err := normalizeCommands(strings.Fields(raw)); err == nil {
			t.Fatal(raw)
		}
	}
}
