package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Select only stable releases. Never let a stale dist-tag downgrade
// an installed client, and never execute package lifecycle scripts.
const packageVersion = version

var releasePattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})$`)

func compareRelease(next string) (int, error) {
	x, y := releasePattern.FindStringSubmatch(next), releasePattern.FindStringSubmatch(packageVersion)
	if x == nil || y == nil {
		return 0, protocol
	}
	for i := 1; i <= 3; i++ {
		n, _ := strconv.Atoi(x[i])
		current, _ := strconv.Atoi(y[i])
		if n != current {
			return n - current, nil
		}
	}
	return 0, nil
}

func npmCommand(ctx context.Context, dir string, args ...string) (string, error) {
	program, e := exec.LookPath("npm")
	if runtime.GOOS == "windows" {
		program, e = exec.LookPath("node.exe")
		args = append([]string{filepath.Join(filepath.Dir(program), "node_modules", "npm", "bin", "npm-cli.js")}, args...)
	}
	if e != nil || !filepath.IsAbs(program) {
		return "", problem("npm_unavailable")
	}
	cmd := exec.CommandContext(ctx, program, append(args, "--ignore-scripts", "--registry=https://registry.npmjs.org/", "--logs-max=0", "--no-fund", "--no-audit")...)
	cmd.Dir = dir
	output, e := cmd.Output()
	if e != nil {
		return "", problem("npm_operation_failed")
	}
	return strings.TrimSpace(string(output)), nil
}

func (a app) update(args []string) (result, error) {
	if len(args) > 0 && (args[0] == "--later" || args[0] == "--skip") {
		if len(args) > 2 {
			return nil, problem("invalid_arguments")
		}
		version := ""
		if len(args) == 2 {
			version = args[1]
		}
		return a.deferUpdate(args[0], version, time.Now())
	}
	check := false
	client := ""
	for len(args) > 0 {
		switch {
		case args[0] == "--check" && !check:
			check = true
			args = args[1:]
		case args[0] == "--client" && client == "" && len(args) > 1 && slices.Contains(localClients, args[1]):
			client = args[1]
			args = args[2:]
		default:
			return nil, problem("invalid_arguments")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	lookup, end := context.WithTimeout(ctx, 10*time.Second)
	remote, topics, e := readLatest(lookup, &http.Client{})
	end()
	if e != nil {
		return nil, problem("update_check_failed")
	}
	diff, e := compareRelease(remote)
	if e != nil {
		return nil, e
	}
	now := time.Now().Unix()
	_ = a.editRelease(func(s *releaseState) bool {
		s.Attempt = now
		s.Checked = now
		s.Latest = remote
		s.Topics = safeTopics(topics)
		if diff > 0 {
			s.Shown = remote
		}
		return true
	})
	out := result{"current": packageVersion, "available": remote, "newer": diff > 0, "changed": false, "cli_installations": installations()}
	if v := releaseHighlights(topics); diff > 0 && len(v) > 0 {
		out["highlights"] = v
	}
	if check {
		if client != "" {
			a.checkInstalledClient(client, out)
		}
		return out, nil
	}
	if client == "" {
		client, _ = resolveTarget("auto")
	}
	if diff <= 0 {
		if client != "" {
			a.recordInstalled(packageVersion)
			a.syncUpdatedClient(ctx, out, client, "")
		}
		return out, nil
	}
	dir, e := os.MkdirTemp("", "subqcl-update-*")
	if e != nil {
		return nil, storage
	}
	defer os.RemoveAll(dir)
	root, e := npmCommand(ctx, dir, "root", "--global")
	if e == problem("npm_unavailable") {
		out["state"] = "manual"
		out["hint"] = "请从当前站点下载新版原生包，校验后同步当前客户端。"
		return out, nil
	}
	if e != nil {
		return nil, e
	}
	exe, e := os.Executable()
	if e != nil {
		return nil, storage
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil && !os.IsNotExist(e) {
		return nil, storage
	}
	rel, pathErr := filepath.Rel(filepath.Join(root, "subqcl"), exe)
	if e != nil || pathErr != nil || !filepath.IsLocal(rel) || !strings.HasPrefix(rel, "node_modules"+string(os.PathSeparator)) {
		// Managed native copies and npx launches do not own a global prefix.
		out["state"] = "manual"
		out["next_action"] = "install_client"
		if client == "" {
			client = "CLIENT"
			out["next_action"] = "choose_client"
		}
		out["next_argv"] = append(append([]string{"npx"}, a.npxArgs(remote, "install")...), "--client", client)
		out["hint"] = "独立安装请按 next_argv 同步当前客户端，CLIENT 换成当前宿主。保留授权，无需全局安装。也可从本站下载校验后的原生包。"
		return out, nil
	}
	// Stage under the same filesystem. The existing global bin shims continue
	// to point to the same package path after promotion.
	stage, e := os.MkdirTemp(filepath.Dir(root), ".subqcl-upgrade-")
	if e != nil {
		return nil, storage
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(stage)
		}
	}()
	if _, e = npmCommand(ctx, dir, "install", "--global", "--prefix", stage, "subqcl@"+remote, "--include=optional"); e != nil {
		return nil, e
	}
	candidate := filepath.Join(stage, "lib", "node_modules", "subqcl")
	if runtime.GOOS == "windows" {
		candidate = filepath.Join(stage, "node_modules", "subqcl")
	}
	probe := func(folder string) error { return verifyRelease(ctx, folder, dir, remote) }
	keep, e = promoteRelease(filepath.Join(root, "subqcl"), candidate, filepath.Join(stage, "previous"), probe)
	if e != nil {
		if keep {
			return result{"changed": true, "state": "recovery_required", "previous": filepath.Join(stage, "previous")}, nil
		}
		return nil, e
	}
	out["changed"] = true
	out["state"] = "updated"
	out["installed"] = remote
	a.recordInstalled(remote)
	if client == "" {
		out["next"] = a.cli() + " install --client <client>"
		out["hint"] = "CLI 已更新。请选择要同步 Skill 和本地 MCP 的客户端。"
	} else {
		a.syncUpdatedClient(ctx, out, client, filepath.Join(root, "subqcl"))
	}
	return out, nil
}

func verifyRelease(ctx context.Context, folder, work, remote string) error {
	node, e := exec.LookPath("node")
	if e != nil || !filepath.IsAbs(node) {
		return problem("npm_unavailable")
	}
	run := func(arg string) ([]byte, error) {
		probe := exec.CommandContext(ctx, node, filepath.Join(folder, "bin", "subqcl.cjs"), arg)
		probe.Dir = work
		return probe.Output()
	}
	raw, e := run("--version")
	if e != nil || strings.TrimSpace(string(raw)) != remote {
		return problem("update_verification_failed")
	}
	// --version is handled by the JS wrapper. --help must launch the binary.
	b, e := run("--help")
	var info struct {
		Version  string   `json:"version"`
		Site     string   `json:"site"`
		Commands []string `json:"commands"`
	}
	if e != nil || json.Unmarshal(b, &info) != nil || info.Version != strings.Split(remote, "-")[0] || info.Site != origin || len(info.Commands) == 0 {
		return problem("update_verification_failed")
	}
	return nil
}

func promoteRelease(live, candidate, previous string, probe func(string) error) (bool, error) {
	for _, path := range []string{candidate, live} {
		st, e := os.Lstat(path)
		if e != nil || !st.IsDir() || !trustedConfigPath(st) {
			return false, configUnsafe
		}
	}
	if e := probe(candidate); e != nil {
		return false, e
	}
	if os.Rename(live, previous) != nil {
		return false, storage
	}
	e := os.Rename(candidate, live)
	if e == nil {
		if e = probe(live); e == nil {
			return false, nil
		}
		if os.Rename(live, candidate) != nil {
			return true, storage
		}
	}
	if os.Rename(previous, live) != nil {
		return true, storage
	}
	return false, problem("update_verification_failed")
}
