package main

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// Resolve only reviewed spellings. Never turn a typo into a write.
func cliAliases(args []string) []string {
	if len(args) == 0 {
		return args
	}
	switch args[0] {
	case "gateway_connect", "gateway_verify", "gateway_disconnect", "gateway_remember", "backup_list", "gateway_doctor":
		return append(strings.SplitN(args[0], "_", 2), args[1:]...)
	}
	if len(args) > 1 {
		alias := args[0] + "_" + args[1]
		if _, ok := commands[alias]; ok && !strings.HasPrefix(alias, "login_") && args[0] != "gateway" && args[0] != "admin" {
			return append([]string{alias}, args[2:]...)
		}
	}
	return args
}

func (a app) localHelp(args []string) (result, bool) {
	if len(args) < 2 || args[len(args)-1] != "--help" {
		return nil, false
	}
	args = cliAliases(args)
	if args[0] == "gateway" && len(args) > 3 {
		args = []string{args[0], args[1], "--help"}
	}
	key := strings.Join(args[:len(args)-1], " ")
	switch key {
	case "gateway doctor":
		return a.help("gateway_status", commands["gateway_status"]), true
	case "permissions":
		return a.help("status", commands["status"]), true
	case "gateway connect", "gateway check", "gateway verify":
		h := a.help("gateway_check", commands["gateway_check"])
		h["command"] = key
		h["flags"] = strings.Replace(h["flags"].(string), "gateway_check", key, 1)
		h["syntax"] = strings.Replace(h["syntax"].(string), "gateway_check", key, 1)
		h["mutating"] = key == "gateway connect"
		if key == "gateway connect" {
			h["description"] = "新增直连需 --mode direct --target CLIENT --key-id ID --model MODEL。仅写配置加 --skip-probe。--dry-run 只读检查。"
		}
		if key == "gateway verify" {
			h["description"] = "只读检查配置与恢复点是否一致。"
		}
		return h, true
	case "gateway status", "gateway rotate", "gateway diagnose", "gateway probe":
		name := strings.ReplaceAll(key, " ", "_")
		return a.help(name, commands[name]), true
	case "backup list", "rollback", "gateway disconnect", "gateway remember":
		return a.runHelpIndex(), true
	case "preflight":
		return result{"usage": a.cli() + " preflight --task TASK", "tasks": taskNames(), "writes": false}, true
	case "switch-account", "switch_account", "accounts", "accounts list", "accounts switch", "accounts revoke":
		return result{"usage": []string{"accounts list", "switch-account --new", "switch-account --account-id ID", "accounts revoke --account-id ID"}, "hint": "仅在当前站点切换，账号授权相互独立。"}, true
	case "uninstall":
		return result{"usage": "uninstall --client CLIENT [--remove-skill] [--npm-global] [--confirm]", "hint": "默认预览。--confirm 移除本站 MCP，--remove-skill 备份移走共享 Skill，--npm-global 仅移除当前 Node 中的全局包。保留授权和恢复点。"}, true
	case "skills install", "skills sync", "mcp install", "mcp repair", "mcp check":
		return result{"usage": key + " --client CLIENT", "clients": localClients}, true
	}
	return nil, false
}

func (a app) runHelpIndex() result {
	return result{"usage": []string{"gateway status", "gateway rotate '<json>' [--wait]", "gateway diagnose <target> [backup_id]", "gateway probe <target> [backup_id] [--wait]", "gateway connect '<json>' [--wait]", "gateway verify ['<json>']", "gateway disconnect --target <client>", "gateway remember <target> direct|ccswitch|manual|clear", "gateway check '<json>'", "backup list", "rollback [--target client | --id backup_id]"}}
}

func valuesFor(name, key string) []string {
	switch key {
	case "mode":
		return []string{"direct", "ccswitch", "manual"}
	case "target":
		if name == "gateway_check" {
			choices := slices.Concat([]string{"auto", "env", "project", "codex-desktop", "cursor", "windsurf", "vscode", "qoder-cli", "codebuddy-cli"}, guidedClients)
			for client := range agentProtocols {
				choices = append(choices, client)
			}
			slices.Sort(choices)
			return slices.Compact(choices)
		}
		if name == "key_configure" {
			return []string{"workbuddy", "claude", "codex", "codex-desktop", "opencode", "project", "env"}
		}
	case "kind":
		if name == "billing" {
			return []string{"summary", "entries", "breakdown"}
		}
	case "group_by":
		if name == "billing" || name == "billing_export" {
			return []string{"model", "group", "day", "model_group", "day_model", "day_group", "day_model_group"}
		}
	case "billing_type":
		return []string{"balance", "subscription", "cash", "credit"}
	case "action":
		if name == "update_notice" {
			return []string{"current", "check", "later", "skip"}
		}
	}
	return nil
}

func addFlagReference(h result, name string, s command) {
	types, required := s.parameters()
	opts := result{}
	for k, v := range types {
		opt := result{"type": v, "required": slices.Contains(required, k)}
		if hint := toolFieldHelp[k]; hint != "" {
			opt["description"] = hint
		}
		if values := valuesFor(name, k); len(values) > 0 {
			opt["allowed"] = values
		}
		if v == "boolean" {
			flag := "--" + strings.ReplaceAll(k, "_", "-")
			opt["forms"] = []string{flag, flag + "=true", flag + " false"}
		}
		opts["--"+strings.ReplaceAll(k, "_", "-")] = opt
	}
	if len(opts) > 0 {
		h["flag_options"] = opts
	}
	switch name {
	case "gateway_check":
		h["required_if"] = result{"direct": []string{"key_id", "model"}, "ccswitch": []string{"key_id", "model"}}
	case "billing_export":
		h["exclusive"] = "export_id 仅用于续查，不与筛选条件混用。"
	case "gateway_probe":
		h["use_for"] = "已配置的单个客户端条目，按恢复点实测。"
	case "model_probe":
		h["use_for"] = "按 Key 和模型批量预览，确认 plan_id 后才执行。"
	}
}

type argumentIssue struct{ detail result }

func (*argumentIssue) Error() string { return "invalid_arguments" }
func (*argumentIssue) Unwrap() error { return problem("invalid_arguments") }

func issue(field, reason string, allowed ...string) error {
	d := result{"field": field, "reason": reason, "next_action": "correct_arguments"}
	if len(allowed) > 0 {
		d["allowed"] = allowed
	}
	return &argumentIssue{detail: d}
}

// Use only trusted field names and constants in diagnostics, never raw argument values.
func (a app) explainArguments(original []string) error {
	args := cliAliases(original)
	if len(args) == 0 {
		return issue("command", "missing")
	}
	name := commandName(args)
	tail := args[1:]
	if len(args) > 1 && args[0] == "gateway" {
		switch args[1] {
		case "connect", "check", "verify":
			name = "gateway_check"
		case "rotate", "diagnose", "probe":
			name = "gateway_" + args[1]
		}
		tail = args[2:]
	} else if name != args[0] && len(tail) > 0 {
		tail = tail[1:]
	}
	spec, ok := commands[name]
	if _, shortcut, rest, found := resolveAdminShortcut(args); found {
		spec, tail, ok = shortcut, rest, true
	}
	if !ok {
		err := issue("command", "unknown_or_unavailable")
		suggest(err, name, commandNames(false))
		return err
	}
	vals, err := spec.detailedArguments(tail)
	if err != nil {
		return err
	}
	if vals["target"] == "claude-code" {
		vals["target"] = "claude"
	}
	if err = validateChoices(name, vals); err != nil {
		return err
	}
	return issue("arguments", "invalid_combination")
}
func stringValue(x any) string { s, _ := x.(string); return s }

func unknownFlag(k string, fields map[string]string) error {
	choices := make([]string, 0, len(fields))
	for key := range fields {
		choices = append(choices, key)
	}
	slices.Sort(choices)
	err := issue("flag", "unknown_flag", choices...)
	suggest(err, k, choices)
	return err
}

func (a app) enrich(out result, name string) {
	if out["state"] == "authorized" {
		if installation, err := a.installationID(false); err == nil && installation != "" {
			out["installation_id"] = installation
		}
	}
	for _, k := range []string{"expires_at", "retry_at", "created_at", "as_of"} {
		var t time.Time
		switch v := out[k].(type) {
		case int64:
			t = time.Unix(v, 0)
		case float64:
			t = time.Unix(int64(v), 0)
		case json.Number:
			n, e := v.Int64()
			if e == nil {
				t = time.Unix(n, 0)
			}
		case string:
			t, _ = time.Parse(time.RFC3339Nano, v)
		}
		if !t.IsZero() {
			out[k+"_local"] = t.Local().Format(time.RFC3339)
		}
	}
	if c, ok := out["connection"].(result); ok {
		a.enrich(c, "login")
		if c["next_action"] != nil {
			out["next_action"] = c["next_action"]
		}
	}
	if out["state"] == "sensitive_access_required" && strings.HasPrefix(stringValue(out["manage"]), "/profile/devices#sensitive-") {
		out["manage"] = a.site + stringValue(out["manage"])
	}
	if out["test_state"] == "skipped" && out["backup_id"] != nil && out["target"] != nil {
		out["test_action"] = result{"tool": "gateway_probe", "target": out["target"], "backup_id": out["backup_id"], "chargeable": true, "requires_user_request": true}
	}
	if data, ok := out["data"].([]any); ok {
		out["returned_count"] = len(data)
	}
	if data, ok := out["data"].(map[string]any); ok {
		if rows, ok := data["items"].([]any); ok {
			out["returned_count"] = len(rows)
		}
	}
	if rows, ok := out["backups"].([]result); ok {
		for _, row := range rows {
			a.enrich(row, "backup")
		}
	}
	if name == "billing_export" && out["export_id"] != nil && out["next_action"] == "check_export" {
		id := stringValue(out["export_id"])
		if len(id) == 36 && strings.Trim(id, "0123456789abcdefABCDEF-") == "" {
			out["resume_command"] = a.cli() + " billing export --export-id " + id + " --wait"
		}
	}
}

// Suggest only a known name within two edits and never echo unknown input.
func suggest(err error, typed string, candidates []string) {
	if len(typed) > 48 || len(typed) < 3 {
		return
	}
	best, score := "", 3
	for _, c := range candidates {
		if len(c) > len(typed)+2 || len(typed) > len(c)+2 {
			continue
		}
		d := make([]int, len(c)+1)
		for i := range d {
			d[i] = i
		}
		for i := 0; i < len(typed); i++ {
			prev := d[0]
			d[0] = i + 1
			for j := 1; j < len(d); j++ {
				cost := 1
				if typed[i] == c[j-1] {
					cost = 0
				}
				prev, d[j] = d[j], min(d[j]+1, d[j-1]+1, prev+cost)
			}
		}
		if n := d[len(c)]; n < score {
			score, best = n, c
		}
	}
	if best != "" && score > 0 {
		err.(*argumentIssue).detail["did_you_mean"] = best
	}
}

func validateChoices(name string, in result) error {
	if name == "gateway_check" {
		target := stringValue(in["target"])
		if target != "auto" && gatewayMethods(target) == nil {
			return issue("target", "unsupported_target", valuesFor(name, "target")...)
		}
		mode := stringValue(in["mode"])
		if mode != "" && target != "auto" && !slices.Contains(gatewayMethods(target), mode) {
			return issue("mode", "unsupported_mode", gatewayMethods(target)...)
		}
		if mode == "direct" || mode == "ccswitch" {
			for _, key := range []string{"key_id", "model"} {
				if in[key] == nil {
					return issue(key, "required_for_mode")
				}
			}
		}
	}
	if name == "billing" || name == "billing_export" {
		for _, key := range []string{"kind", "group_by", "billing_type"} {
			if v := stringValue(in[key]); v != "" && !slices.Contains(valuesFor(name, key), v) {
				return issue(key, "invalid_choice", valuesFor(name, key)...)
			}
		}
		if in["export_id"] != nil && len(in) > 1 {
			return issue("export_id", "exclusive")
		}
	}
	return nil
}
