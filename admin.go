package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// These aliases are conveniences. The site owns contracts, authorization and results.
var adminAliases = map[string]struct{ op, fields, dest string }{
	"users list":    {"users.list", "search page:int page_size:int status role", "query"},
	"users get":     {"users.get", "!id:int", "path"},
	"users create":  {"users.create", "!email username", "body"},
	"users update":  {"users.update", "!id:int username status concurrency:int", "body"},
	"users credit":  {"users.credit", "!id:int !balance:number", "body"},
	"users enable":  {"users.update", "!id:int", "body"},
	"users disable": {"users.update", "!id:int", "body"},
	"groups list":   {"groups.list", "search page:int page_size:int", "query"},
	"orders list":   {"orders.list", "page:int page_size:int status user_id:int", "query"},
	"dashboard":     {"dashboard", "", "query"},
	"ops status":    {"ops.status", "", "query"},
}

func resolveAdminShortcut(args []string) (string, command, []string, bool) {
	if len(args) < 2 || args[0] != "admin" {
		return "", command{}, nil, false
	}
	key, rest := args[1], args[2:]
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "--") {
		if _, ok := adminAliases[key+" "+rest[0]]; ok {
			key, rest = key+" "+rest[0], rest[1:]
		}
	}
	alias, ok := adminAliases[key]
	return key, command{fields: alias.fields + " preview:boolean request_id"}, rest, ok
}

func adminShortcut(args []string) ([]string, error) {
	key, spec, rest, ok := resolveAdminShortcut(args)
	if !ok {
		return args, nil
	}
	alias := adminAliases[key]
	if len(rest) == 1 && rest[0] == "--help" {
		return []string{"admin_catalog", "--operation", alias.op}, nil
	}
	values, err := spec.arguments(rest)
	if err != nil {
		return nil, err
	}
	out := result{"operation": alias.op}
	for _, k := range []string{"preview", "request_id"} {
		if v, found := values[k]; found {
			out[k] = v
			delete(values, k)
		}
	}
	params := result{alias.dest: values}
	switch key {
	case "users enable":
		values["status"] = "active"
	case "users disable":
		values["status"] = "disabled"
	}
	if alias.op == "users.update" || alias.op == "users.credit" {
		params["path"] = result{"id": values["id"]}
		delete(values, "id")
		if len(values) == 0 {
			return nil, problem("invalid_arguments")
		}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	out["params"] = string(raw)
	b, err := json.Marshal(out)
	return []string{"admin_execute", string(b)}, err
}

func adminNames() []string {
	list := []string{"admin catalog", "admin execute"}
	for k := range adminAliases {
		list = append(list, "admin "+k)
	}
	sort.Strings(list)
	return list
}

func adminTool(name string) bool { return strings.HasPrefix(name, "admin_") }
func publicToolCount() int {
	n := 0
	for name := range commands {
		if !adminTool(name) {
			n++
		}
	}
	return n
}

// Never start or resume pairing during discovery. Fail closed on stale or unavailable identity.
func (a app) adminVisible() bool {
	s, err := a.load()
	if err != nil || s.Access == "" || s.Expires <= time.Now().Unix() {
		return false
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	a.ctx = ctx
	a.expectedDevice = s.grantID()
	me, err := a.runRead("me", nil, false)
	return err == nil && me["role"] == "admin"
}

func (a app) filterTools(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		res, err := next(ctx, method, req)
		list, ok := res.(*mcp.ListToolsResult)
		if err != nil || !ok || method != "tools/list" {
			return res, err
		}
		client := a
		client.ctx = ctx
		if client.adminVisible() {
			return list, nil
		}
		copyList := *list
		copyList.Tools = make([]*mcp.Tool, 0, len(list.Tools))
		for _, tool := range list.Tools {
			if !adminTool(tool.Name) {
				copyList.Tools = append(copyList.Tools, tool)
			}
		}
		return &copyList, nil
	}
}

func adminHelp(a app) (result, error) {
	if !a.adminVisible() {
		return nil, problem("admin_required")
	}
	return result{"commands": adminNames(), "hint": fmt.Sprintf("用 %s admin catalog --search 关键词 或 --operation 操作名核对当前站点接口。", a.cli())}, nil
}
