package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func makePairDue(t *testing.T, a app) {
	t.Helper()
	s, err := a.load()
	if err != nil || s.Device == "" {
		t.Fatalf("missing pending device: %v", err)
	}
	s.Next = time.Now().Unix()
	if err = a.save(s); err != nil {
		t.Fatal(err)
	}
}

func pairingFixture(t *testing.T, handler http.HandlerFunc) app {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	a := app{site: srv.URL, dir: filepath.Join(t.TempDir(), "private"), client: srv.Client()}
	if _, err := a.run([]string{"status"}); err != nil {
		t.Fatal(err)
	}
	s := session{Device: testToken("d"), Code: "ABCD-EFGH-2345", URI: srv.URL + "/devices", Interval: 5, Next: time.Now().Unix() + 60, Expires: time.Now().Unix() + 240}
	if err := a.save(s); err != nil {
		t.Fatal(err)
	}
	return a
}

func issueGrant(w http.ResponseWriter) {
	fmt.Fprintf(w, `{"access_token":"%s","refresh_token":"%s","access_expires_at":4102444800,"expires_at":4102445800}`, testToken("b"), testToken("s"))
}

func TestChatHandoffAndAutoResume(t *testing.T) {
	var polls, reads atomic.Int32
	a := pairingFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/device/token":
			if r.FormValue("device_code") != testToken("d") {
				t.Error("lost pending pairing")
			}
			switch polls.Add(1) {
			case 1:
				w.WriteHeader(400)
				fmt.Fprint(w, `{"error":"authorization_pending"}`)
			case 2:
				w.WriteHeader(400)
				fmt.Fprint(w, `{"error":"slow_down"}`)
			case 3:
				issueGrant(w)
			default:
				t.Error("duplicate exchange")
			}
		case "/api/v1/device/actions/wallet":
			reads.Add(1)
			if r.Header.Get("Authorization") != "Bearer "+testToken("b") {
				t.Error("wrong credential")
			}
			fmt.Fprint(w, `{"available":"5.00"}`)
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	a.ctx = ctx
	for _, args := range [][]string{{"login", "--resume"}, {"login", "--start"}, {"status"}} {
		out, err := a.run(args)
		if err != nil || out["state"] != "authorization_pending" || out["next_action"] != "show_authorization" || polls.Load() != 0 {
			t.Fatal(args, out, err)
		}
	}
	for i := 1; i <= 2; i++ {
		makePairDue(t, a)
		for range 2 {
			out, err := a.run([]string{"wallet"})
			if err != problem("authorization_pending") || out["user_code"] != "ABCD-EFGH-2345" || polls.Load() != int32(i) {
				t.Fatal(out, err)
			}
			b, _ := json.Marshal(a.userError("wallet", out, err))
			if strings.Contains(string(b), testToken("d")) {
				t.Fatal("device secret exposed")
			}
		}
	}
	s, _ := a.load()
	if s.Interval != 10 || s.Next < time.Now().Unix()+9 {
		t.Fatal("missing slow_down backoff")
	}
	makePairDue(t, a)
	for _, args := range [][]string{{"chat", "--key-id", "1", "--model", "x", "--prompt", "hi"}, {"key_delete", "--key-id", "1"}, {"billing", "export", "--billing-type", "balance"}} {
		if _, err := a.run(args); err != problem("authorization_pending") {
			t.Fatal(args[0], err)
		}
	}
	if polls.Load() != 2 {
		t.Fatal("a write consumed the pairing")
	}
	got, err := a.run([]string{"wallet"})
	if err != nil || got["available"] != "5.00" || polls.Load() != 3 || reads.Load() != 1 {
		t.Fatal(got, err)
	}
}

func TestParallelSessionReads(t *testing.T) {
	for _, mode := range []string{"valid", "pending", "refresh", "rejected"} {
		t.Run(mode, func(t *testing.T) {
			const count = 6
			var exchanges, reads atomic.Int32
			release := make(chan struct{})
			a := pairingFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/device/token" {
					exchanges.Add(1)
					if mode == "pending" && r.FormValue("device_code") != testToken("d") {
						t.Error("unexpected grant")
					}
					if mode != "pending" && r.FormValue("refresh_token") != testToken("r") {
						t.Error("reused refresh token")
					}
					issueGrant(w)
					return
				}
				if r.URL.Path != "/api/v1/device/actions/model_capabilities" {
					t.Error("unexpected operation")
					return
				}
				if mode == "rejected" && r.Header.Get("Authorization") == "Bearer "+testToken("a") {
					w.WriteHeader(401)
					fmt.Fprint(w, `{"error":"access_expired"}`)
					return
				}
				if reads.Add(1) == count {
					close(release)
				}
				select {
				case <-release:
				case <-time.After(4 * time.Second):
					t.Error("reads serialized")
				}
				fmt.Fprint(w, `{"ok":true}`)
			})
			if mode == "pending" {
				makePairDue(t, a)
			} else {
				s := session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}
				if mode == "refresh" {
					s.Until = 1
				}
				if err := a.save(s); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan error, count)
			for range count {
				go func() {
					_, err := a.run([]string{"model_capabilities", "--key-id", "1", "--model", "m"})
					done <- err
				}()
			}
			for range count {
				if err := <-done; err != nil {
					t.Error(err)
				}
			}
			want := int32(1)
			if mode == "valid" {
				want = 0
			}
			if exchanges.Load() != want || reads.Load() != count {
				t.Fatal(exchanges.Load(), reads.Load())
			}
		})
	}
}

func TestReadRevocationAndLockContention(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	var revoked atomic.Int32
	a := pairingFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/device/actions/wallet":
			close(started)
			<-finish
			fmt.Fprint(w, `{"available":"5"}`)
		case "/api/v1/device/revoke":
			revoked.Add(1)
			fmt.Fprint(w, `{"revoked":true}`)
		default:
			t.Error("unexpected request")
		}
	})
	if err := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); err != nil {
		t.Fatal(err)
	}
	read, write := make(chan error, 1), make(chan error, 1)
	go func() { _, e := a.run([]string{"wallet"}); read <- e }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(finish)
		t.Fatal("wallet never started")
	}
	go func() { _, e := a.run([]string{"revoke"}); write <- e }()
	select {
	case err := <-write:
		close(finish)
		t.Fatal("revoke raced read", err)
	case <-time.After(45 * time.Millisecond):
	}
	close(finish)
	if err := <-read; err != nil {
		t.Fatal(err)
	}
	if err := <-write; err != nil || revoked.Load() != 1 {
		t.Fatal(err, revoked.Load())
	}
	if _, err := a.run([]string{"wallet"}); err != problem("login_required") {
		t.Fatal(err)
	}
}

func TestPendingTerminalStatesAndReplacement(t *testing.T) {
	for _, reason := range []string{"access_denied", "expired_token", "invalid_grant", "local_expiry", "replacement"} {
		t.Run(reason, func(t *testing.T) {
			a := pairingFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/device/token" || reason == "local_expiry" || reason == "replacement" {
					t.Error("unexpected request")
				}
				w.WriteHeader(400)
				fmt.Fprintf(w, `{"error":"%s"}`, reason)
			})
			makePairDue(t, a)
			prev, _ := a.load()
			if reason == "replacement" {
				next := prev
				next.Device = strings.Repeat("c", 32) + "." + strings.Repeat("b", 43)
				if err := a.save(next); err != nil {
					t.Fatal(err)
				}
				if _, err := a.prepareRead(prev, false); err != problem("device_changed") {
					t.Fatal(err)
				}
				return
			}
			want := problem(reason)
			if reason == "local_expiry" {
				prev.Expires = time.Now().Unix() - 1
				if err := a.save(prev); err != nil {
					t.Fatal(err)
				}
				want = "expired_token"
			}
			if _, err := a.run([]string{"wallet"}); err != want {
				t.Fatal(err)
			}
			if out, err := a.run([]string{"status"}); err != nil || out["state"] != "not_authorized" {
				t.Fatal(out, err)
			}
		})
	}
}
