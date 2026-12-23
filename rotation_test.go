package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRotateAndRestore(t *testing.T) {
	for _, target := range []string{"workbuddy", "opencode", "codex", "codex-desktop", "claude", "env", "project"} {
		t.Run(target, func(t *testing.T) {
			original := ""
			if target == "workbuddy" {
				original = `[{"id":"unrelated","apiKey":"other","name":"unchanged"}]`
			}
			a, _ := targetFixture(t, target, original)
			if target == "project" {
				t.Chdir(t.TempDir())
				if exec.Command("git", "init", "-q").Run() != nil || os.WriteFile(".gitignore", []byte(".env.local\n"), 0600) != nil || os.WriteFile(".env.local", []byte("OTHER=unchanged\r\n"), 0600) != nil {
					t.Fatal("git fixture")
				}
			}
			first, e := a.installTarget(70, target, "glm-5.3", testConfigKey)
			if e != nil {
				t.Fatal(e)
			}
			path := first["file"].(string)
			initial := readPrivateConfig(t, path)
			prior, e := a.rotationSource(target, first["backup_id"].(string))
			if e != nil {
				t.Fatal(e)
			}
			same, e := a.replaceCredential(*prior, 70, testConfigKey)
			if e != nil || same["changed"] != false {
				t.Fatal(e)
			}
			id := int64(181)
			if target == "env" || target == "codex" {
				id = 70
			}
			if target == "codex" {
				if _, e = a.installTarget(70, "opencode", "glm-5.3", testConfigKey); e != nil {
					t.Fatal(e)
				}
			}
			const newSecret = "rotated-private-value"
			out, e := a.replaceCredential(*prior, id, newSecret)
			if e != nil || out["changed"] != true || out["model"] != "glm-5.3" || out["previous_key_id"] != int64(70) {
				t.Fatal(e, out)
			}
			b, _ := json.Marshal(out)
			if bytes.Contains(b, []byte(newSecret)) || bytes.Contains(b, []byte(testConfigKey)) {
				t.Fatal("exposed a secret")
			}
			current, e := a.rotationSource(target, out["backup_id"].(string))
			if e != nil {
				t.Fatal(e)
			}
			data := readPrivateConfig(t, path)
			if target == "workbuddy" || target == "project" {
				if !bytes.Contains(data, []byte("unchanged")) {
					t.Fatal("lost user setting")
				}
			}
			if isCodex(target) || target == "opencode" {
				if string(readPrivateConfig(t, prior.Token)) != testConfigKey || string(readPrivateConfig(t, current.Token)) != newSecret {
					t.Fatal("mutated shared token")
				}
				if e = a.directPreview(id, target, "glm-5.3", result{}, nil); e != nil {
					t.Fatal("rotated config cannot be verified", e)
				}
				again, e := a.installTarget(id, target, "glm-5.3", newSecret)
				if e != nil || again["changed"] != false {
					t.Fatal("rotated configuration not reusable", e)
				}
				if !bytes.Contains(data, []byte(filepath.Base(current.Token))) {
					t.Fatal("missing new token reference")
				}
			} else if !bytes.Contains(data, []byte(newSecret)) {
				t.Fatal("key was not changed")
			}
			if _, e = a.replaceCredential(*prior, id, "unexpected"); e == nil {
				t.Fatal("reused stale snapshot")
			}
			if _, e = a.run([]string{"rollback", "--id", current.ID}); e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(readPrivateConfig(t, path), initial) || !a.matchesSnapshot(*prior) {
				t.Fatal("rollback mismatch")
			}
		})
	}
}

func TestWorkBuddyEarlierModelKeepsItsOwnKey(t *testing.T) {
	a, path := targetFixture(t, "workbuddy", "[]")
	first, e := a.installTarget(70, "workbuddy", "glm-5.3", testConfigKey)
	if e != nil {
		t.Fatal(e)
	}
	second, e := a.installTarget(181, "workbuddy", "unrelated", "do-not-touch")
	if e != nil {
		t.Fatal(e)
	}
	for _, op := range []string{"gateway_diagnose", "gateway_probe"} {
		if _, e = a.connectionFromSnapshot(op, result{"target": "workbuddy"}, nil); e != problem("snapshot_ambiguous") {
			t.Fatal("silently selected latest", e)
		}
	}
	status, err := a.gatewayStatus()
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(status)
	if bytes.Contains(encoded, []byte(testConfigKey)) || bytes.Contains(encoded, []byte("do-not-touch")) || !bytes.Contains(encoded, []byte("无需为此恢复")) {
		t.Fatal("unsafe or unclear shared-file diagnostics")
	}
	hint := a.commandError("gateway_diagnose", problem("snapshot_ambiguous"))
	if hint["next_action"] != "gateway_status" {
		t.Fatal(hint)
	}
	old, e := a.rotationSource("workbuddy", first["backup_id"].(string))
	if e != nil {
		t.Fatal(e)
	}
	legacy := *old
	legacy.EntryDigest = ""
	if a.matchesTarget(legacy) {
		t.Fatal("legacy snapshot cannot prove a changed row")
	}
	if a.matchesSnapshot(*old) || !a.entryMatches(*old) {
		t.Fatal("incorrect evidence")
	}
	noop, e := a.replaceCredential(*old, 70, testConfigKey)
	if e != nil || noop["changed"] != false || noop["file_verified"] != false || noop["entry_verified"] != true {
		t.Fatal("whole-file verification overstated", e)
	}
	before := readPrivateConfig(t, path)
	rotation, e := a.replaceCredential(*old, 70, "new-glm")
	if e != nil {
		t.Fatal(e)
	}
	if key, e := a.configuredKey(path, "workbuddy", "glm-5.3", 70); e != nil || key != "new-glm" {
		t.Fatal("target unchanged")
	}
	if key, e := a.configuredKey(path, "workbuddy", "unrelated", 181); e != nil || key != "do-not-touch" {
		t.Fatal("neighbor modified")
	}
	if _, e = a.rotationSource("workbuddy", second["backup_id"].(string)); e != nil {
		t.Fatal(e)
	}
	if _, e = a.run([]string{"rollback", "--id", rotation["backup_id"].(string)}); e != nil || !bytes.Equal(readPrivateConfig(t, path), before) {
		t.Fatal("restore lost neighboring model", e)
	}
}
