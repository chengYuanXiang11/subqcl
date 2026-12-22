package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const testConfigKey = "never-display_fixture-1234567890"

func readPrivateConfig(t *testing.T, path string) []byte {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !private(info) || (os.PathSeparator == '/' && info.Mode().Perm() != 0600) {
		t.Fatalf("expected a private regular configuration file: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func checkClaudeConfig(t *testing.T, path, site, traffic string) {
	t.Helper()
	var doc struct{ Env map[string]string }
	if json.Unmarshal(readPrivateConfig(t, path), &doc) != nil ||
		doc.Env["ANTHROPIC_AUTH_TOKEN"] != testConfigKey ||
		doc.Env["ANTHROPIC_BASE_URL"] != site ||
		doc.Env["CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"] != traffic {
		t.Fatal("Claude Code settings do not match the selected credential and site")
	}
}

func localConfig(t *testing.T, target string) (app, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a := app{site: "https://127.0.0.1:8443", dir: filepath.Join(home, ".config", "subqcl")}
	if err := os.MkdirAll(a.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if target == "claude" {
		return a, filepath.Join(home, ".claude", "settings.json")
	}
	return a, filepath.Join(a.dir, "keys", "55.env")
}

func TestKeyConfigurePreservesSettings(t *testing.T) {
	a, path := localConfig(t, "claude")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const old = `{"permissions":{"allow":["Read"]},"counter":9007199254740993,"env":{"OTHER":"keep","CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC":"0"}}`
	if err := os.WriteFile(path, []byte(old), 0644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := a.installKey(55, "claude", testConfigKey); err != nil {
			t.Fatal(err)
		}
		checkClaudeConfig(t, path, a.site, "0")
		var doc struct {
			Permissions struct{ Allow []string }
			Counter     int64
			Env         map[string]string
		}
		if json.Unmarshal(readPrivateConfig(t, path), &doc) != nil || doc.Counter != 9007199254740993 ||
			len(doc.Permissions.Allow) != 1 || doc.Permissions.Allow[0] != "Read" || doc.Env["OTHER"] != "keep" {
			t.Fatal("existing Claude Code settings were lost")
		}
	}
}

func TestKeyConfigureRefusesOverwrite(t *testing.T) {
	for _, tc := range []struct {
		name, target, original string
		want                   problem
	}{
		{"env", "env", "TOK_API_KEY=never-display\n", configConflict},
		{"token", "claude", `{"env":{"ANTHROPIC_AUTH_TOKEN":"never-display"}}`, configConflict},
		{"api_key", "claude", `{"env":{"ANTHROPIC_API_KEY":"never-display"}}`, configConflict},
		{"site", "claude", `{"env":{"ANTHROPIC_BASE_URL":"https://127.0.0.1:8444"}}`, configConflict},
		{"broken", "claude", `{"env":`, configUnsafe},
		{"empty", "claude", "", configUnsafe},
		{"null", "claude", "null", configUnsafe},
		{"duplicate_env", "claude", `{"env":{"A":"a"},"env":{}}`, configUnsafe},
		{"duplicate_token", "claude", `{"env":{"ANTHROPIC_AUTH_TOKEN":"old","ANTHROPIC_AUTH_TOKEN":"never-display_fixture-1234567890"}}`, configUnsafe},
		{"null_env", "claude", `{"env":null}`, configUnsafe},
		{"array_env", "claude", `{"env":[]}`, configUnsafe},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, path := localConfig(t, tc.target)
			if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.original), 0600); err != nil {
				t.Fatal(err)
			}
			if got, err := a.installKey(55, tc.target, testConfigKey); err != tc.want || got != nil {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
			if string(readPrivateConfig(t, path)) != tc.original {
				t.Fatal("configuration modified after failure")
			}
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil || len(entries) != 1 {
				t.Fatal("unexpected files after failure")
			}
		})
	}
}

func TestKeyConfigureRejectsSymlinks(t *testing.T) {
	for _, target := range []string{"env", "claude"} {
		for _, kind := range []string{"file", "directory"} {
			t.Run(target+"/"+kind, func(t *testing.T) {
				a, path := localConfig(t, target)
				outside := filepath.Join(t.TempDir(), filepath.Base(path))
				source, link := filepath.Dir(outside), filepath.Dir(path)
				if kind == "file" {
					source, link = outside, path
					if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(outside, []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(source, link); err != nil {
					if os.PathSeparator == '\\' {
						t.Skip("symlinks unavailable")
					}
					t.Fatal(err)
				}
				if got, err := a.installKey(55, target, testConfigKey); err != configUnsafe || got != nil {
					t.Fatalf("expected unsafe_config for symlink, got %v", err)
				}
				if dest, err := os.Readlink(link); err != nil || dest != source || !bytes.Equal(readPrivateConfig(t, outside), []byte("{}")) {
					t.Fatal("symlink or target changed")
				}
			})
		}
	}
}
