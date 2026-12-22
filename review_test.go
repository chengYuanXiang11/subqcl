package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRestoreExecuteBitOnlyForVerifiedNative(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses ACLs")
	}
	p := filepath.Join(t.TempDir(), "managed")
	b := []byte("fixture")
	if os.WriteFile(p, b, 0600) != nil {
		t.Fatal("fixture")
	}
	if ensureNative(p, b, false) == nil {
		t.Fatal("check ignored lost execute permission")
	}
	if ensureNative(p, []byte("altered"), true) == nil {
		t.Fatal("executed mismatched data")
	}
	if e := ensureNative(p, b, true); e != nil {
		t.Fatal(e)
	}
	fi, _ := os.Stat(p)
	if fi.Mode().Perm() != 0700 {
		t.Fatal("execute bit not repaired")
	}
}

func TestCandidateAndPostSwitchFailureRetainPrevious(t *testing.T) {
	for _, at := range []string{"candidate", "live", "timeout", "success"} {
		t.Run(at, func(t *testing.T) {
			base := t.TempDir()
			live := filepath.Join(base, "live")
			candidate := filepath.Join(base, "candidate")
			for d, label := range map[string]string{live: "previous", candidate: "next"} {
				if os.Mkdir(d, 0700) != nil || os.WriteFile(filepath.Join(d, "binary"), []byte(label), 0600) != nil {
					t.Fatal("fixture")
				}
			}
			keep, e := promoteRelease(live, candidate, filepath.Join(base, "backup"), func(d string) error {
				if at == "timeout" {
					return context.DeadlineExceeded
				}
				if filepath.Base(d) == at {
					return errors.New("broken")
				}
				return nil
			})
			if keep || (e == nil) != (at == "success") {
				t.Fatal(keep, e)
			}
			b, err := os.ReadFile(filepath.Join(live, "binary"))
			if err != nil || string(b) != (map[bool]string{true: "next", false: "previous"})[at == "success"] {
				t.Fatal("lost previous")
			}
		})
	}
}

func TestReleaseProbeRejectsWrapperOnlySuccess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix fixture")
	}
	for _, mode := range []string{"missing", "permission", "wrong_version", "timeout", "valid"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			os.Mkdir(bin, 0700)
			script := `if(process.argv[2]==="--version")console.log("0.5.1-beta.0");else { const x=require("child_process").spawnSync(__dirname+"/native",["--help"]);if(x.status!==0)process.exit(1);process.stdout.write(x.stdout) }`
			if os.WriteFile(filepath.Join(bin, "subqcl.cjs"), []byte(script), 0600) != nil {
				t.Fatal("fixture")
			}
			if mode != "missing" {
				v := "0.5.1"
				if mode == "wrong_version" {
					v = "0.4.0"
				}
				body := fmt.Sprintf("#!/bin/sh\necho '{\"site\":%q,\"version\":%q,\"commands\":[\"me\"]}'\n", origin, v)
				perm := os.FileMode(0700)
				if mode == "permission" {
					perm = 0600
				}
				if os.WriteFile(filepath.Join(bin, "native"), []byte(body), perm) != nil {
					t.Fatal("fixture")
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if mode == "timeout" {
				cancel()
			}
			err := verifyRelease(ctx, dir, dir, "0.5.1-beta.0")
			if (err == nil) != (mode == "valid") {
				t.Fatal(mode, err)
			}
		})
	}
}

func TestGatewayVerifyRequiresMatchingSnapshot(t *testing.T) {
	a, path := targetFixture(t, "workbuddy", "[]")
	original := a.site
	a.site = origin
	for _, state := range []string{"not_configured", "different_configuration", "files_verified", "configuration_changed"} {
		switch state {
		case "different_configuration":
			if _, e := a.installTarget(32, "workbuddy", "other", testConfigKey); e != nil {
				t.Fatal(e)
			}
		case "files_verified":
			if _, e := a.installTarget(55, "workbuddy", "demo", testConfigKey); e != nil {
				t.Fatal(e)
			}
		case "configuration_changed":
			if os.WriteFile(path, []byte("[]"), 0600) != nil {
				t.Fatal("fixture")
			}
		}
		out := result{"file": path, "mode": "direct", "target": "workbuddy", "key_id": int64(55), "model": "demo"}
		if e := a.matchSnapshot(out); e != nil || out["state"] != state {
			t.Fatal(state, out, e)
		}
	}
	a.site = original
	if e := os.WriteFile(path, []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	if err := a.directPreview(55, "workbuddy", "demo", result{}, nil); err != configUnsafe {
		t.Fatal(err)
	}
	if _, e := a.run([]string{"gateway", "disconnect", "--target", "ccswitch"}); e == nil {
		t.Fatal("unexpected direct disconnect")
	}
	if strings.Contains(string(readPrivateConfig(t, path)), testConfigKey) {
		t.Fatal("unexpected write")
	}
}

func TestWorkBuddyToolSupport(t *testing.T) {
	for _, state := range []string{"true", "false", "unknown"} {
		t.Run(state, func(t *testing.T) {
			a, path := targetFixture(t, "workbuddy", "[]")
			var tools *bool
			if state != "unknown" {
				v := state == "true"
				tools = &v
			}
			if _, e := a.installWithCapabilities(55, "workbuddy", "example", testConfigKey, tools); e != nil {
				t.Fatal(e)
			}
			var rows []map[string]json.RawMessage
			if e := json.Unmarshal(readPrivateConfig(t, path), &rows); e != nil || len(rows) != 1 {
				t.Fatal(e)
			}
			got, ok := rows[0]["supportsToolCall"]
			if state == "unknown" && ok || state != "unknown" && string(got) != state {
				t.Fatal("wrong tool flag")
			}
			if os.WriteFile(path, []byte(`[{}]`), 0600) != nil {
				t.Fatal("fixture")
			}
			if e := a.directPreview(55, "workbuddy", "example", result{}, nil); e != configUnsafe {
				t.Fatal(e)
			}
			if os.WriteFile(path, []byte(`[{"id":"example","vendor":"Custom","url":"https://other.invalid","apiKey":"keep"}]`), 0600) != nil {
				t.Fatal("fixture")
			}
			if e := a.directPreview(55, "workbuddy", "example", result{}, nil); e != configConflict {
				t.Fatal(e)
			}
		})
	}
}
func TestProjectCannotVerifyOrUndoAnotherProject(t *testing.T) {
	a, _ := localConfig(t, "env")
	initProject := func() string {
		dir := t.TempDir()
		t.Chdir(dir)
		if e := exec.Command("git", "init", "-q").Run(); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(".gitignore", []byte(".env.local\n"), 0600); e != nil {
			t.Fatal(e)
		}
		cwd, _ := os.Getwd()
		return filepath.Join(cwd, ".env.local")
	}
	first := initProject()
	if _, e := a.installTarget(55, "project", "demo", testConfigKey); e != nil {
		t.Fatal(e)
	}
	second := initProject()
	report := result{"target": "project", "key_id": int64(55), "model": "demo", "mode": "direct", "file": second}
	if e := a.matchSnapshot(report); e != nil || report["state"] != "not_configured" {
		t.Fatal(e, report)
	}
	if _, e := a.run([]string{"gateway", "disconnect", "--target", "project"}); e != problem("backup_not_found") {
		t.Fatal(e)
	}
	if _, e := os.Stat(first); e != nil {
		t.Fatal("original project modified")
	}
}
func TestAlternateHomeAndSharedCredential(t *testing.T) {
	a, _ := targetFixture(t, "codex", "")
	if _, e := a.installTarget(55, "codex", "demo", testConfigKey); e != nil {
		t.Fatal(e)
	}
	second, e := a.installTarget(55, "opencode", "demo", testConfigKey)
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("CODEX_HOME", filepath.Join(os.Getenv("HOME"), ".alternate"))
	if _, e = a.run([]string{"gateway", "disconnect", "--target", "codex"}); e != problem("backup_not_found") {
		t.Fatal(e)
	}
	if e = os.Remove(tokenPath(a.dir, 55)); e != nil {
		t.Fatal(e)
	}
	report := result{"target": "opencode", "mode": "direct", "key_id": int64(55), "model": "demo", "file": second["file"]}
	if e = a.matchSnapshot(report); e != nil || report["state"] != "configuration_changed" {
		t.Fatal(e, report)
	}
}

func TestWorkBuddyExistingExplicitToolMismatch(t *testing.T) {
	for _, prior := range []bool{true, false} {
		a, path := targetFixture(t, "workbuddy", "[]")
		if _, e := a.installWithCapabilities(55, "workbuddy", "demo", testConfigKey, &prior); e != nil {
			t.Fatal(e)
		}
		before := readPrivateConfig(t, path)
		current := !prior
		if e := a.directPreview(55, "workbuddy", "demo", result{}, &current); e != configConflict {
			t.Fatal(e)
		}
		if out, e := a.installWithCapabilities(55, "workbuddy", "demo", testConfigKey, &current); e != configConflict || out != nil {
			t.Fatal("misleading success", e)
		}
		if string(readPrivateConfig(t, path)) != string(before) {
			t.Fatal("edited existing model")
		}
	}
}
