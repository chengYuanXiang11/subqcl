// subqcl is a standalone public client. It only stores device-scoped grants.
// No dashboard credentials, QA configuration or browser automation are used.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"time"
)

const version = "0.12.2"

// Default site for the standalone client. Never take a credential destination from a project,
// an environment variable or the server's token response.
var origin = productionSite

type app struct {
	sessionFile    string // Optional per-site inactive account slot, never a path from input.
	sharedRead     bool   // read lock held; refresh only under an exclusive lock
	keyName        string
	expectedDevice string
	boundGroup     int64
	selectedToken  string
	switchLookup   func() string
	ctx            context.Context
	site, dir      string
	client         *http.Client
	loginProgress  io.Writer // CLI only. Never write progress to MCP stdio.
}
type problem string

func (e problem) Error() string { return string(e) }

const (
	invalid  problem = "invalid_grant"
	network  problem = "service_unavailable"
	protocol problem = "unexpected_response"
	storage  problem = "private_store_unavailable"
)

type result map[string]any
type session struct {
	Site     string
	Device   string `json:"device_code,omitempty"`
	Code     string `json:"user_code,omitempty"`
	URI      string `json:"verification_uri,omitempty"`
	Interval int64  `json:"interval,omitempty"`
	TTL      int64  `json:"expires_in,omitempty"`
	Next     int64  `json:"next,omitempty"`
	Access   string `json:"access_token,omitempty"`
	Refresh  string `json:"refresh_token,omitempty"`
	Until    int64  `json:"access_expires_at,omitempty"`
	Expires  int64  `json:"expires_at"`
}

var token = regexp.MustCompile("^[a-f0-9]{32}[.][a-zA-Z0-9_-]{43}$")
var codePattern = regexp.MustCompile("^[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$")
var idPattern = regexp.MustCompile("^[a-f0-9]{32}$")

func (a app) request(op, access string, form url.Values, out any) error {
	var req *http.Request
	var err error
	endpoint := a.site + "/api/v1/device/" + op
	if form != nil {
		form.Set("client_id", "subqcl")
		req, err = http.NewRequest("POST", endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			return protocol
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req, err = http.NewRequest("GET", endpoint, nil)
		if err != nil {
			return protocol
		}
		req.Header.Set("Authorization", "Bearer "+access)
	}
	return a.send(req, out)
}
func (a app) send(req *http.Request, out any) error {
	if a.ctx != nil {
		req = req.WithContext(a.ctx)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return network
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		if strings.Contains(req.URL.Path, "/actions/") {
			return problem("feature_not_supported")
		}
		return problem("endpoint_not_found")
	}
	if resp.StatusCode == 429 {
		return problem("rate_limited")
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return protocol
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 {
		return protocol
	}
	if resp.StatusCode != 200 {
		var fail struct {
			Error  problem `json:"error"`
			Reason string  `json:"reason"`
		}
		if json.Unmarshal(raw, &fail) == nil {
			if fail.Error == "unknown_action" && fail.Reason == "admin_client_upgrade_required" {
				return problem("admin_client_upgrade_required")
			}
			switch fail.Error {
			case "sensitive_access_required", "billing_unavailable", "rate_limited", "empty_completion", "incomplete_completion", "probe_plan_invalid", "probe_scope_too_large", "list_changed", "export_not_found", "export_expired", "key_module_required", "operation_limit", "test_not_available", "configuration_changed", "probe_budget_exceeded", "gateway_timeout", "gateway_invalid_request", "protocol_mismatch", "model_unavailable", "protocol_unverified", "capabilities_unavailable", "key_disabled", "key_expired", "key_quota_exhausted", "key_rejected", "ip_restricted", "insufficient_balance", "subscription_expired", "group_unavailable", "gateway_forbidden", "gateway_unavailable", "invalid_model_list", "pricing_unavailable", "operation_failed", "invalid_request", "admin_required", "admin_access_required", "admin_web_required", "admin_operation_pending", "operation_unavailable", "account_activation_unavailable", "admin_device_unsupported", "admin_operation_forbidden", "admin_verification_required", "admin_acknowledgement_required", "account_already_exists", "admin_client_upgrade_required", "request_id_conflict", "receipt_not_found", "target_unavailable", "unknown_action", "authorization_pending", "slow_down", "access_denied", "expired_token", "access_expired", "insufficient_scope", invalid, "verification_unavailable":
				return fail.Error
			}
		}
		return network
	}
	if json.Unmarshal(raw, out) != nil {
		return protocol
	}
	return nil
}
func (a app) path() string {
	if a.sessionFile != "" {
		return filepath.Join(a.dir, a.sessionFile)
	}
	return filepath.Join(a.dir, "session.json")
}
func (a app) load() (s session, err error) {
	info, err := os.Lstat(a.path())
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil || !info.Mode().IsRegular() || !private(info) || info.Size() > 4096 {
		return s, storage
	}
	b, err := os.ReadFile(a.path())
	if err != nil || json.Unmarshal(b, &s) != nil || s.Site != a.site || s.Expires <= 0 {
		return session{}, storage
	}
	if s.Device != "" {
		if !token.MatchString(s.Device) || !codePattern.MatchString(s.Code) || s.URI != a.site+"/devices" || s.Interval < 1 || s.Interval > 300 || s.Access != "" || s.Refresh != "" {
			return session{}, storage
		}
	} else if !token.MatchString(s.Access) || !token.MatchString(s.Refresh) {
		return session{}, storage
	}
	return s, nil
}
func (a app) save(s session) error {
	s.Site = a.site
	f, e := os.CreateTemp(a.dir, ".session-")
	if e != nil {
		return storage
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(s)
	if e == nil {
		e = f.Sync()
	}
	if f.Close() != nil || e != nil || os.Rename(f.Name(), a.path()) != nil {
		return storage
	}
	return nil
}
func (a app) revoke(value string) error {
	var confirmation struct{ Revoked bool }
	if err := a.request("revoke", "", url.Values{"token": {value}}, &confirmation); err != nil {
		return err
	}
	if !confirmation.Revoked {
		return protocol
	}
	return nil
}
func (a app) exchange(s *session) error {
	if a.sharedRead {
		return problem("access_expired")
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {s.Refresh}}
	if s.Device != "" {
		form = url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {s.Device}}
	}
	var next session
	if err := a.request("token", "", form, &next); err != nil {
		return err
	}
	if !token.MatchString(next.Access) || !token.MatchString(next.Refresh) || next.Until <= 0 || next.Expires < next.Until || next.Device != "" {
		return protocol
	}
	if err := a.save(next); err != nil {
		_ = a.revoke(next.Refresh)
		return err
	}
	*s = next
	return nil
}
func (a app) wait(s *session, unlock *func()) error {
	for {
		if s.Next >= s.Expires {
			return problem("expired_token")
		}
		ctx := a.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		(*unlock)()
		*unlock = nil
		select {
		case <-ctx.Done():
			return problem("cancelled")
		case <-time.After(time.Until(time.Unix(s.Next, 0))):
		}
		lock, e := a.sessionLock(false)
		if e != nil {
			return e
		}
		current, e := a.load()
		if e == nil && current.Site == a.site && current.Device == "" && current.grantID() == s.grantID() {
			// A concurrent status/read may have completed this exact pairing.
			*s, *unlock = current, lock
			return nil
		}
		if e != nil || current.Device != s.Device || current.Site != a.site {
			lock()
			if e != nil {
				return e
			}
			return problem("pairing_changed")
		}
		*unlock = lock
		if current.Next > s.Next {
			*s = current
			continue
		}
		*s = current
		if err := a.pollPair(s); err != nil || s.Device == "" {
			return err
		}
	}
}

// Account identity comes from the current response, never the device grant or its scopes.
type accountIdentity struct {
	AccountID   int64  `json:"account_id"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	IsPartner   bool   `json:"is_partner"`
}

func (identity accountIdentity) addTo(out result) result {
	if identity.AccountID > 0 {
		out["account_id"] = identity.AccountID
	}
	if name := strings.TrimSpace(identity.DisplayName); name != "" {
		out["display_name"] = name
	}
	if identity.Role == "admin" || identity.Role == "user" {
		out["role"] = identity.Role
	}
	if identity.IsPartner {
		out["is_partner"] = true
	}
	return out
}

func (a app) query(action string, s session) (result, error) {
	var data struct {
		accountIdentity
		Finance         bool     `json:"finance"`
		KeyModule       bool     `json:"key_module"`
		PaidChat        bool     `json:"paid_chat"`
		SensitiveAccess bool     `json:"sensitive_access"`
		AdminRead       bool     `json:"admin_read"`
		TwoLevel        bool     `json:"two_level"`
		AdminAccess     bool     `json:"admin_access"`
		Available       string   `json:"available"`
		Cash            string   `json:"cash_balance"`
		Limit           string   `json:"credit_limit"`
		Used            string   `json:"credit_used"`
		Remaining       string   `json:"credit_remaining"`
		Frozen          string   `json:"frozen_balance"`
		Arrears         string   `json:"arrears"`
		TotalRecharged  *float64 `json:"total_recharged"`
		Assistant       bool     `json:"assistant"`

		StateName string          `json:"state"`
		ID        json.RawMessage `json:"id"`
		Expires   int64           `json:"expires_at"`
		Balance   json.RawMessage `json:"balance"`
		Usage     bool            `json:"usage"`
		Requests  *int64          `json:"requests"`
		Tokens    *int64          `json:"tokens"`
		Actual    *float64        `json:"actual_cost"`
		Currency  string          `json:"currency"`
	}
	renew := s.Until <= time.Now().Unix()+15
	if renew {
		if err := a.exchange(&s); err != nil {
			return nil, err
		}
	}
	err := a.request(action, s.Access, nil, &data)
	if err == problem("access_expired") && !renew {
		if err = a.exchange(&s); err == nil {
			err = a.request(action, s.Access, nil, &data)
		}
	}
	if err != nil {
		return nil, err
	}
	switch action {
	case "me":
		var id int64
		if json.Unmarshal(data.ID, &id) != nil || id <= 0 {
			return nil, protocol
		}
		return data.accountIdentity.addTo(result{"id": id}), nil
	case "usage":
		if data.Requests == nil || data.Tokens == nil || data.Actual == nil || data.Currency != "USD" {
			return nil, protocol
		}
		return result{"requests": *data.Requests, "tokens": *data.Tokens, "actual_cost": *data.Actual, "currency": "USD"}, nil
	case "balance":
		var amount *float64
		if data.Currency != "USD" || json.Unmarshal(data.Balance, &amount) != nil || amount == nil {
			return nil, protocol
		}
		out := result{"balance": *amount, "currency": "USD"}
		if data.Available != "" {
			out["available"] = data.Available
			out["cash_balance"] = data.Cash
			out["credit_limit"] = data.Limit
			out["credit_used"] = data.Used
			out["credit_remaining"] = data.Remaining
			out["frozen_balance"] = data.Frozen
			out["arrears"] = data.Arrears
			out["total_recharged"] = data.TotalRecharged
		}
		return out, nil
	default:
		var id string
		var balance bool
		if data.StateName != "active" || json.Unmarshal(data.ID, &id) != nil || !idPattern.MatchString(id) || data.Expires != s.Expires || json.Unmarshal(data.Balance, &balance) != nil {
			return nil, protocol
		}
		scope := []string{"me"}
		if balance {
			scope = append(scope, "balance")
		}
		if data.Usage {
			scope = append(scope, "usage")
		}
		if data.Assistant {
			if data.Usage {
				scope = append(scope, "records")
			}
			scope = append(scope, "keys", "models")
			if data.Finance && balance {
				scope = append(scope, "finance")
			}
			if data.KeyModule {
				scope = append(scope, "key_module")
			}
			if data.AdminAccess && data.Role == "admin" {
				scope = append(scope, "admin_access")
			}
			if data.PaidChat {
				scope = append(scope, "paid_chat")
			}

		}
		if data.TwoLevel {
			scope = append(scope, "two_level")
		}
		if data.SensitiveAccess {
			scope = append(scope, "sensitive_access")
		}
		if data.AdminRead && data.Role == "admin" {
			scope = append(scope, "admin_read")
		}
		return data.accountIdentity.addTo(result{"state": "authorized", "authenticated": true, "device": id[:8], "manage": a.sensitiveURL(id), "scope": scope, "permissions": permissionNames(scope), "expires_at": data.Expires, "two_level": data.TwoLevel, "sensitive_access": data.SensitiveAccess, "admin_access": data.AdminAccess && data.Role == "admin", "admin_read": data.AdminRead && data.Role == "admin", "key_module": data.KeyModule, "paid_chat": data.PaidChat, "finance": data.Finance}), nil
	}
}

func (a app) run(args []string) (out result, err error) {
	const bad = problem("invalid_arguments")
	if len(args) == 2 && args[0] == "docs" && args[1] == "--json" {
		return a.reference(), nil
	}
	if len(args) == 2 && args[0] == "admin" && args[1] == "--help" {
		return adminHelp(a)
	}
	if h, handled := a.localHelp(args); handled {
		return h, nil
	}
	if len(args) > 0 {
		switch args[0] {
		case "preflight":
			return a.preflight(args[1:])
		case "switch-account", "switch_account", "accounts":
			return a.manageAccounts(args)
		case "uninstall":
			return a.uninstallClient(args[1:])
		}
	}
	var normalErr error
	args, normalErr = normalizeCommands(args)
	if normalErr != nil {
		return nil, normalErr
	}
	if len(args) > 1 && args[0] == "billing_export" && args[len(args)-1] == "--wait" {
		if a.loginProgress == nil {
			return nil, bad
		}
		return a.waitExport(args[:len(args)-1], 5*time.Second)
	}
	if len(args) == 1 && args[0] == "ccswitch_status" {
		out := result{"site": a.site, "writes": false}
		a.reportSwitch(out)
		return out, nil
	}
	if len(args) > 0 {
		switch args[0] {
		case "install", "setup", "skills", "mcp", "update":
			if args[0] == "update" && len(args) == 2 && args[1] == "--help" {
				return result{"usage": []string{"update --check [--client <client>]", "update [--client <client>]", "update --later [version]", "update --skip [version]"}, "hint": "检查只查询版本和指定客户端状态。本人同意后才更新，稍后提醒为 7 天，跳过仅针对指定版本。"}, nil
			}
			if len(args) == 2 && args[1] == "--help" {
				return result{"clients": localClients, "usage": []string{"install --client <name>", "setup --client <name>", "skills install|sync --client <name>", "mcp install|repair|check --client <name>", "update [--check]"}}, nil
			}
			if args[0] == "update" {
				return a.update(args[1:])
			}
			return a.setupArgs(args)
		case "doctor":
			if len(args) > 1 && args[1] != "--help" {
				return a.setupArgs(args)
			}
		}
	}
	if len(args) > 0 && (args[0] == "backup" || args[0] == "rollback" || args[0] == "gateway") {
		if len(args) == 2 && args[1] == "--help" {
			return a.runHelpIndex(), nil
		}
		if args[0] == "gateway" {
			if len(args) >= 4 && args[len(args)-1] == "--wait" && (args[1] == "connect" || args[1] == "rotate" || args[1] == "probe") {
				if a.loginProgress == nil || len(args) > 5 && !strings.HasPrefix(args[2], "--") {
					return nil, bad
				}
				return a.runWithModuleWait(args[:len(args)-1])
			}
			if len(args) > 2 && strings.HasPrefix(args[2], "--") && (args[1] == "connect" || args[1] == "check" || args[1] == "verify" || args[1] == "rotate") {
				spec := commands["gateway_check"]
				if args[1] == "rotate" {
					spec = commands["gateway_rotate"]
				}
				parsed, e := spec.arguments(args[2:])
				if e != nil {
					return nil, e
				}
				raw, _ := json.Marshal(parsed)
				args = []string{"gateway", args[1], string(raw)}
			}
			if len(args) > 2 && (args[1] == "probe" || args[1] == "diagnose") && (strings.HasPrefix(args[2], "--") || strings.HasPrefix(args[2], "{")) {
				return a.run(append([]string{"gateway_" + args[1]}, args[2:]...))
			}
			if len(args) == 3 && args[1] == "rotate" {
				return a.run([]string{"gateway_rotate", args[2]})
			}
			if (len(args) == 3 || len(args) == 4) && (args[1] == "diagnose" || args[1] == "probe") {
				in := result{"target": args[2]}
				if len(args) == 4 {
					in["backup_id"] = args[3]
				}
				body, _ := json.Marshal(in)
				return a.run([]string{"gateway_" + args[1], string(body)})
			}
			if len(args) == 4 && args[1] == "disconnect" && args[2] == "--target" && slices.Contains(gatewayMethods(args[3]), "direct") {
				return a.offline([]string{"rollback", "--target", args[3]})
			}
			if len(args) == 4 && args[1] == "remember" {
				return a.remember(args[2], args[3])
			}
			if len(args) == 3 && args[1] == "connect" {
				in, e := commands["gateway_check"].parse([]byte(args[2]))
				if e != nil {
					return nil, e
				}
				if in["mode"] == "direct" {
					if in["key_id"] == nil || in["model"] == nil {
						return nil, bad
					}
					delete(in, "mode")
					body, _ := json.Marshal(in)
					return a.run([]string{"key_configure", string(body)})
				}
				return a.run([]string{"gateway_check", args[2]})
			}
			if len(args) == 3 && args[1] == "verify" {
				verify, e := a.run([]string{"gateway_check", args[2]})
				if e != nil {
					return nil, e
				}
				if e = a.matchSnapshot(verify); e != nil {
					return nil, e
				}
				return verify, nil
			}
			if len(args) == 2 && (args[1] == "status" || args[1] == "verify") {
				args = []string{"gateway_status"}
			} else if len(args) == 3 && args[1] == "check" {
				args = []string{"gateway_check", args[2]}
			} else {
				return nil, bad
			}
		} else {
			return a.offline(args)
		}
	}
	if len(args) == 3 && args[0] == "login" && args[2] == "--help" && slices.Contains([]string{"--start", "--resume", "--wait"}, args[1]) {
		args = []string{"login", "--help"}
	}
	if len(args) == 2 && args[1] == "--help" {
		if args[0] == "login" {
			return result{"command": "login", "site": a.site, "version": version,
				"modes": result{
					"--wait":   "Interactive terminal only. Stream a pending verification link as JSON, wait for browser approval, then emit authorized JSON. Existing grants emit only the final status.",
					"--start":  "Send a visible chat message with verification_uri_complete, verification_uri for manual entry, user_code and expires_at and end the turn. Never wait or poll in chat. The next read checks the existing pairing.",
					"--resume": "Check the existing pairing once when due. Pending returns immediately. Never request a callback URL or a code.",
				}}, nil
		}
		spec, ok := commands[args[0]]
		if ok && adminTool(args[0]) && !a.adminVisible() {
			return nil, problem("admin_required")
		}
		if !ok {
			return nil, bad
		}
		return a.help(args[0], spec), nil
	}
	if len(args) == 0 || args[0] == "--help" {
		return result{"commands": commandNames(a.adminVisible()), "site": a.site, "version": version, "help": "subqcl [--env prod|dev|pre] <command> --help", "default_site": productionSite, "local_mcp": a.mcpName(), "formats": []string{"json", "pretty", "table", "markdown"}, "projection": "--fields FIELD,FIELD (top-level JSON keys)", "tasks": taskNames()}, nil
	}
	action := args[0]
	if len(args) == 1 {
		switch action {
		case "permissions":
			return a.run([]string{"status"})
		case "doctor":
			status, e := a.run([]string{"status"})
			if e != nil {
				return nil, e
			}
			info := result{"version": version, "site": a.site, "session": status}
			if status["state"] == "authorized" {
				cap, e := a.run([]string{"capabilities"})
				if e != nil {
					return nil, e
				}
				info["server"] = cap
			}
			return info, nil
		}
	}
	if action == "gateway_status" && (len(args) == 1 || len(args) == 2 && args[1] == "{}") {
		return a.offline(args)
	}
	spec, known := commands[action]
	if !known || action == "login_start" || action == "login_resume" {
		if action != "login" {
			return nil, bad
		}
	}
	var input result
	if known {
		var err error
		input, err = spec.arguments(args[1:])
		if err != nil {
			return nil, err
		}
	}
	if action == "update_notice" {
		v, _ := input["version"].(string)
		switch input["action"] {
		case "current":
			if v == "" {
				return result{"version": packageVersion, "site": a.site}, nil
			}
		case "check":
			if v == "" {
				return a.update([]string{"--check"})
			}
		case "later", "skip":
			if v != "" {
				return a.deferUpdate("--"+input["action"].(string), v, time.Now())
			}
		}
		return nil, bad
	}
	resume, streamLogin := false, false
	if action == "login" && len(args) > 1 {
		if len(args) != 2 {
			return nil, bad
		}
		switch args[1] {
		case "--start", "--no-open":
		case "--wait":
			streamLogin = true
		case "--resume":
			resume = true
		default:
			return nil, bad
		}
	}
	if input["target"] == "claude-code" && (strings.HasPrefix(action, "gateway_") || action == "key_configure") {
		input["target"] = "claude"
	}
	if err := validateChoices(action, input); err != nil {
		return nil, bad
	}
	if action == "gateway_check" && input["mode"] == nil {
		return a.gatewayCheck(input, nil)
	}
	if os.MkdirAll(a.dir, 0700) != nil {
		return nil, storage
	}
	info, e := os.Lstat(a.dir)
	if e != nil || !info.IsDir() || !private(info) {
		return nil, storage
	}
	if action == "model_probe" {
		return a.modelsProbe(input)
	}
	// Only pure account reads share the lock. Configuration, local writes,
	// paid calls, status cleanup and grant changes remain exclusive.
	if known && !spec.mutating && action != "status" && !strings.HasPrefix(action, "gateway_") {
		return a.runRead(action, input, spec.extra)
	}
	unlock, e := a.sessionLock(false)
	if e != nil {
		return nil, e
	}
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	s, e := a.load()
	if e != nil {
		return nil, e
	}
	defer func() {
		if unlock != nil && s.Expires != 0 && (err == problem("expired_token") || err == problem("access_denied") || err == invalid && (s.Device != "" || action == "status" || action == "login")) {
			if e := os.Remove(a.path()); e != nil && !errors.Is(e, os.ErrNotExist) {
				err = storage
			}
		}
	}()
	if s.Expires > 0 && s.Expires <= time.Now().Unix() && action != "revoke" {
		if e = a.clearSession(); e != nil {
			return nil, e
		}
		wasPending := s.Device != ""
		s = session{}
		if wasPending {
			return nil, problem("expired_token")
		}
	}
	if s.Expires == 0 {
		if action == "status" || action == "revoke" {
			return result{"state": "not_authorized", "authenticated": false, "sensitive_access": false}, nil
		}
		if action != "login" || resume {
			return nil, problem("login_required")
		}
		s, e = a.startPairing()
		if e != nil {
			return nil, e
		}
		if e = a.save(s); e != nil {
			_ = a.revoke(s.Device)
			return nil, e
		}
	}
	if action == "revoke" {
		value := s.Refresh
		if s.Device != "" {
			value = s.Device
		}
		if e = a.revoke(value); e != nil {
			return nil, e
		}
		if os.Remove(a.path()) != nil {
			return nil, storage
		}
		return result{"state": "revoked"}, nil
	}
	if s.Device != "" {
		if action != "login" && action != "status" {
			return s.handoff(), problem("authorization_pending")
		}
		if streamLogin {
			if a.loginProgress == nil || json.NewEncoder(a.loginProgress).Encode(s.handoff()) != nil {
				return nil, problem("handoff_failed")
			}
			if e = a.wait(&s, &unlock); e != nil {
				return nil, e
			}
		} else {
			if resume || action == "status" {
				if e = a.pollPair(&s); e != nil {
					return nil, e
				}
			}
			if s.Device != "" {
				return s.handoff(), nil
			}
		}
	}
	if action == "login" {
		action = "status"
	}
	if a.expectedDevice != "" && !strings.HasPrefix(s.Access, a.expectedDevice+".") {
		return nil, problem("device_changed")
	}
	if known && spec.extra {
		data, err := a.execute(action, input, &s)
		if err == problem("sensitive_access_required") {
			return result{"manage": a.sensitiveURL(s.grantID()), "device": s.grantID()}, err
		}
		if err == problem("key_module_required") {
			device, _, _ := strings.Cut(s.Access, ".")
			return result{"state": "module_required", "module": "key_module", "device": device, "url": a.site + "/profile/devices#keys-" + device, "hint": "请本人在此设备开启敏感操作，旧版站点选择 API 密钥管理。授权后继续原任务。"}, nil
		}
		return data, err
	}
	return a.query(action, s)
}
func main() { runCLI(nil) }
func runCLI(switchLookup func() string) {
	home, e := os.UserHomeDir()
	if e != nil || !filepath.IsAbs(home) {
		fmt.Fprintln(os.Stderr, `{"error":"private_store_unavailable"}`)
		os.Exit(1)
	}
	site, args, err := selectSite(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, `{"error":"invalid_environment","usage":"subqcl [--env prod|dev|pre] <command>"}`)
		os.Exit(1)
	}
	ctx, stop := launcherContext()
	defer stop()
	a := app{ctx: ctx, switchLookup: switchLookup, site: site, dir: stateDir(home, site), client: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if len(args) == 2 && args[0] == "__refresh-stable" {
		if at, e := strconv.ParseInt(args[1], 10, 64); e == nil {
			a.refreshRelease(at, &http.Client{})
		}
		return
	}
	if len(args) == 1 && args[0] == "mcp" {
		if e := a.serve(); e != nil {
			fmt.Fprintln(os.Stderr, "mcp stopped")
			os.Exit(1)
		}
		return
	}
	a.loginProgress = os.Stdout
	args, fields, fieldErr := extractFields(args)
	args, format, parseErr := outputArgs(args)
	if fieldErr != nil || len(fields) > 0 && format != "json" {
		parseErr = problem("invalid_arguments")
	}
	if parseErr != nil {
		json.NewEncoder(os.Stderr).Encode(a.commandError("", parseErr))
		os.Exit(1)
	}

	if len(args) == 2 && args[1] == "-" {
		buf, e := io.ReadAll(io.LimitReader(os.Stdin, 131073))
		if e != nil || len(buf) > 131072 {
			os.Exit(1)
		}
		args[1] = string(buf)
	}
	out, err := a.runUserCommand(args, false)
	if err != nil {
		name := commandName(args)
		if format != "json" {
			fmt.Fprintln(os.Stderr, humanError(a.userError(name, out, err)))
			os.Exit(1)
		}
		json.NewEncoder(os.Stderr).Encode(a.userError(name, out, err))
		os.Exit(1)
	}
	if format != "json" {
		fmt.Println(displayResult(commandName(args), out, format))
		if message := noticeText(out); message != "" {
			fmt.Println("\n" + message)
		}
		if out["error"] != nil || out["poll_error"] != nil {
			os.Exit(1)
		}
		return
	}
	json.NewEncoder(os.Stdout).Encode(projectFields(out, fields))
	if out["error"] != nil || out["poll_error"] != nil {
		os.Exit(1)
	}
}
