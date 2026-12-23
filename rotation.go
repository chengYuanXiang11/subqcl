package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func (a app) clientToken(id int64, target, path string) string {
	if a.selectedToken != "" {
		return a.selectedToken
	}
	// Reuse a rotated reference only if this exact profile still matches.
	if isCodex(target) || target == "opencode" {
		list, e := a.snapshots()
		if e == nil {
			for _, r := range list {
				if r.Target == target && r.KeyID == id && r.Site == a.site && r.ConfigPath == path && r.State == "active" && a.validCredentialPath(r) && a.matchesSnapshot(r) {
					return r.Token
				}
			}
		}
	}
	return tokenPath(a.dir, id)
}

func (a app) validCredentialPath(s snapshot) bool {
	path := tokenPath(a.dir, s.KeyID)
	if s.Token == path {
		return true
	}
	suffix, ok := strings.CutPrefix(s.Token, path+"."+s.Target+".")
	return ok && (s.Target == "opencode" || isCodex(s.Target)) && idPattern.MatchString(suffix)
}

// Only the matching, managed configuration can authorize a replacement.
// Do not infer a target from a key name or accept arbitrary file paths.
func (a app) rotationSource(target, binding string) (*snapshot, error) {
	if !idPattern.MatchString(binding) {
		return nil, problem("invalid_arguments")
	}
	list, e := a.snapshots()
	if e != nil {
		return nil, e
	}
	for _, r := range list {
		if r.ID != binding || r.Target != target || r.Site != a.site || r.State != "active" {
			continue
		}
		home, e := os.UserHomeDir()
		if e != nil {
			return nil, configUnsafe
		}
		file, e := a.targetPath(home, r.KeyID, target)
		if e != nil || file != r.ConfigPath {
			return nil, configConflict
		}
		if (isCodex(target) || target == "opencode") && !a.validCredentialPath(r) {
			return nil, configUnsafe
		}
		for _, f := range r.Files {
			if f.Path == file && a.matchesTarget(r) {
				return &r, nil
			}
		}
		return nil, problem("configuration_changed")
	}
	return nil, problem("snapshot_required")
}

func (a app) replaceCredential(prior snapshot, id int64, secret string) (result, error) {
	if !safeKey.MatchString(secret) || id <= 0 {
		return nil, configUnsafe
	}
	path := prior.ConfigPath
	old, info, e := readConfig(path)
	if e != nil || info == nil || !private(info) {
		return nil, configUnsafe
	}
	if _, e = a.rotationSource(prior.Target, prior.ID); e != nil {
		return nil, e
	}
	after, token := old, ""
	credentialChanged := true
	changes := []change{}
	switch prior.Target {
	case "workbuddy":
		var rows []json.RawMessage
		if json.Unmarshal(old, &rows) != nil {
			return nil, configUnsafe
		}
		seen := false
		for i, row := range rows {
			fields, e := configObject(row)
			if e != nil {
				return nil, e
			}
			var model string
			if json.Unmarshal(fields["id"], &model) != nil {
				return nil, configUnsafe
			}
			if model != prior.Model {
				continue
			}
			if seen {
				return nil, configConflict
			}
			seen = true
			var prev string
			if json.Unmarshal(fields["apiKey"], &prev) != nil || !safeKey.MatchString(prev) {
				return nil, configConflict
			}
			var currentName string
			_ = json.Unmarshal(fields["name"], &currentName)
			label := modelLabel(prior.Model, a.keyName)
			relabel := a.keyName != "" && currentName != label && currentName == prior.DisplayName
			if relabel {
				fields["name"], _ = json.Marshal(label)
			}
			credentialChanged = prev != secret
			if credentialChanged || relabel {
				fields["apiKey"], _ = json.Marshal(secret)
				rows[i], _ = json.Marshal(fields)
				after, e = formattedJSON(rows)
				if e != nil {
					return nil, e
				}
			}
		}
		if !seen {
			return nil, configConflict
		}
	case "claude":
		doc, e := configObject(old)
		if e != nil {
			return nil, e
		}
		env, e := configObject(doc["env"])
		if e != nil {
			return nil, e
		}
		var oldKey string
		if json.Unmarshal(env["ANTHROPIC_AUTH_TOKEN"], &oldKey) != nil || !safeKey.MatchString(oldKey) {
			return nil, configConflict
		}
		if _, e = claudeSettings(old, a.site, oldKey, prior.Model); e != nil {
			return nil, e
		}
		if oldKey != secret {
			env["ANTHROPIC_AUTH_TOKEN"], _ = json.Marshal(secret)
			doc["env"], _ = json.Marshal(env)
			after, e = formattedJSON(doc)
			if e != nil {
				return nil, e
			}
		}
	case "env", "project":
		lines := strings.Split(string(old), "\n")
		seen := false
		for i, line := range lines {
			prefix := "TOK_API_KEY="
			if !strings.HasPrefix(line, prefix) {
				continue
			}
			if seen || !safeKey.MatchString(strings.TrimSuffix(strings.TrimPrefix(line, prefix), "\r")) {
				return nil, configConflict
			}
			seen = true
			lines[i] = prefix + secret
			if strings.HasSuffix(line, "\r") {
				lines[i] += "\r"
			}
		}
		if !seen {
			return nil, configConflict
		}
		after = []byte(strings.Join(lines, "\n"))
	case "codex", "codex-desktop", "opencode":
		// Never overwrite a shared token. A fresh per-target reference makes
		// rotation and rollback independent of other clients using the same ID.
		if !a.validCredentialPath(prior) {
			return nil, configUnsafe
		}
		token = prior.Token
		if prior.TokenDigest != digest([]byte(secret)) || id != prior.KeyID {
			token = tokenPath(a.dir, id) + "." + prior.Target + "." + prior.ID
			if _, err := os.Lstat(token); !os.IsNotExist(err) {
				return nil, configConflict
			}
			if prior.Target == "codex-desktop" {
				after, e = desktopSettings(old, a.site, token, prior.Token)
			} else if prior.Target == "codex" {
				if _, _, e = codexSettings(old, a.site, prior.Model, prior.Token); e != nil {
					return nil, e
				}
				after, _, e = codexSettings(nil, a.site, prior.Model, token)
			} else {
				if _, e = openCodeSettings(old, a.site, prior.Model, prior.Token); e != nil {
					return nil, e
				}
				from, _ := json.Marshal("{file:" + filepath.ToSlash(prior.Token) + "}")
				to, _ := json.Marshal("{file:" + filepath.ToSlash(token) + "}")
				if bytes.Count(old, from) != 1 {
					return nil, configConflict
				}
				after = bytes.Replace(old, from, to, 1)
				if _, e = openCodeSettings(after, a.site, prior.Model, token); e != nil {
					return nil, e
				}
			}
			if e != nil {
				return nil, e
			}
			changes = append(changes, change{token, nil, nil, []byte(secret)})
		}
	default:
		return nil, configUnsafe
	}
	out := result{"credential_changed": credentialChanged && !bytes.Equal(after, old), "state": "configured", "operation": "credential_update", "target": prior.Target, "model": prior.Model, "file": path, "previous_key_id": prior.KeyID, "key_id": id}
	if bytes.Equal(after, old) {
		if id != prior.KeyID {
			return nil, configConflict
		}
		out["changed"] = false
		out["file_verified"] = a.matchesSnapshot(prior)
		out["entry_verified"] = a.matchesTarget(prior)
		out["backup_id"] = prior.ID
		return out, nil
	}
	if !a.matchesTarget(prior) {
		return nil, problem("configuration_changed")
	}
	changes = append(changes, change{path, info, old, after})
	return a.applyChanges(out, token, changes)
}

// WorkBuddy stores all providers together. A second managed row changes the
// file digest but must never redirect a test or key update to that new row.
func workBuddyEntryDigest(raw []byte, model string) string {
	var rows []json.RawMessage
	if model == "" || json.Unmarshal(raw, &rows) != nil {
		return ""
	}
	found := ""
	for _, row := range rows {
		obj, e := configObject(row)
		if e != nil {
			return ""
		}
		var id string
		if json.Unmarshal(obj["id"], &id) != nil {
			return ""
		}
		if id == model {
			if found != "" {
				return ""
			}
			b, e := json.Marshal(obj)
			if e != nil {
				return ""
			}
			found = digest(b)
		}
	}
	return found
}

func (a app) entryMatches(s snapshot) bool {
	if s.Target != "workbuddy" || s.EntryDigest == "" || len(s.Files) != 1 || s.Files[0].Path != s.ConfigPath {
		return false
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return false
	}
	path, e := a.targetPath(home, s.KeyID, s.Target)
	if e != nil || path != s.ConfigPath {
		return false
	}
	parent, e := filepath.EvalSymlinks(filepath.Dir(path))
	if e != nil || parent != s.Files[0].Parent {
		return false
	}
	b, st, e := readConfig(path)
	return e == nil && st != nil && private(st) && workBuddyEntryDigest(b, s.Model) == s.EntryDigest
}
func (a app) matchesTarget(s snapshot) bool { return a.matchesSnapshot(s) || a.entryMatches(s) }
