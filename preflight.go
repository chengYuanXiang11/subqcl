package main

import (
	"slices"
	"strings"
)

type taskSpec struct {
	command  string
	requires []string
	paid     bool
}

var tasks = map[string]taskSpec{
	"connect":         {"key_configure", []string{"key_module"}, true},
	"configure_only":  {"key_configure", []string{"key_module"}, false},
	"test_connection": {"gateway_probe", []string{"key_module"}, true},
	"regression":      {"model_probe", []string{"paid_chat"}, true},
	"billing_export":  {"billing_export", []string{"finance", "usage"}, false},
	"admin_read":      {"admin_execute", []string{"admin"}, false},
	"admin_write":     {"admin_execute", []string{"admin", "admin_access"}, false},
	"key_create":      {"key_create", []string{"key_module"}, false},
	"chat":            {"chat", []string{"paid_chat"}, true},
}

func taskNames() []string {
	names := make([]string, 0, len(tasks))
	for k := range tasks {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

func (a app) preflight(args []string) (result, error) {
	if len(args) != 2 || args[0] != "--task" {
		return nil, issue("task", "required", taskNames()...)
	}
	task := args[1]
	if _, ok := tasks[task]; !ok {
		return nil, issue("task", "invalid_choice", taskNames()...)
	}
	st, err := a.run([]string{"status"})
	if err != nil || st["state"] == "authorization_pending" {
		return st, err
	}
	return a.taskAccess(task, st), nil
}

func (a app) sensitiveURL(device string) string {
	base := a.site + "/profile/devices"
	if !idPattern.MatchString(device) {
		return base
	}
	return base + "#sensitive-" + device
}

func (a app) taskAccess(task string, st result) result {
	spec := tasks[task]
	out := result{"task": task, "site": a.site, "tool": spec.command, "chargeable": spec.paid, "writes": false, "authenticated": st["state"] == "authorized", "sensitive_access": st["sensitive_access"] == true, "state": "ready", "next_action": "review_inputs"}
	if st["state"] != "authorized" {
		out["state"] = "login_required"
		out["next_action"] = "login"
		return out
	}
	for _, k := range []string{"device", "account_id", "role", "expires_at"} {
		if v, ok := st[k]; ok {
			out[k] = v
		}
	}
	req := slices.Clone(spec.requires)
	if task == "admin_read" && st["admin_read"] != true {
		req = append(req, "admin_access")
	}
	if task == "billing_export" && st["two_level"] == true {
		req = append(req, "sensitive_access")
	}
	scope, _ := st["scope"].([]string)
	missing := []string{}
	for _, k := range req {
		if k == "admin" {
			if st["role"] != "admin" {
				out["state"] = "admin_required"
				out["next_action"] = "switch_account"
				return out
			}
			continue
		}
		if k == "finance" && st["is_partner"] == true {
			out["state"] = "insufficient_scope"
			out["next_action"] = "stop"
			return out
		}
		if st[k] == true || slices.Contains(scope, k) {
			continue
		}
		if st["two_level"] == true && (k == "admin_access" || k == "key_module" || k == "paid_chat") {
			k = "sensitive_access"
		}
		if !slices.Contains(missing, k) {
			missing = append(missing, k)
		}
	}
	out["missing"] = missing
	if len(missing) > 0 {
		out["state"] = "permission_required"
		out["next_action"] = "authorize_sensitive"
		out["manage"] = st["manage"]
		if out["manage"] == nil {
			out["manage"] = a.sensitiveURL(stringValue(st["device"]))
		}
		if slices.Contains(missing, "finance") || slices.Contains(missing, "usage") {
			out["next_action"] = "review_login_scope"
		}
		return out
	}
	switch task {
	case "regression":
		out["next_action"] = "preview_then_confirm"
	case "configure_only":
		out["skip_probe"] = true
	case "test_connection":
		out["next_action"] = "select_snapshot"
		out["hint"] = "从 gateway_status 选择该模型的 backup_id。用户明确要求后才实测一次。"
	case "admin_write":
		out["next_action"] = "preview"
	case "admin_read":
		out["hint"] = "未授权敏感操作时仅可查看脱敏列表和汇总。"
	}
	return out
}

// Select top-level keys only. Never mask a pending approval, failure or warning.
func extractFields(args []string) ([]string, []string, error) {
	var fields []string
	out := []string{}
	for i := 0; i < len(args); i++ {
		k, v, inline := strings.Cut(args[i], "=")
		if k != "--fields" {
			out = append(out, args[i])
			continue
		}
		if fields != nil {
			return nil, nil, problem("invalid_arguments")
		}
		if !inline {
			i++
			if i >= len(args) {
				return nil, nil, problem("invalid_arguments")
			}
			v = args[i]
		}
		fields = strings.Split(v, ",")
		for _, field := range fields {
			if field == "" || len(field) > 64 || strings.Trim(field, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_0123456789") != "" {
				return nil, nil, problem("invalid_arguments")
			}
		}
	}
	return out, fields, nil
}
func projectFields(data result, fields []string) result {
	if len(fields) == 0 || data["state"] == "authorization_pending" || data["connection"] != nil {
		return data
	}
	out := result{}
	for _, k := range []string{"state", "error", "hint", "next_action", "site", "partial", "warning_codes", "coverage", "meta", "manage", "url", "retry", "export_id", "poll_error", "warning_code", "request_id", "status", "plan_id", "test_state", "backup_id", "restore_file", "changed", "sensitive_access", "runtime_verified"} {
		if v, ok := data[k]; ok {
			out[k] = v
		}
	}
	missing := []string{}
	for _, k := range fields {
		if v, ok := data[k]; ok {
			out[k] = v
		} else {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		out["missing_field_count"] = len(missing)
	}
	return out
}
