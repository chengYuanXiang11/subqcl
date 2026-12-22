package main

import (
	"context"
	"encoding/json"
	"os"
	"time"
)

type approval struct {
	Previous  int64   `json:"previous_key_id"`
	Binding   string  `json:"binding"`
	GroupName string  `json:"group_name"`
	Group     int64   `json:"group_id"`
	ID        int64   `json:"key_id"`
	Name      string  `json:"name"`
	RequestID string  `json:"request_id"`
	Purpose   string  `json:"purpose"`
	Target    string  `json:"target"`
	Model     string  `json:"model"`
	State     string  `json:"state"`
	Until     int64   `json:"until"`
	Estimate  float64 `json:"estimated_usd"`
}

func (a app) pendingApproval(r approval) result {
	label := "打开 TOK 授权页面"
	hint := "请在网页核对设备和模型，点击「允许一次」。展示链接后立即运行 wait_command，网页确认后自动继续。聊天回复不能授权。"
	if r.Purpose == "rotate" {
		label = "打开 TOK 密钥更新授权页"
	}
	if r.Purpose == "probe" {
		label = "确认一次付费连通性测试"
		hint = "本次只申请一次付费测试，不开放长期权限。展示链接和预估费用后运行 wait_command 等待，禁止重复测试。"
	}
	return result{"state": "confirmation_required", "request_id": r.RequestID, "purpose": r.Purpose, "previous_key_id": r.Previous, "key_id": r.ID, "name": r.Name, "key_name": r.Name, "group_id": r.Group, "group_name": r.GroupName, "model": r.Model, "target": r.Target, "expires_at": r.Until, "url": a.site + "/profile/devices#" + r.RequestID, "link_label": label, "wait_command": "subqcl gateway wait " + r.RequestID, "estimated_usd": r.Estimate, "hint": hint}
}

// Each poll acquires and releases its own session lock. A user can revoke
// or cancel during the wait, and a stale link can never open another request.
func (a app) waitApproval(id string) (result, error) {
	if !idPattern.MatchString(id) {
		return nil, problem("invalid_arguments")
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	a.ctx = ctx
	for {
		data, err := a.run([]string{"approval_status", `{"request_id":"` + id + `"}`})
		if err != nil {
			return nil, err
		}
		until := time.Unix(data["expires_at"].(int64), 0)
		if !time.Now().Before(until) {
			return nil, problem("configuration_expired")
		}
		switch data["state"] {
		case "denied":
			return nil, problem("configuration_denied")
		case "approved":
			if data["target"] == "project" && data["purpose"] != "rotate" {
				dir, e := projectDir()
				if e != nil || data["binding"] != digest([]byte(dir)) {
					return nil, problem("configuration_changed")
				}
			}
			cmd := "key_configure"
			in := result{"request_id": id, "target": data["target"]}
			if data["purpose"] == "rotate" {
				cmd = "gateway_rotate"
				in["key_id"] = data["key_id"]
				in["backup_id"] = data["binding"]
			} else if data["purpose"] == "probe" {
				cmd = "gateway_probe"
				backup, _ := data["binding"].(string)
				if !idPattern.MatchString(backup) {
					return nil, protocol
				}
				in["backup_id"] = backup
			} else {
				in["key_id"] = data["key_id"]
				if data["model"] != "" {
					in["model"] = data["model"]
				}
			}
			b, _ := json.Marshal(in)
			return a.run([]string{cmd, string(b)})
		}
		select {
		case <-ctx.Done():
			return nil, problem("wait_interrupted")
		case <-time.After(min(3*time.Second, time.Until(until))):
		}
	}
}

// Use the active client file only after checking its recorded path and digest.
// Never inspect shell profiles, alternate accounts or other client credentials.
func (a app) connectionFromSnapshot(op string, in result, s *session) (result, error) {
	target, _ := in["target"].(string)
	backup, _ := in["backup_id"].(string)
	request, _ := in["request_id"].(string)
	if agentProtocols[target] == "" || !directClient(target) || backup != "" && !idPattern.MatchString(backup) || request != "" && !idPattern.MatchString(request) {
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
		action = "probe_once"
	}
	out, e := a.connection(action, target, keyID, model, digest([]byte(key)), selected.GroupID, request, selected.ID, s)
	if e != nil {
		return nil, e
	}
	out["backup_id"] = selected.ID
	out["file_verified"] = a.matchesSnapshot(*selected)
	out["entry_verified"] = true
	out["rollback"] = "subqcl rollback --id " + selected.ID
	return out, nil
}
func directClient(target string) bool {
	switch target {
	case "workbuddy", "opencode", "codex", "claude":
		return true
	}
	return false
}
func (a app) configuredKey(path, target, model string, id int64) (string, error) {
	if target == "opencode" || target == "codex" {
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
	case "opencode", "codex":
		key = string(raw)
	}
	if !safeKey.MatchString(key) {
		return "", configUnsafe
	}
	return key, nil
}

type connectionReply struct {
	Stream    bool      `json:"stream"`
	Duration  int64     `json:"duration_ms"`
	KeyName   string    `json:"key_name"`
	GroupName string    `json:"group_name"`
	Request   *approval `json:"request"`
	ID        int64     `json:"key_id"`
	Target    string    `json:"target"`
	Model     string    `json:"model"`
	State     string    `json:"state"`
	Error     string    `json:"error"`
	History   string    `json:"history"`
	Group     int64     `json:"group_id"`
	Verified  bool      `json:"billable_call_verified"`
	Tools     *bool     `json:"supports_tools"`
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
	if op == "probe_once" {
		in["binding"] = binding
	}
	if request != "" {
		in["request_id"] = request
	}
	var r connectionReply
	if err := a.call(op, in, s, &r); err != nil {
		return nil, err
	}
	if q := r.Request; q != nil {
		if op != "probe_once" || q.Binding != binding || q.Purpose != "probe" || q.ID != id || q.Target != target || q.Model != model || !idPattern.MatchString(q.RequestID) || request != "" && request != q.RequestID {
			return nil, protocol
		}
		if q.State == "denied" {
			return nil, problem("configuration_denied")
		}
		if q.State != "pending" {
			return nil, protocol
		}
		return a.pendingApproval(*q), nil
	}
	if r.ID != id || r.Model != model || r.Target != target || r.Group > 0 && group > 0 && r.Group != group {
		return nil, protocol
	}
	out := result{"target": target, "key_id": id, "model": model, "state": r.State, "runtime_verified": false, "billable_call_verified": false, "protocol": agentProtocols[target]}
	if op == "probe_once" {
		if request == "" || r.State != "probe_succeeded" && r.State != "probe_inconclusive" || r.Verified != (r.State == "probe_succeeded") {
			return nil, protocol
		}
		out["billable_call_verified"] = r.Verified
		out["retry"] = false
		out["stream"] = r.Stream
		out["duration_ms"] = r.Duration
	} else {
		if r.State != "gateway_visible" && r.State != "check_failed" || r.Verified {
			return nil, protocol
		}
		out["key_name"] = r.KeyName
		out["group_id"] = r.Group
		out["group_name"] = r.GroupName
		out["history"] = r.History
		out["events"] = r.Events
		out["window_minutes"] = 15
		out["supports_tools"] = r.Tools
		out["hint"] = "仅限这把密钥和该模型的近期记录，不能证明当前客户端已加载。没有记录不等于未发生请求或费用。卡住时先停止当前轮次，再用新会话排查。"
	}
	if r.Error != "" {
		out["error"] = r.Error
	}
	return out, nil
}
