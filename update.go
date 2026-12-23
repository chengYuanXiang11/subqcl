package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Select only explicit beta builds. Never let a stale dist-tag downgrade
// an installed client, and never execute package lifecycle scripts.
const packageVersion = version + "-beta.0"

var betaPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})-beta\.(0|[1-9][0-9]{0,7})$`)

func compareBeta(next string) (int, error) {
	x, y := betaPattern.FindStringSubmatch(next), betaPattern.FindStringSubmatch(packageVersion)
	if x == nil || y == nil {
		return 0, protocol
	}
	for i := 1; i <= 4; i++ {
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
	if len(args) > 1 || len(args) == 1 && args[0] != "--check" {
		return nil, problem("invalid_arguments")
	}
	dir, e := os.MkdirTemp("", "subqcl-update-*")
	if e != nil {
		return nil, storage
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	remote, e := npmCommand(ctx, dir, "view", "subqcl@beta", "version", "--prefer-online")
	if e != nil {
		return nil, e
	}
	diff, e := compareBeta(remote)
	if e != nil {
		return nil, e
	}
	out := result{"current": packageVersion, "available": remote, "newer": diff > 0, "changed": false}
	if diff <= 0 || len(args) > 0 {
		return out, nil
	}
	root, e := npmCommand(ctx, dir, "root", "--global")
	if e != nil {
		return nil, e
	}
	exe, e := os.Executable()
	if e != nil {
		return nil, storage
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return nil, storage
	}
	rel, e := filepath.Rel(filepath.Join(root, "subqcl"), exe)
	if e != nil || !filepath.IsLocal(rel) || !strings.HasPrefix(rel, "node_modules"+string(os.PathSeparator)) {
		out["state"] = "manual"
		out["hint"] = "Only a global npm installation can self-update. Use a matching native release or npm install -g subqcl@" + remote + " --include=optional --ignore-scripts"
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
	out["next"] = fmt.Sprintf(a.cli()+" install --client <client>  (%s)", remote)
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
