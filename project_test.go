package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProjectOnlyWritesIgnoredLocalFile(t *testing.T) {
	a, _ := localConfig(t, "env")
	root := t.TempDir()
	t.Chdir(root)
	run := func(args ...string) {
		t.Helper()
		if out, e := exec.Command("git", args...).CombinedOutput(); e != nil {
			t.Fatalf("git: %v %s", e, out)
		}
	}
	install := func() (result, error) { return a.installTarget(55, "project", "model-a", testConfigKey) }
	path := filepath.Join(root, ".env.local")
	if _, e := install(); e != problem("project_not_private") {
		t.Fatalf("non project: %v", e)
	}
	run("init", "-q")
	if _, e := install(); e != problem("project_not_private") {
		t.Fatalf("unignored: %v", e)
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("wrote unignored file")
	}
	if e := os.WriteFile(".gitignore", []byte(".env.local\n"), 0600); e != nil {
		t.Fatal(e)
	}
	old := []byte("# preserve\r\nOTHER=value\r\n")
	if e := os.WriteFile(path, old, 0600); e != nil {
		t.Fatal(e)
	}
	out, e := install()
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(out)
	if bytes.Contains(b, []byte(testConfigKey)) || !bytes.Equal(old, readPrivateConfig(t, out["backup"].(string))) {
		t.Fatal("unsafe response or incorrect backup")
	}
	data := readPrivateConfig(t, path)
	if string(data) != string(old)+"TOK_API_KEY="+testConfigKey+"\r\nTOK_BASE_URL="+a.site+"/v1\r\nTOK_MODEL=model-a\r\n" {
		t.Fatal("bad project merge")
	}
	if out, e = install(); e != nil || out["backup"] != nil || !bytes.Equal(data, readPrivateConfig(t, path)) {
		t.Fatal("not idempotent")
	}
	if _, e = a.installTarget(55, "project", "model-b", testConfigKey); e != configConflict {
		t.Fatal("overwrote existing choice")
	}
	run("add", "-f", ".env.local")
	if _, e = install(); e != problem("project_not_private") {
		t.Fatalf("tracked: %v", e)
	}
}

func TestTargetAuto(t *testing.T) {
	for _, flag := range []string{"CODEX_THREAD_ID", "CLAUDECODE", "WORKBUDDY", "OPENCODE"} {
		t.Setenv(flag, "")
	}
	if _, e := resolveTarget("auto"); e != problem("target_required") {
		t.Fatal("ambiguous host selected")
	}
	t.Setenv("CODEX_THREAD_ID", "test")
	if name, e := resolveTarget("auto"); name != "codex" || e != nil {
		t.Fatal("missed codex context")
	}
	t.Setenv("CLAUDECODE", "1")
	if _, e := resolveTarget("auto"); e != problem("target_required") {
		t.Fatal("ambiguous hosts selected")
	}
}
