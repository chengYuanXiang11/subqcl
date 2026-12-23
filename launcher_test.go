//go:build linux || darwin

package main

import (
	"context"
	"crypto/sha256"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// Reproduce a host killing only npm's Node wrapper while its native child
// holds the device lock in a paid call. Use a fake grant and a loopback server.
func TestLauncherKillCancelsPaidRequest(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	home := t.TempDir()
	began, closed := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) != 1 || r.URL.Path != "/api/v1/device/actions/chat" {
			t.Error("unexpected call")
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		close(began)
		select {
		case <-r.Context().Done():
			close(closed)
		case <-time.After(10 * time.Second):
			t.Error("child request survived launcher")
		}
	}))
	defer srv.Close()
	put := func(name string, data []byte) {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	a := app{site: srv.URL, dir: stateDir(home, srv.URL)}
	if err := os.MkdirAll(a.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); err != nil {
		t.Fatal(err)
	}
	put("fixture.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	platform := runtime.GOOS + "-" + arch
	name := "subqcl-" + platform
	put("bin/subqcl.cjs", read("npm/bin/subqcl.cjs"))
	put("package.json", read("npm/package.json"))
	put("node_modules/"+name+"/package.json", []byte(fmt.Sprintf(`{"name":%q,"version":%q}`, name, version)))
	exe := read(os.Args[0])
	put("node_modules/"+name+"/subqcl", exe)
	put("bin/native-integrity.json", []byte(fmt.Sprintf(`{%q:"%x"}`, platform, sha256.Sum256(exe))))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "bin/subqcl.cjs", "chat", "--key-id", "4", "--model", "demo", "--prompt", "test")
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "SUBQCL_TEST_TLS=" + filepath.Join(home, "fixture.pem"), "SUBQCL_TEST_ORIGIN=" + srv.URL, "PATH=/usr/bin:/bin"}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-began:
	case <-time.After(6 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("no request")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("network was not cancelled")
	}
	unlock, err := a.sessionLock(false)
	if err != nil {
		t.Fatal("stale lock", err)
	}
	unlock()
	if calls.Load() != 1 {
		t.Fatal("replayed paid request")
	}
}
