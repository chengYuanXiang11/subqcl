package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	updateInterval = 24 * time.Hour
	updateSnooze   = 7 * updateInterval
	registryLatest = "https://registry.npmjs.org/subqcl/latest"
)

// Shared by CLI and local MCP for one site. Never store account or credential
// data here. The release lock is distinct from the device/session lock.
type releaseState struct {
	Attempt      int64    `json:"attempt"`
	Checked      int64    `json:"checked"`
	Latest       string   `json:"latest,omitempty"`
	Topics       []string `json:"topics,omitempty"`
	Shown        string   `json:"shown,omitempty"`
	Skipped      string   `json:"skipped,omitempty"`
	Later        string   `json:"later,omitempty"`
	Until        int64    `json:"until,omitempty"`
	Installed    string   `json:"installed,omitempty"`
	RestartShown string   `json:"restart_shown,omitempty"`
}

func (a app) editRelease(fn func(*releaseState) bool) error {
	home, err := os.UserHomeDir()
	if err != nil || a.dir != stateDir(home, a.site) {
		return storage
	}
	dir := filepath.Join(a.dir, "updates")
	if err = ensureDir(home, dir); err != nil {
		return err
	}
	unlock, err := lockDir(dir)
	if err != nil {
		return err
	}
	defer unlock()
	path := filepath.Join(dir, "stable.json")
	raw, info, err := readConfig(path)
	if err != nil {
		return err
	}
	var s releaseState
	if info != nil {
		if !private(info) || len(raw) > 8192 {
			return storage
		}
		if json.Unmarshal(raw, &s) != nil {
			s = releaseState{}
		}
	}
	if !fn(&s) {
		return nil
	}
	data, err := json.Marshal(s)
	if err != nil {
		return storage
	}
	return commitConfig(path, info, raw, data)
}

func freshUpdate(at int64, now time.Time) bool {
	return at > 0 && at <= now.Unix() && now.Sub(time.Unix(at, 0)) < updateInterval
}

// Only known tags from the public package can reach a conversation.
// Do not pass through free-form npm descriptions, executable text or URLs.
var releaseLabels = map[string]string{
	"diagnostics": "安全诊断和模型探测",
	"overview":    "账户概览", "pricing": "模型报价与比价", "setup": "客户端接入",
	"billing": "账单与导出", "updates": "更新提醒", "performance": "查询性能", "fixes": "问题修复",
}

func safeTopics(topics []string) []string {
	var selected []string
	for _, key := range topics {
		if releaseLabels[key] != "" && !slices.Contains(selected, key) {
			selected = append(selected, key)
		}
		if len(selected) == 3 {
			break
		}
	}
	return selected
}

func releaseHighlights(topics []string) []string {
	labels := safeTopics(topics)
	for i, t := range labels {
		labels[i] = releaseLabels[t]
	}
	return labels
}

func readLatest(ctx context.Context, client *http.Client) (string, []string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, registryLatest, nil)
	if err != nil {
		return "", nil, err
	}
	// Anonymous, fixed registry endpoint. Never reuse the device HTTP client.
	httpClient := *client
	httpClient.Jar = nil
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	var pkg struct {
		Name    string   `json:"name"`
		Version string   `json:"version"`
		Topics  []string `json:"tokHighlights"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if resp.StatusCode != 200 || err != nil || len(body) > 65536 || json.Unmarshal(body, &pkg) != nil || pkg.Name != "subqcl" || !releasePattern.MatchString(pkg.Version) {
		return "", nil, protocol
	}
	return pkg.Version, pkg.Topics, nil
}

func (a app) scheduleRelease(now time.Time, launch func(int64)) {
	var due bool
	err := a.editRelease(func(s *releaseState) bool {
		if freshUpdate(s.Attempt, now) || freshUpdate(s.Checked, now) {
			return false
		}
		s.Attempt = now.Unix()
		due = true
		return true
	})
	if err == nil && due {
		launch(now.Unix())
	}
}

// A short-lived, stdio-free worker can finish after the CLI exits. No daemon,
// timers or startup tasks are installed. Nothing waits on the registry.
func (a app) startReleaseWorker(at int64) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	args := append(a.scopedArgs("__refresh-stable"), strconv.FormatInt(at, 10))
	cmd := exec.Command(exe, args...)
	cmd.Dir = a.dir
	cmd.Env = []string{}
	for _, name := range []string{"HOME", "USERPROFILE", "SystemRoot", "SYSTEMROOT", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy"} {
		if v, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

func (a app) refreshRelease(at int64, client *http.Client) {
	var valid bool
	err := a.editRelease(func(s *releaseState) bool {
		valid = s.Attempt == at && s.Checked < at && time.Since(time.Unix(at, 0)) < time.Minute && at <= time.Now().Unix()
		return false
	})
	if err != nil || !valid {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	version, topics, err := readLatest(ctx, client)
	if err != nil {
		return
	}
	_ = a.editRelease(func(s *releaseState) bool {
		if s.Attempt != at || s.Checked >= at {
			return false
		}
		s.Checked = time.Now().Unix()
		s.Latest = version
		s.Topics = safeTopics(topics)
		return true
	})
}

// A separately installed current CLI can repair a stale local MCP without
// reauthorizing. Store only a verified version, not the executable path.
func (a app) recordInstalled(installed string) {
	if !releasePattern.MatchString(installed) {
		return
	}
	_ = a.editRelease(func(s *releaseState) bool {
		if s.Installed == installed {
			return false
		}
		s.Installed = installed
		s.RestartShown = ""
		return true
	})
}

func (a app) takeNotice(now time.Time, localMCP bool) result {
	var notice result
	err := a.editRelease(func(s *releaseState) bool {
		if diff, e := compareRelease(s.Installed); e == nil && diff > 0 {
			if !localMCP || s.RestartShown == s.Installed {
				return false
			}
			notice = result{"notify": true, "current": packageVersion, "latest": s.Installed, "action": "reconnect", "message": "本地 CLI 已更新，当前工具仍是旧版。请核对当前客户端的安装并重连本地 MCP 或重启客户端。"}
			s.RestartShown = s.Installed
			return true
		}
		diff, e := compareRelease(s.Latest)
		if e != nil || diff <= 0 || !freshUpdate(s.Checked, now) || s.Skipped == s.Latest || s.Shown == s.Latest || s.Later == s.Latest && s.Until > now.Unix() {
			return false
		}
		notice = result{"notify": true, "current": packageVersion, "latest": s.Latest, "action": "offer_update", "message": "TOK 助手有新版本，可在本次回答后选择更新、稍后提醒或跳过此版本。"}
		if highlights := releaseHighlights(s.Topics); len(highlights) > 0 {
			notice["highlights"] = highlights
		}
		s.Shown = s.Latest
		return true
	})
	if err != nil {
		return nil
	}
	return notice
}

func (a app) deferUpdate(action, version string, now time.Time) (result, error) {
	out := result{"changed": false}
	var valid bool
	err := a.editRelease(func(s *releaseState) bool {
		if version == "" {
			version = s.Shown
		}
		diff, e := compareRelease(version)
		if e != nil || diff <= 0 || version != s.Latest {
			return false
		}
		valid = true
		out["version"] = version
		switch action {
		case "--later":
			s.Shown = ""
			s.Skipped = ""
			s.Later = version
			s.Until = now.Add(updateSnooze).Unix()
			out["state"] = "snoozed"
			out["until"] = s.Until
		case "--skip":
			s.Skipped = version
			out["state"] = "skipped"
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, problem("invalid_arguments")
	}
	return out, nil
}

func shouldNotify(args []string) bool {
	if len(args) == 0 || slices.Contains(args, "--help") {
		return false
	}
	switch commandName(args) {
	case "permissions", "status", "account_overview", "wallet", "balance", "usage", "quotas", "model_offers", "model_compare", "models", "keys", "groups", "pricing", "available_models", "billing", "report", "subscriptions", "transactions", "recharges", "records":
		return true
	}
	return false
}

// Called once per top-level request, never for internal checks, writes,
// login handoffs, diagnostics, streaming, setup or the MCP handshake.
func (a app) runUserCommand(args []string, mcp bool) (result, error) {
	eligible := (a.site == productionSite || a.site == developmentSite || a.site == previewSite) && shouldNotify(args)
	if eligible {
		st, err := os.Lstat(a.path())
		eligible = err == nil && st.Mode().IsRegular() && private(st)
	}
	if eligible {
		a.scheduleRelease(time.Now(), a.startReleaseWorker)
	}
	data, err := a.run(args)
	if err == problem("invalid_arguments") {
		err = a.explainArguments(args)
	}
	if data != nil {
		a.enrich(data, commandName(args))
	}
	if !eligible || err != nil || data == nil || data["state"] == "not_authorized" || data["state"] == "authorization_pending" {
		return data, err
	}
	if msg := a.takeNotice(time.Now(), mcp); msg != nil {
		meta, _ := data["meta"].(map[string]any)
		if meta == nil {
			meta = map[string]any{}
			data["meta"] = meta
		}
		meta["update"] = msg
	}
	return data, nil
}

func noticeText(data result) string {
	meta, _ := data["meta"].(map[string]any)
	update, _ := meta["update"].(result)
	if update == nil {
		return ""
	}
	text := fmt.Sprintf("TOK 助手 %s → %s　%s", update["current"], update["latest"], update["message"])
	if names, ok := update["highlights"].([]string); ok {
		text += " 本次涉及" + strings.Join(names, "、") + "。"
	}
	return text
}
