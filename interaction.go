package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

var shortcuts = map[string]string{
	"admin execute":  "admin_execute",
	"admin catalog":  "admin_catalog",
	"models probe":   "model_probe",
	"billing export": "billing_export", "account overview": "account_overview", "models offers": "model_offers", "models compare": "model_compare",
	"gateway doctor": "gateway_status", "ccswitch status": "ccswitch_status", "ccswitch import": "gateway_check",
	"gateway check": "gateway_check", "gateway status": "gateway_status",
}

func commandName(args []string) string {
	args = cliAliases(args)
	if len(args) == 0 {
		return ""
	}
	if len(args) > 1 {
		if v := shortcuts[args[0]+" "+args[1]]; v != "" {
			return v
		}
	}
	return args[0]
}

// A dry run is always dispatched through the existing read-only check. Never
// drop an unsupported flag and accidentally fall through to a writing command.
func normalizeCommands(args []string) ([]string, error) {
	args = cliAliases(args)
	if len(args) > 0 {
		switch args[0] {
		case "admin_request", "admin_create_user", "admin_credit", "admin_enable", "admin_disable":
			return nil, problem("admin_command_removed")
		case "admin":
			if len(args) > 1 && (args[1] == "request" || args[1] == "create-user") {
				return nil, problem("admin_command_removed")
			}
		}
	}
	if len(args) < 2 {
		return args, nil
	}
	if args[0] == "admin" && shortcuts["admin "+args[1]] == "" {
		return adminShortcut(args)
	}
	alias := args[0] + " " + args[1]
	name := shortcuts[alias]
	if alias == "gateway check" || alias == "gateway status" {
		return args, nil
	}
	if alias == "gateway connect" && args[len(args)-1] == "--dry-run" {
		return append([]string{"gateway", "check"}, args[2:len(args)-1]...), nil
	}
	if name == "" {
		return args, nil
	}
	tail := args[2:]
	if len(tail) == 1 && tail[0] == "--help" && alias == "ccswitch status" {
		return []string{"gateway_status", "--help"}, nil
	}
	switch alias {
	case "billing export":
		if len(tail) > 0 && tail[len(tail)-1] == "--no-watch" {
			tail = tail[:len(tail)-1]
		}
	case "gateway doctor":
		if len(tail) > 0 {
			name = "gateway_check"
		}
	case "ccswitch import":
		if len(tail) == 1 && tail[0] == "--help" {
			break
		}
		if len(tail) > 0 && tail[len(tail)-1] == "--dry-run" {
			tail = tail[:len(tail)-1]
		}
		if len(tail) == 0 || !strings.HasPrefix(tail[0], "--") {
			return nil, problem("invalid_arguments")
		}
		tail = append([]string{"--mode", "ccswitch"}, tail...)
	}
	return append([]string{name}, tail...), nil
}

func outputArgs(args []string) ([]string, string, error) {
	format := "json"
	var out []string
	seen := false
	for i := 0; i < len(args); i++ {
		key, val, inline := strings.Cut(args[i], "=")
		if key != "--format" {
			out = append(out, args[i])
			continue
		}
		if seen {
			return nil, "", problem("invalid_arguments")
		}
		seen = true
		if !inline {
			i++
			if i == len(args) {
				return nil, "", problem("invalid_arguments")
			}
			val = args[i]
		}
		format = val
	}
	switch format {
	case "json":
	case "pretty", "table", "markdown":
		switch commandName(out) {
		case "me", "account_overview", "wallet", "balance", "status", "permissions", "usage", "model_offers", "model_compare", "quotas", "gateway_status", "gateway_check", "ccswitch_status", "billing_export", "keys", "groups", "billing", "report", "available_models", "pricing", "models", "subscriptions", "recharges", "transactions", "records":
		default:
			return nil, "", problem("invalid_arguments")
		}
	default:
		return nil, "", problem("invalid_arguments")
	}
	return out, format, nil
}

func permissionNames(scopes []string) []string {
	labels := map[string]string{"admin_read": "查看管理摘要", "admin_access": "已开放管理权限", "me": "查看账号信息", "balance": "查看账户余额", "usage": "查看用量", "records": "查看消费明细", "keys": "查看密钥摘要", "models": "查询模型和报价", "finance": "查看信用额度和充值记录", "key_module": "管理 API 密钥", "paid_chat": "通过助手发起付费对话"}
	names := []string{}
	var finance, usage bool
	for _, s := range scopes {
		if label := labels[s]; label != "" {
			names = append(names, label)
		}
		finance = finance || s == "finance"
		usage = usage || s == "usage"
	}
	if finance && usage {
		if slices.Contains(scopes, "two_level") && !slices.Contains(scopes, "sensitive_access") {
			names = append(names, "查询账户账单")
		} else {
			names = append(names, "查询和导出账户账单")
		}
	}
	return names
}

func humanError(r result) string {
	if r["state"] == "authorization_pending" {
		return pairingMessage(r)
	}
	if field, ok := r["field"].(string); ok {
		line := fmt.Sprintf("请修正参数 %s（%v）。", field, r["reason"])
		if allowed := r["allowed"]; allowed != nil {
			line += fmt.Sprintf("可选值 %v。", allowed)
		}
		if suggestion := r["did_you_mean"]; suggestion != nil {
			line += fmt.Sprintf("建议核对 %v。", suggestion)
		}
		return line
	}
	if hint, _ := r["hint"].(string); hint != "" {
		return hint
	}
	return fmt.Sprintf("操作未完成（%v）。请检查命令参数、连接和当前授权。", r["error"])
}

func displayResult(name string, r result, format string) string {
	// Local structs and JSON responses use different numeric and slice types.
	raw, _ := json.Marshal(r)
	d := map[string]any{}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if dec.Decode(&d) != nil {
		return "结果暂时无法展示。"
	}
	delete(d, "meta")
	return present(name, d, format)
}

// Never hold a credential lock while waiting. Each poll is keyed by the
// original export ID; losing the response must not resubmit a creation.
func (a app) waitExport(args []string, interval time.Duration) (result, error) {
	for _, arg := range args {
		if arg == "--wait" || arg == "--no-watch" {
			return nil, problem("invalid_arguments")
		}
	}
	out, err := a.run(args)
	if err != nil {
		return nil, err
	}
	id, _ := out["export_id"].(string)
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	a.ctx = ctx
	for out["status"] == "queued" || out["status"] == "running" {
		if id == "" {
			return nil, protocol
		}
		select {
		case <-ctx.Done():
			out["hint"] = "等待已结束。请保留任务编号，稍后仅查询原任务。"
			return out, nil
		case <-time.After(interval):
		}
		next, e := a.run([]string{"billing_export", "--export-id", id})
		if e != nil || next["export_id"] != id {
			if e != nil {
				out["poll_error"] = a.commandError("billing_export", e)["error"]
			} else {
				out["poll_error"] = protocol
			}
			out["hint"] = "未能核实导出进度，请保留原任务编号。不要重复创建。"
			out["partial"] = true
			out["next_action"] = "check_export"
			return out, nil
		}
		out = next
	}
	return out, nil
}
