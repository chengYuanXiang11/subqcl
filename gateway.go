package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// Presence only. Never inspect third-party credential stores or rewrite a
// switcher's live config. Presence is not proof of ownership of any client.
func switchHint() bool {
	home, e := os.UserHomeDir()
	if e != nil {
		return false
	}
	for _, p := range []string{filepath.Join(home, ".cc-switch"), "/Applications/CC Switch.app", filepath.Join(home, "Applications", "CC Switch.app")} {
		if st, e := os.Stat(p); e == nil && st.IsDir() {
			return true
		}
	}
	return false
}

func (a app) offline(args []string) (result, error) {
	st, e := os.Lstat(a.dir)
	if os.IsNotExist(e) {
		switch args[0] {
		case "gateway_status":
			return a.gatewayStatus()
		case "backup":
			if len(args) == 2 && args[1] == "list" {
				return result{"backups": []result{}}, nil
			}
		}
		return nil, problem("backup_not_found")
	}
	if e != nil || !st.IsDir() || !private(st) {
		return nil, storage
	}
	unlock, e := lockDir(a.dir)
	if e != nil {
		return nil, e
	}
	defer unlock()
	if args[0] == "gateway_status" {
		return a.gatewayStatus()
	}
	return a.recovery(args)
}

// Choices are hints for the next preview, never authorization to write.
func (a app) preferences() (map[string]string, error) {
	prefs := map[string]string{}
	b, fi, e := readConfig(filepath.Join(a.dir, "gateway-preferences.json"))
	if e != nil {
		return nil, e
	}
	if fi != nil && (!private(fi) || json.Unmarshal(b, &prefs) != nil || prefs == nil) {
		return nil, configUnsafe
	}
	return prefs, nil
}
func (a app) remember(target, mode string) (result, error) {
	if !slices.Contains([]string{"codex", "claude", "workbuddy", "opencode", "gemini", "project", "env"}, target) ||
		!slices.Contains([]string{"manual", "direct", "ccswitch", "clear"}, mode) ||
		(target == "gemini" && mode == "direct") || ((target == "env" || target == "project") && mode == "ccswitch") {
		return nil, problem("invalid_arguments")
	}
	home, e := os.UserHomeDir()
	if e != nil || ensureDir(home, a.dir) != nil {
		return nil, storage
	}
	unlock, e := lockDir(a.dir)
	if e != nil {
		return nil, e
	}
	defer unlock()
	path := filepath.Join(a.dir, "gateway-preferences.json")
	b, st, e := readConfig(path)
	if e != nil {
		return nil, e
	}
	prefs, e := a.preferences()
	if e != nil {
		return nil, e
	}
	if mode == "clear" {
		delete(prefs, target)
	} else {
		prefs[target] = mode
	}
	data, e := json.Marshal(prefs)
	if e != nil {
		return nil, storage
	}
	if e = commitConfig(path, st, b, data); e != nil {
		return nil, e
	}
	return result{"target": target, "preference": mode}, nil
}

func (a app) gatewayStatus() (result, error) {
	list, e := a.snapshots()
	if e != nil {
		return nil, e
	}
	rows := []result{}
	for _, s := range list {
		if s.State == "reverted" {
			continue
		}
		matches := true
		for _, f := range s.Files {
			parent, e := filepath.EvalSymlinks(filepath.Dir(f.Path))
			if e != nil || parent != f.Parent {
				matches = false
				break
			}
			b, info, e := readConfig(f.Path)
			if e != nil || info == nil || digest(b) != f.After {
				matches = false
				break
			}
		}
		rows = append(rows, result{"target": s.Target, "model": s.Model, "site": s.Site, "state": s.State, "files_match": matches, "backup_id": s.ID, "restore_file": s.Launcher})
	}
	prefs, e := a.preferences()
	if e != nil {
		return nil, e
	}
	return result{"preferences": prefs, "site": a.site, "direct": rows, "ccswitch_detected": switchHint(), "runtime_verified": false}, nil
}

func (a app) gatewayCheck(in result, s *session) (result, error) {
	target, _ := in["target"].(string)
	mode, _ := in["mode"].(string)
	model, _ := in["model"].(string)
	key, _ := in["key_id"].(json.Number)
	id, _ := key.Int64()
	if target != "gemini" {
		var e error
		target, e = resolveTarget(target)
		if e != nil {
			return nil, e
		}
	}
	methods := []string{"direct", "manual"}
	if target == "gemini" {
		methods = []string{"ccswitch", "manual"}
	} else if target != "project" && target != "env" {
		methods = append(methods, "ccswitch")
	}
	out := result{"target": target, "choices": methods, "ccswitch_detected": switchHint(), "site": a.site, "writes": false}
	if mode == "" {
		out["state"] = "choose_method"
		prefs, e := a.preferences()
		if e != nil {
			return nil, e
		}
		if slices.Contains(methods, prefs[target]) {
			out["preference"] = prefs[target]
		}
		list, e := a.snapshots()
		if e != nil {
			return nil, e
		}
		for _, p := range list {
			if p.Target == target && p.State == "active" && p.Site == a.site {
				out["previous_method"] = "direct"
				break
			}
		}
		return out, nil
	}
	if !slices.Contains(methods, mode) || id <= 0 || model == "" {
		return nil, problem("invalid_arguments")
	}
	model, verification, e := a.selectModel(id, target, model, s)
	if e != nil {
		return nil, e
	}
	out["mode"] = mode
	out["key_id"] = id
	out["model"] = model
	out["model_check"] = verification
	out["billable_call_verified"] = false
	if verification == "unverified" {
		out["state"] = "protocol_unverified"
		return out, nil
	}
	out["state"] = "checked"
	switch mode {
	case "ccswitch":
		out["state"] = "import_confirmation_required"
		q := url.Values{"app": {target}, "key": {strconv.FormatInt(id, 10)}, "model": {model}}
		out["url"] = a.site + "/keys#tok-import?" + q.Encode()
		out["rollback"] = "在 CC Switch 切回原供应商，确认后移除本次导入项。"
	case "manual":
		out["url"] = a.site + "/keys"
		out["guide"] = a.site + "/docs/INSTALL.md"
	case "direct":
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, storage
		}
		path, err := a.targetPath(home, id, target)
		if err != nil {
			return nil, err
		}
		dir := filepath.Dir(path)
		if target != "project" {
			rel, err := filepath.Rel(home, dir)
			if err != nil || rel == "." || !filepath.IsLocal(rel) {
				return nil, configUnsafe
			}
			for cursor := dir; cursor != filepath.Clean(home); cursor = filepath.Dir(cursor) {
				st, err := os.Lstat(cursor)
				if os.IsNotExist(err) {
					continue
				}
				if err != nil || !st.IsDir() || !trustedConfigPath(st) {
					return nil, configUnsafe
				}
			}
		}
		if target == "codex" {
			if err = checkCodexBase(dir); err != nil {
				return nil, err
			}
		}
		old, st, err := readConfig(path)
		if err != nil {
			return nil, err
		}
		if st != nil {
			switch target {
			case "workbuddy":
				var models []json.RawMessage
				if json.Unmarshal(old, &models) != nil || models == nil {
					return nil, configUnsafe
				}
			case "claude", "opencode":
				if _, err = configObject(old); err != nil {
					return nil, err
				}
			case "codex":
				if _, _, err = codexSettings(old, a.site, model, tokenPath(a.dir, id)); err != nil {
					return nil, err
				}
			}
		}
		out["file"] = path
		out["exists"] = st != nil
		out["change"] = "create"
		if st != nil {
			out["change"] = "merge_or_reuse"
		}
		out["credential_conflict_check"] = "before_write"
		out["next"] = "key_configure"
		out["rollback"] = "subqcl rollback --target " + target
	}
	return out, nil
}
