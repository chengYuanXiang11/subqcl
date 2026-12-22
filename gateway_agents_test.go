package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateAgentHandoff(t *testing.T) {
	a, _ := setupFixture(t, "workbuddy")
	a.switchLookup = func() string { return "registered" }
	const name = "gemini-4-neon"
	keyID := 214
	model := name
	endpoints := []string{"chat", "responses", "messages", "gemini"}
	fixture := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/device/actions/model_capabilities" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+testToken("a") {
			t.Error("unexpected public request, export or paid call")
			http.Error(w, "", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result{"candidate_endpoints": endpoints, "basis": "key_group", "key_id": keyID, "group_id": 7, "model": model})
	}))
	defer fixture.Close()
	a.site = fixture.URL
	a.client = fixture.Client()
	if e := a.save(session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}); e != nil {
		t.Fatal(e)
	}
	check := func(agent string) (result, error) {
		return a.run([]string{"gateway", "connect", fmt.Sprintf(`{"mode":"ccswitch","target":"%s","key_id":214,"model":"gemini-4-neon"}`, agent)})
	}
	for agent := range agentProtocols {
		out, e := check(agent)
		if e != nil || out["state"] != "import_confirmation_required" || out["activation_state"] != "unknown" || out["writes"] != false || out["import_state"] != "not_confirmed" {
			t.Fatal(agent, out, e)
		}
		u, e := url.Parse(out["url"].(string))
		if e != nil || u.Path != "/profile/devices" || u.RawQuery != "" {
			t.Fatal(agent)
		}
		expected := "tok-import?app=" + agent + "&group=7&key=214&model=" + name
		if !strings.HasPrefix(u.Fragment, expected+"&until=") {
			t.Fatal(agent)
		}
	}
	keyID = 215
	if _, e := check("workbuddy"); e != protocol {
		t.Fatal("wrong key accepted")
	}
	keyID = 214
	model = "other"
	if _, e := check("workbuddy"); e != protocol {
		t.Fatal("wrong model accepted")
	}
	model = name
	endpoints = []string{"messages"}
	if _, e := check("workbuddy"); e != problem("protocol_mismatch") {
		t.Fatal(e)
	}
	endpoints = nil
	if _, e := check("workbuddy"); e != problem("protocol_unverified") {
		t.Fatal(e)
	}
	if _, e := check("cursor"); e != problem("invalid_arguments") {
		t.Fatal("invented CC Switch app")
	}
	if _, e := os.Stat(filepath.Join(os.Getenv("HOME"), ".workbuddy", "models.json")); !os.IsNotExist(e) {
		t.Fatal("handoff modified local config")
	}
}
