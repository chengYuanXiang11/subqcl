package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// Detect extra installations without executing unrelated PATH binaries.
func installations() []string {
	var paths []string
	dirs := filepath.SplitList(os.Getenv("PATH"))
	if home, e := os.UserHomeDir(); e == nil {
		extra, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin"))
		dirs = append(dirs, extra...)
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, bin := range []string{"subqcl", "subqcl.cmd", "subqcl.exe"} {
			p := filepath.Join(dir, bin)
			if st, e := os.Stat(p); e == nil && st.Mode().IsRegular() && !slices.Contains(paths, p) {
				paths = append(paths, p)
			}
		}
	}
	return paths
}

func (a app) withoutMCP(client string, b []byte) ([]byte, error) {
	name := a.mcpName()
	path := filepath.Join(a.dir, "bin", "subqcl-"+strings.Repeat("0", 24))
	if isCodex(client) {
		var doc map[string]any
		if toml.Unmarshal(b, &doc) != nil {
			return nil, configUnsafe
		}
		servers, _ := doc["mcp_servers"].(map[string]any)
		row, ok := servers[name]
		if !ok {
			return b, nil
		}
		if !a.ownedEntry(client, path, row) {
			return nil, configConflict
		}
		block, e := toml.Marshal(map[string]any{"mcp_servers": map[string]any{name: row}})
		if e != nil {
			return nil, configUnsafe
		}
		block = bytes.TrimPrefix(block, []byte("[mcp_servers]\n"))
		if bytes.Count(b, block) != 1 {
			return nil, configConflict
		}
		after := bytes.Replace(b, block, nil, 1)
		delete(servers, name)
		var check map[string]any
		if toml.Unmarshal(after, &check) != nil {
			return nil, configConflict
		}
		if len(servers) == 0 && check["mcp_servers"] == nil {
			delete(doc, "mcp_servers")
		}
		if !sameJSON(check, doc) {
			return nil, configConflict
		}
		return after, nil
	}
	field := mcpField(client)
	obj, err := configObject(b)
	if err != nil {
		return nil, err
	}
	for _, k := range strings.Split(field, ".") {
		if obj["$include"] != nil {
			return nil, configConflict
		}
		obj, err = configObject(obj[k])
		if err != nil {
			return nil, err
		}
	}
	val, ok := obj[name]
	if !ok {
		return b, nil
	}
	var row map[string]any
	if json.Unmarshal(val, &row) != nil || !a.ownedEntry(client, path, row) {
		return nil, configConflict
	}
	return a.restoreMCPEntry(b, nil, field)
}

func unchangedSkill(home, root string) bool {
	if filepath.Base(root) != "subqcl" || checkSetupParent(home, filepath.Join(root, "SKILL.md"), false) != nil {
		return false
	}
	found := false
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if e.IsDir() {
			if rel == "." || rel == "clients" || rel == "references" {
				return nil
			}
			return configConflict
		}
		b, st, err := readConfig(p)
		if err != nil || st == nil {
			return configUnsafe
		}
		if rel == "SKILL.md" {
			found = true
			if bytes.Equal(b, skillSource) || knownSkill(b) {
				return nil
			}
		} else {
			rel = filepath.ToSlash(rel)
			want, err := skillAssets.ReadFile("skill/" + rel)
			if err == nil && (bytes.Equal(want, b) || slices.Contains(priorReferences[rel], digest(b))) {
				return nil
			}
		}
		return configConflict
	})
	return found && err == nil
}

func (a app) uninstallClient(args []string) (result, error) {
	spec := command{fields: "client confirm:boolean remove_skill:boolean npm_global:boolean"}
	in, e := spec.arguments(args)
	if e != nil {
		return nil, e
	}
	client, _ := in["client"].(string)
	out := result{"state": "preview", "changed": false, "site": a.site, "cli_installations": installations(), "npm_global_only": "npm uninstall -g subqcl --ignore-scripts", "authorization": "preserved", "hint": "只移除本站托管的 MCP。共享 Skill 需显式 --remove-skill。仅本人明确要求时另执行 revoke 或卸载相应 Node 环境的包。保留配置、授权、原生程序和恢复点。"}
	if client == "" {
		if len(in) > 0 {
			return nil, problem("invalid_arguments")
		}
		out["next"] = a.cli() + " uninstall --client CLIENT"
		return out, nil
	}
	if isCodex(client) && os.Getenv("T3_ACP_MCP_NODE") != "" {
		return nil, problem("host_managed_mcp")
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return nil, storage
	}
	paths, e := clientPaths(home, client)
	if e != nil {
		return nil, e
	}
	if paths.config == "" || checkSetupParent(home, paths.config, false) != nil {
		return nil, configUnsafe
	}
	confirm := in["confirm"] == true
	if confirm {
		if e = ensureDir(home, a.dir); e != nil {
			return nil, e
		}
		unlock, err := a.sessionLock(false)
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	b, st, e := readConfig(paths.config)
	if e != nil {
		return nil, e
	}
	var changes []change
	if st != nil {
		clean, e := a.withoutMCP(client, b)
		if e != nil {
			return nil, e
		}
		if !bytes.Equal(clean, b) {
			changes = append(changes, change{paths.config, st, b, clean})
		}
	}
	out["target"] = "assistant-" + client
	out["remove_mcp"] = len(changes) > 0
	out["server_name"] = a.mcpName()
	removeSkill := in["remove_skill"] == true && paths.skill != ""
	root := filepath.Dir(paths.skill)
	if removeSkill {
		if _, err := os.Lstat(root); os.IsNotExist(err) {
			removeSkill = false
		} else if !unchangedSkill(home, root) {
			return nil, configConflict
		}
	}
	out["remove_skill"] = removeSkill
	removePackage := in["npm_global"] == true
	if removePackage {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		dir, e := os.MkdirTemp("", "subqcl-uninstall-*")
		if e != nil {
			return nil, storage
		}
		defer os.RemoveAll(dir)
		root, err := npmCommand(ctx, dir, "root", "--global")
		if err != nil {
			return nil, err
		}
		exe, err := os.Executable()
		if err != nil {
			return nil, storage
		}
		if !currentNpmPackage(root, exe) {
			return nil, problem("npm_prefix_mismatch")
		}
		out["remove_package"] = filepath.Join(root, "subqcl")
		out["hint"] = "只移除本次运行对应的全局包。其他 Node 环境、设备授权和客户端备份保留。"
	}
	if !confirm {
		return out, nil
	}
	var dest string
	if removeSkill {
		if e = ensureDir(home, a.recoveryDir()); e != nil {
			return nil, e
		}
		dir, err := os.MkdirTemp(a.recoveryDir(), "skill-uninstall-")
		if err != nil {
			return nil, storage
		}
		dest = filepath.Join(dir, "subqcl")
		if os.Rename(root, dest) != nil {
			return nil, storage
		}
	}
	out, e = a.applyChanges(out, "", changes)
	if e != nil {
		if removeSkill && os.Rename(dest, root) != nil {
			return nil, problem("recovery_required")
		}
		return nil, e
	}
	if removeSkill {
		out["skill_backup"] = dest
		out["changed"] = true
	}
	out["state"] = "detached"
	if removePackage {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		dir, err := os.MkdirTemp("", "subqcl-delete-package-*")
		if err == nil {
			defer os.RemoveAll(dir)
			// Pin the npm prefix from the preview inside this invocation.
			path := out["remove_package"].(string)
			prefix := filepath.Dir(filepath.Dir(path))
			if runtime.GOOS != "windows" {
				prefix = filepath.Dir(prefix)
			}
			_, err = npmCommand(ctx, dir, "uninstall", "--global", "--prefix", prefix, "subqcl")
			if _, check := os.Lstat(path); !os.IsNotExist(check) {
				err = storage
			}
		}
		if err != nil {
			out["partial"] = true
			out["error"] = "npm_uninstall_unverified"
			out["hint"] = "客户端已处理。请核对当前 Node 的全局包，不自动重试。"
		} else {
			out["state"] = "uninstalled"
			out["changed"] = true
		}
	}
	return out, nil
}

// Do not remove a different version from another Node prefix or an npx cache.
func currentNpmPackage(root, exe string) bool {
	if !filepath.IsAbs(root) || filepath.Base(root) != "node_modules" || (runtime.GOOS != "windows" && filepath.Base(filepath.Dir(root)) != "lib") {
		return false
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return false
	}
	pkg := filepath.Join(root, "subqcl")
	if st, e := os.Lstat(pkg); e != nil || !st.IsDir() {
		return false
	}
	rel, e := filepath.Rel(filepath.Join(pkg, "node_modules"), exe)
	return e == nil && filepath.IsLocal(rel) && strings.HasPrefix(rel, "subqcl-")
}
