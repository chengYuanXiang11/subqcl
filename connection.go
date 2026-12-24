package main

import (
	"context"
	"encoding/json"
	"os"
	"time"
)

// Wait only on explicit interactive --wait. Each check releases the file
// lock. A different device can never inherit a pending local command.
func (a app) runWithModuleWait(args []string) (result, error) {
	out, err := a.run(args)
	sensitive := err == problem("sensitive_access_required")
	if !sensitive && (err != nil || out["state"] != "module_required") {
		return out, err
	}
	id, _ := out["device"].(string)
	if sensitive {
		// Only the explicit permission denial is safe to resume. In particular,
		// never replay a successful write whose optional test was skipped.
		out = a.userError(commandName(args), out, err)
		out["state"] = "sensitive_access_required"
	}
	if a.loginProgress == nil || !idPattern.MatchString(id) || json.NewEncoder(a.loginProgress).Encode(out) != nil {
		return nil, problem("handoff_failed")
	}
	a.expectedDevice = id
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return nil, problem("module_wait_ended")
		case <-time.After(3 * time.Second):
		}
		status, e := a.run([]string{"status"})
		if e != nil {
			return nil, e
		}
		if status["state"] != "authorized" || status["manage"] != a.sensitiveURL(id) {
			return nil, problem("device_changed")
		}
		if ctx.Err() != nil {
			return nil, problem("module_wait_ended")
		}
		if sensitive && status["sensitive_access"] == true || !sensitive && status["key_module"] == true {
			return a.run(args)
		}
	}
}

// Use the active client file only after checking its recorded path and digest.
// Never inspect shell profiles, alternate accounts or other client credentials.
func (a app) connectionFromSnapshot(op string, in result, s *session) (result, error) {
	target, _ := in["target"].(string)
	backup, _ := in["backup_id"].(string)
	request, _ := in["operation_id"].(string)
	if protocolFor(target) == "" || !directClient(target) || backup != "" && !idPattern.MatchString(backup) || request != "" && !idPattern.MatchString(request) {
		return nil, problem("invalid_arguments")
	}
	list, e := a.snapshots()
	if e != nil {
		return nil, e
	}
	var selected *snapshot
	var hadTarget bool
	firstModel := ""
	for i := range list {
		rec := &list[i]
		if rec.Target != target || rec.Site != a.site || rec.State != "active" || backup != "" && rec.ID != backup {
			continue
		}
		if backup == "" && target == "workbuddy" && hadTarget && firstModel != rec.Model {
			return nil, problem("snapshot_ambiguous")
		}
		firstModel = rec.Model
		hadTarget = true
		if backup == "" && !a.matchesSnapshot(*rec) {
			continue
		}
		if selected != nil {
			return nil, problem("snapshot_ambiguous")
		}
		selected = rec
	}
	if selected == nil && hadTarget {
		return nil, problem("configuration_changed")
	}
	if selected == nil {
		return nil, problem("snapshot_required")
	}
	keyID, model := selected.KeyID, selected.Model
	home, e := os.UserHomeDir()
	if e != nil || keyID <= 0 || !modelID.MatchString(model) {
		return nil, problem("configuration_changed")
	}
	path, e := a.targetPath(home, keyID, target)
	if e != nil || path != selected.ConfigPath {
		return nil, problem("configuration_changed")
	}
	bound := false
	for _, f := range selected.Files {
		if f.Path == path {
			bound = true
		} else if f.Path != selected.Token {
			return nil, configUnsafe
		}
	}
	if !bound || !a.matchesTarget(*selected) {
		return nil, problem("configuration_changed")
	}
	a.selectedToken = selected.Token
	if e = a.directPreview(keyID, target, model, result{}, nil); e != nil {
		return nil, e
	}
	key, err := a.configuredKey(path, target, model, keyID)
	if err != nil {
		return nil, err
	}
	if !a.matchesTarget(*selected) {
		return nil, problem("configuration_changed")
	}
	action := "connection_check"
	if op == "gateway_probe" {
		action = "probe_module"
	}
	out, e := a.connection(action, target, keyID, model, digest([]byte(key)), selected.GroupID, request, selected.ID, s)
	if e != nil {
		return nil, e
	}
	out["backup_id"] = selected.ID
	out["file_verified"] = a.matchesSnapshot(*selected)
	out["entry_verified"] = true
	out["configuration_summary"] = entrySummary(out["file_verified"] == true, true)
	out["rollback"] = a.cli() + " rollback --id " + selected.ID
	return out, nil
}
func directClient(target string) bool {
	switch target {
	case "workbuddy", "opencode", "codex", "codex-desktop", "claude":
		return true
	}
	return false
}
func (a app) configuredKey(path, target, model string, id int64) (string, error) {
	if target == "opencode" || isCodex(target) {
		path = a.clientToken(id, target, path)
	}
	raw, info, e := readConfig(path)
	if e != nil || info == nil || !private(info) {
		return "", configUnsafe
	}
	var key string
	switch target {
	case "workbuddy":
		var list []struct {
			ID, APIKey, URL, Vendor string
			UseCustomProtocol       bool
		}
		if json.Unmarshal(raw, &list) != nil {
			return "", configUnsafe
		}
		for _, m := range list {
			if m.ID != model {
				continue
			}
			if key != "" || m.UseCustomProtocol || m.Vendor != "Custom" || m.URL != a.site+"/v1/chat/completions" {
				return "", configConflict
			}
			key = m.APIKey
		}
	case "claude":
		var cfg struct{ Env map[string]string }
		if json.Unmarshal(raw, &cfg) != nil || cfg.Env["ANTHROPIC_BASE_URL"] != a.site || cfg.Env["ANTHROPIC_MODEL"] != model {
			return "", configConflict
		}
		key = cfg.Env["ANTHROPIC_AUTH_TOKEN"]
	case "opencode", "codex", "codex-desktop":
		key = string(raw)
	}
	if !safeKey.MatchString(key) {
		return "", configUnsafe
	}
	return key, nil
}

type connectionReply struct {
	Response  string           `json:"response"`
	Usage     map[string]int64 `json:"usage"`
	Stream    bool             `json:"stream"`
	Duration  int64            `json:"duration_ms"`
	KeyName   string           `json:"key_name"`
	GroupName string           `json:"group_name"`
	Estimate  float64          `json:"estimated_usd"`
	ID        int64            `json:"key_id"`
	Target    string           `json:"target"`
	Model     string           `json:"model"`
	State     string           `json:"state"`
	Error     string           `json:"error"`
	History   string           `json:"history"`
	Group     int64            `json:"group_id"`
	Verified  bool             `json:"billable_call_verified"`
	Tools     *bool            `json:"supports_tools"`
	Events    []struct {
		Time     time.Time `json:"time"`
		Outcome  string    `json:"outcome"`
		Status   int       `json:"status,omitempty"`
		Phase    string    `json:"phase,omitempty"`
		Stream   bool      `json:"stream"`
		Duration *int      `json:"duration_ms"`
		First    *int      `json:"first_token_ms"`
	} `json:"events"`
}

func (a app) connection(op, target string, id int64, model, proof string, group int64, request, binding string, s *session) (result, error) {
	in := result{"key_id": id, "target": target, "model": model, "credential_digest": proof, "group_id": group}
	if op == "probe_module" {
		in["binding"] = binding
	}
	if request != "" {
		in["request_id"] = request
	}
	var r connectionReply
	if err := a.call(op, in, s, &r); err != nil {
		return nil, err
	}
	if r.ID != id || r.Model != model || r.Target != target || r.Group > 0 && group > 0 && r.Group != group {
		return nil, protocol
	}
	out := result{"target": target, "key_id": id, "model": model, "state": r.State, "runtime_verified": false, "billable_call_verified": false, "protocol": protocolFor(target)}
	if op == "probe_module" {
		if r.State != "probe_succeeded" && r.State != "probe_inconclusive" || r.Verified != (r.State == "probe_succeeded") {
			return nil, protocol
		}
		out["billable_call_verified"] = r.Verified
		out["estimated_usd"] = r.Estimate
		out["retry"] = false
		out["stream"] = r.Stream
		out["duration_ms"] = r.Duration
		if r.Verified && r.Response == "OK" {
			out["response"] = "OK"
		}
		if len(r.Usage) > 0 {
			out["usage"] = r.Usage
		}
	} else {
		if r.State != "gateway_visible" && r.State != "check_failed" || r.Verified {
			return nil, protocol
		}
		out["display_name"] = modelLabel(model, r.KeyName)
		out["key_name"] = safeLabel(r.KeyName)
		out["group_id"] = r.Group
		out["group_name"] = r.GroupName
		out["history"] = r.History
		out["events"] = r.Events
		out["window_minutes"] = 15
		out["supports_tools"] = r.Tools
		out["hint"] = "仅限这把密钥和该模型的近期记录，不能证明当前客户端已加载。没有记录不等于未发生请求或费用。卡住时先停止当前轮次，再用新会话排查。"
	}
	if r.History == "recent_matches" && len(r.Events) > 0 {
		out["last_outcome"] = r.Events[0].Outcome
		failures := 0
		for _, v := range r.Events {
			if v.Status != 502 || v.Phase != "upstream" {
				break
			}
			failures++
		}
		if failures > 0 {
			out["consecutive_upstream_502"] = failures
			out["hint"] = "网关记录显示上游返回 502。模型可见不代表可用。保留当前密钥，核对事件时间和上游日志，不自动重试、换钥或重新授权。"
		}
	}
	if r.Error != "" {
		out["error"] = r.Error
	}
	return out, nil
}
