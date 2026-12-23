package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise real process output: a link printed only at exit cannot be used
// to approve the very same login.
func TestLoginWaitStreamsAndReusesGrant(t *testing.T) {
	home := t.TempDir()
	var issued, exchanged atomic.Int32
	var approved atomic.Bool
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/device/code":
			issued.Add(1)
			fmt.Fprintf(w, `{"device_code":"%s","user_code":"ABCD-EFGH-2345","verification_uri":"%s/devices","interval":1,"expires_in":60}`, testToken("d"), server.URL)
		case "/api/v1/device/token":
			if !approved.Load() || r.FormValue("device_code") != testToken("d") {
				t.Error("unexpected token exchange")
				w.WriteHeader(400)
				return
			}
			exchanged.Add(1)
			fmt.Fprintf(w, `{"access_token":"%s","refresh_token":"%s","access_expires_at":4102444800,"expires_at":4102445800}`, testToken("a"), testToken("r"))
		case "/api/v1/device/status":
			if r.Header.Get("Authorization") != "Bearer "+testToken("a") {
				t.Error("wrong credential")
			}
			fmt.Fprint(w, `{"state":"active","id":"0123456789abcdef0123456789abcdef","expires_at":4102445800,"balance":false,"usage":true}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer server.Close()
	cert := filepath.Join(home, "fixture.pem")
	if err := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	for _, fresh := range []bool{true, false} {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "login", "--wait")
		cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "SUBQCL_TEST_TLS="+cert, "SUBQCL_TEST_ORIGIN="+server.URL)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		scan := bufio.NewScanner(out)
		var events []result
		for scan.Scan() {
			var event result
			if json.Unmarshal(scan.Bytes(), &event) != nil || strings.Contains(scan.Text(), "device_code") || strings.Contains(scan.Text(), strings.Repeat("a", 32)) {
				t.Fatal("unsafe or invalid login output")
			}
			if event["state"] == "authorization_pending" {
				if !fresh || len(events) != 0 || event["verification_uri_complete"] != server.URL+"/devices#code=ABCD-EFGH-2345" {
					t.Fatal("invalid handoff")
				}
				approved.Store(true)
			}
			events = append(events, event)
		}
		if err = cmd.Wait(); err != nil {
			t.Fatalf("login failed: %v, %s", err, stderr.String())
		}
		want := 1
		if fresh {
			want++
		}
		if len(events) != want || events[want-1]["state"] != "authorized" || stderr.Len() != 0 {
			t.Fatal("missing authorization or duplicate handoff")
		}
	}
	if issued.Load() != 1 || exchanged.Load() != 1 {
		t.Fatal("expected one authorization flow")
	}
}

func TestLoginWaitingErrors(t *testing.T) {
	for _, fail := range []string{"access_denied", "expired_token", "cancelled", "handoff_failed"} {
		t.Run(fail, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/device/token" || fail == "cancelled" || fail == "handoff_failed" {
					t.Error("unexpected request")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(400)
				fmt.Fprintf(w, `{"error":"%s"}`, fail)
			}))
			defer server.Close()
			var display bytes.Buffer
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a := app{site: server.URL, dir: filepath.Join(t.TempDir(), "store"), client: server.Client(), ctx: ctx, loginProgress: &display}
			if _, err := a.run([]string{"status"}); err != nil {
				t.Fatal(err)
			}
			s := session{Device: testToken("d"), Code: "ABCD-EFGH-2345", URI: server.URL + "/devices", Interval: 1, Next: time.Now().Unix(), Expires: time.Now().Unix() + 60}
			if err := a.save(s); err != nil {
				t.Fatal(err)
			}
			if fail == "cancelled" {
				cancel()
				s.Next++
				if err := a.save(s); err != nil {
					t.Fatal(err)
				}
			}
			if fail == "handoff_failed" {
				a.loginProgress = nil
			}
			if out, err := a.run([]string{"login", "--wait"}); err != problem(fail) || out != nil {
				t.Fatalf("expected %s, got %v", fail, err)
			}
			saved, err := a.load()
			resumable := fail == "cancelled" || fail == "handoff_failed"
			if err != nil || (saved.Device != "") != resumable {
				t.Fatal("incorrect pending state")
			}
		})
	}
}

func TestStatusAvailableDuringPairWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := app{site: origin, dir: filepath.Join(t.TempDir(), "state"), ctx: ctx}
	if _, err := a.run([]string{"status"}); err != nil {
		t.Fatal(err)
	}
	s := session{Device: testToken("d"), Code: "ABCD-EFGH-2345", URI: origin + "/devices", Interval: 3, Next: time.Now().Unix() + 25, Expires: time.Now().Unix() + 90}
	if err := a.save(s); err != nil {
		t.Fatal(err)
	}
	a.loginProgress = &bytes.Buffer{}
	done := make(chan error, 1)
	go func() { _, e := a.run([]string{"login", "--wait"}); done <- e }()
	time.Sleep(80 * time.Millisecond)
	got, e := a.run([]string{"status"})
	cancel()
	if err := <-done; err != problem("cancelled") {
		t.Fatal(err)
	}
	if e != nil || got["state"] != "authorization_pending" {
		t.Fatal("pair wait blocks status", e)
	}
}

func TestWaitForKeyModuleResumesOriginalDevice(t *testing.T) {
	a, _ := targetFixture(t, "workbuddy", "[]")
	var attempts atomic.Int32
	id := strings.Repeat("a", 32)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/device/status":
			fmt.Fprintf(w, `{"state":"active","id":"%s","expires_at":4102445800,"assistant":true,"key_module":true,"balance":true}`, id)
		case "/api/v1/device/actions/key_create":
			if attempts.Add(1) == 1 {
				w.WriteHeader(403)
				fmt.Fprint(w, `{"error":"key_module_required"}`)
				return
			}
			fmt.Fprint(w, `{"id":11}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer server.Close()
	a.site = server.URL
	a.client = server.Client()
	s := session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}
	if err := a.save(s); err != nil {
		t.Fatal(err)
	}
	var progress bytes.Buffer
	a.loginProgress = &progress
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	a.ctx = ctx
	args := []string{"key_create", `{"name":"new","group_id":7}`}
	out, err := a.runWithModuleWait(args)
	if err != nil || out["id"] == nil || attempts.Load() != 2 || !strings.Contains(progress.String(), "/profile/devices#keys-"+id) || strings.Contains(progress.String(), s.Access) {
		t.Fatal("module handoff", err)
	}
	a.expectedDevice = id[:8] + strings.Repeat("c", 24)
	if _, err := a.run(args); err != problem("device_changed") || attempts.Load() != 2 {
		t.Fatal("wrong device resumed", err)
	}
}
