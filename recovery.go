package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Snapshot metadata contains no credentials. Old contents stay in 0600 files.
// Empty Before means the file did not exist, even if the new file is empty.
type recoveryFile struct {
	Path, Parent, Before, After, Backup string
	MCPField, MCPDigest                 string
}
type snapshot struct {
	DisplayName                                     string
	EntryDigest                                     string
	GroupID                                         int64
	ConfigPath, TokenDigest                         string
	KeyID                                           int64
	ID, Target, Model, Site, Token, State, Launcher string
	Created                                         int64
	Files                                           []recoveryFile
}
type change struct {
	path          string
	info          os.FileInfo
	before, after []byte
}

func digest(b []byte) string      { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (a app) recoveryDir() string { return filepath.Join(a.dir, "backups") }
func (a app) saveSnapshot(s snapshot) error {
	path := filepath.Join(a.recoveryDir(), s.ID+".json")
	old, info, e := readConfig(path)
	if e != nil {
		return e
	}
	b, e := json.Marshal(s)
	if e != nil {
		return storage
	}
	return commitConfig(path, info, old, b)
}
func (a app) snapshots() ([]snapshot, error) {
	dir := a.recoveryDir()
	st, e := os.Lstat(dir)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil || !st.IsDir() || !trustedConfigPath(st) {
		return nil, configUnsafe
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return nil, storage
	}
	var list []snapshot
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") || !idPattern.MatchString(strings.TrimSuffix(name, ".json")) {
			continue
		}
		raw, fi, e := readConfig(filepath.Join(dir, name))
		var s snapshot
		if e != nil || fi == nil || !private(fi) || json.Unmarshal(raw, &s) != nil || s.ID+".json" != name || len(s.Files) < 1 || len(s.Files) > 2 && (!strings.HasPrefix(s.Target, "assistant-") || len(s.Files) > 32) {
			return nil, configUnsafe
		}
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Created > list[j].Created })
	return list, nil
}

// Keep a private, versioned copy of this native binary. The launcher works
// after npm uninstall and never looks up a program on the user's PATH.
func (a app) offlineLauncher(dir, id string) (string, error) {
	exe, e := os.Executable()
	if e != nil {
		return "", storage
	}
	buf, e := os.ReadFile(exe)
	if e != nil {
		return "", storage
	}
	name := "restore-" + digest(buf)[:24]
	ext := ".sh"
	if runtime.GOOS == "darwin" {
		ext = ".command"
	}
	if runtime.GOOS == "windows" {
		ext = ".cmd"
		name += ".exe"
	}
	dest := filepath.Join(dir, name)
	if st, err := os.Lstat(dest); os.IsNotExist(err) {
		if err = commitConfig(dest, nil, nil, buf); err != nil {
			return "", err
		}
		if os.Chmod(dest, 0700) != nil {
			return "", storage
		}
	} else {
		if err != nil || !st.Mode().IsRegular() || !private(st) {
			return "", configUnsafe
		}
		data, err := os.ReadFile(dest)
		if err != nil || !bytes.Equal(data, buf) {
			return "", configUnsafe
		}
	}
	path := filepath.Join(dir, "restore-"+id+ext)
	rollback := " " + strings.Join(a.scopedArgs("rollback"), " ") + " --id " + id
	script := "#!/bin/sh\nset -eu\ncd -P -- \"$(/usr/bin/dirname -- \"$0\")\"\nexec ./" + name + rollback + "\n"
	if runtime.GOOS == "windows" {
		script = "@echo off\r\nsetlocal DisableDelayedExpansion\r\n\"%~dp0" + name + "\"" + rollback + "\r\npause\r\n"
	}
	if e = commitConfig(path, nil, nil, []byte(script)); e != nil {
		return "", e
	}
	if os.Chmod(path, 0700) != nil {
		return "", storage
	}
	return path, nil
}

func (a app) applyChanges(out result, token string, changes []change) (result, error) {
	if len(changes) == 0 {
		out["changed"] = false
		return out, nil
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return nil, storage
	}
	dir := a.recoveryDir()
	if e = ensureDir(home, dir); e != nil {
		return nil, e
	}
	var r [16]byte
	rand.Read(r[:])
	target := out["target"].(string)
	model, _ := out["model"].(string)
	keyID, _ := out["key_id"].(int64)
	configPath, _ := out["file"].(string)
	s := snapshot{DisplayName: modelLabel(model, a.keyName), GroupID: a.boundGroup, ConfigPath: configPath, KeyID: keyID, ID: hex.EncodeToString(r[:]), Target: target, Model: model, Site: a.site, Created: time.Now().UnixNano(), Token: token, State: "prepared"}
	for _, c := range changes {
		parent, e := filepath.EvalSymlinks(filepath.Dir(c.path))
		if e != nil {
			return nil, configUnsafe
		}
		f := recoveryFile{Path: c.path, Parent: parent, After: digest(c.after)}
		if target == "workbuddy" && c.path == configPath {
			s.EntryDigest = workBuddyEntryDigest(c.after, model)
			if s.EntryDigest == "" {
				return nil, configConflict
			}
		}
		if strings.HasPrefix(target, "assistant-") && filepath.Ext(c.path) == ".json" {
			field := mcpField(strings.TrimPrefix(target, "assistant-"))
			if m, e := a.mcpDigest(c.after, field); e == nil && m != "" {
				f.MCPField = field
				f.MCPDigest = m
			}
		}
		if c.info != nil {
			f.Before = digest(c.before)
			bak, e := privateTemp(dir, target+"-*", c.before)
			if e != nil {
				return nil, e
			}
			f.Backup = filepath.Base(bak)
			if c.path == out["file"] {
				out["backup"] = bak
			}
		}
		s.Files = append(s.Files, f)
	}
	if token != "" {
		for _, c := range changes {
			if c.path == token {
				s.TokenDigest = digest(c.after)
			}
		}
		if s.TokenDigest == "" {
			b, st, err := readConfig(token)
			if err != nil || st == nil || !private(st) {
				return nil, configUnsafe
			}
			s.TokenDigest = digest(b)
		}
	}
	launcher, e := a.offlineLauncher(dir, s.ID)
	if e != nil {
		return nil, e
	}
	s.Launcher = launcher
	if e = a.saveSnapshot(s); e != nil {
		return nil, e
	}
	written := 0
	for _, c := range changes {
		if e = commitConfig(c.path, c.info, c.before, c.after); e != nil {
			break
		}
		written++
		b, info, err := readConfig(c.path)
		if err != nil || info == nil || !private(info) || !bytes.Equal(b, c.after) {
			e = problem("verification_failed")
			break
		}
	}
	if e == nil {
		s.State = "active"
		e = a.saveSnapshot(s)
	}
	if e != nil {
		// Only unwind commits we actually made. Leave the recovery point available
		// if a concurrent editor has touched any of the written files.
		if written > 0 {
			if err := a.restoreFiles(s.Files[:written]); err != nil {
				return nil, problem("recovery_required")
			}
		}
		s.State = "reverted"
		_ = a.saveSnapshot(s)
		return nil, e
	}
	out["changed"] = true
	out["backup_id"] = s.ID
	out["restore_file"] = s.Launcher
	out["rollback"] = a.cli() + " rollback --id " + s.ID
	out["file_verified"] = true
	return out, nil
}

// Check every target and backup before touching the first file. A partial
// restore is resumable because files already back at Before are skipped.
func (a app) restoreFiles(files []recoveryFile) error {
	var todo []change
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		parent, e := filepath.EvalSymlinks(filepath.Dir(f.Path))
		if e != nil || parent != f.Parent || !filepath.IsAbs(f.Path) {
			return configUnsafe
		}
		st, e := os.Lstat(filepath.Dir(f.Path))
		if e != nil || !st.IsDir() || !trustedConfigPath(st) {
			return configUnsafe
		}
		now, info, e := readConfig(f.Path)
		if e != nil {
			return e
		}
		if info == nil && f.Before == "" || info != nil && digest(now) == f.Before {
			continue
		}
		if info == nil || (digest(now) != f.After && f.MCPDigest == "") {
			return configConflict
		}
		var old []byte
		if f.Before != "" {
			if f.Backup == "" || filepath.Base(f.Backup) != f.Backup {
				return configUnsafe
			}
			data, bak, err := readConfig(filepath.Join(a.recoveryDir(), f.Backup))
			if err != nil || bak == nil || !private(bak) || digest(data) != f.Before {
				return configUnsafe
			}
			old = data
		}
		if digest(now) != f.After {
			// Claude and other hosts update account/UI state on launch. Never replace
			// their current document with a stale snapshot when only our entry changed.
			current, err := a.mcpDigest(now, f.MCPField)
			if err != nil {
				return err
			}
			previous, err := a.mcpDigest(old, f.MCPField)
			if err != nil {
				return err
			}
			if current == previous {
				continue
			}
			if current != f.MCPDigest {
				return configConflict
			}
			old, err = a.restoreMCPEntry(now, old, f.MCPField)
			if err != nil {
				return err
			}
		}
		todo = append(todo, change{f.Path, info, now, old})
	}
	for _, c := range todo {
		if c.after == nil {
			b, info, e := readConfig(c.path)
			if e != nil || info == nil || !os.SameFile(info, c.info) || !bytes.Equal(b, c.before) {
				return configConflict
			}
			if os.Remove(c.path) != nil {
				return storage
			}
		} else if e := commitConfig(c.path, c.info, c.before, c.after); e != nil {
			return e
		}
	}
	return nil
}

func (a app) recovery(args []string) (result, error) {
	list, e := a.snapshots()
	if e != nil {
		return nil, e
	}
	if args[0] == "backup" && len(args) == 2 && args[1] == "list" {
		rows := []result{}
		for _, s := range list {
			rows = append(rows, result{"id": s.ID, "target": s.Target, "model": s.Model, "site": s.Site, "state": s.State, "created_at": s.Created / 1e9, "restore_file": s.Launcher})
		}
		return result{"backups": rows}, nil
	}
	if args[0] != "rollback" {
		return nil, problem("invalid_arguments")
	}
	id, target := "", ""
	if len(args) == 3 && args[1] == "--id" && idPattern.MatchString(args[2]) {
		id = args[2]
	} else if len(args) == 3 && args[1] == "--target" && args[2] != "" {
		target = args[2]
	} else if len(args) != 1 {
		return nil, problem("invalid_arguments")
	}
	for _, s := range list {
		if id != "" && s.ID != id || target != "" && target != s.Target {
			continue
		}
		if target != "" && !strings.HasPrefix(target, "assistant-") {
			home, e := os.UserHomeDir()
			if e != nil {
				return nil, storage
			}
			current, e := a.targetPath(home, s.KeyID, target)
			if e != nil {
				return nil, e
			}
			if current != s.ConfigPath {
				continue
			}
		}
		if s.State == "reverted" {
			if id != "" {
				return result{"state": "already_restored", "id": id}, nil
			}
			continue
		}
		if s.Site != a.site {
			return nil, configConflict
		}
		for _, f := range s.Files {
			for _, other := range list {
				if other.ID == s.ID || other.State == "reverted" {
					continue
				}
				if f.Path == other.Token && f.Before == "" {
					return nil, problem("credential_in_use")
				}
				if other.Created > s.Created {
					for _, changed := range other.Files {
						if f.Path == changed.Path {
							return nil, configConflict
						}
					}
				}
			}
		}
		if e = a.restoreFiles(s.Files); e != nil {
			return nil, e
		}
		s.State = "reverted"
		if e = a.saveSnapshot(s); e != nil {
			return nil, e
		}
		return result{"state": "restored", "target": s.Target, "id": s.ID}, nil
	}
	return nil, problem("backup_not_found")
}

func (a app) mcpDigest(raw []byte, field string) (string, error) {
	doc, e := configObject(raw)
	if e != nil {
		return "", e
	}
	if field == "mcp.servers" {
		return a.mcpDigest(doc["mcp"], "servers")
	}
	rows, e := configObject(doc[field])
	if e != nil {
		return "", e
	}
	entry, ok := rows[a.mcpName()]
	if !ok {
		return "", nil
	}
	value, e := configObject(entry)
	if e != nil {
		return "", e
	}
	canonical, e := json.Marshal(value)
	if e != nil {
		return "", configUnsafe
	}
	return digest(canonical), nil
}
func (a app) restoreMCPEntry(now, old []byte, field string) ([]byte, error) {
	doc, e := configObject(now)
	if e != nil {
		return nil, e
	}
	prev, e := configObject(old)
	if e != nil {
		return nil, e
	}
	if field == "mcp.servers" {
		nested, err := a.restoreMCPEntry(doc["mcp"], prev["mcp"], "servers")
		if err != nil {
			return nil, err
		}
		if string(bytes.TrimSpace(nested)) == "{}" && prev["mcp"] == nil {
			delete(doc, "mcp")
		} else {
			doc["mcp"] = nested
		}
		return formattedJSON(doc)
	}
	rows, e := configObject(doc[field])
	if e != nil {
		return nil, e
	}
	before, e := configObject(prev[field])
	if e != nil {
		return nil, e
	}
	if v, ok := before[a.mcpName()]; ok {
		rows[a.mcpName()] = v
	} else {
		delete(rows, a.mcpName())
	}
	if len(rows) == 0 && prev[field] == nil {
		delete(doc, field)
	} else {
		doc[field], _ = json.Marshal(rows)
	}
	return formattedJSON(doc)
}
