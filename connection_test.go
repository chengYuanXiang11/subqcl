package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"

	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSwitchNotAvailable(t *testing.T) {
	a, _ := setupFixture(t, "workbuddy")
	for _, status := range []string{"unknown", "missing", "other"} {
		a.switchLookup = func() string { return status }
		for _, mode := range []string{"", "ccswitch"} {
			in := result{"target": "workbuddy", "mode": mode}
			out, e := a.gatewayCheck(in, nil)
			if e != nil || out["url"] != nil || out["ccswitch_handler"] != status || slices.Contains(out["choices"].([]string), "ccswitch") {
				t.Fatalf("%s %s %v %v", status, mode, out, e)
			}
		}
	}
}

func TestConnectionAlwaysUsesInstalledWorkBuddyKey(t *testing.T) {
	a, path := targetFixture(t, "workbuddy", "[]")
	t.Setenv("GEMINI_API_KEY", "wrong-gemini")
	t.Setenv("GEMINI_MODEL", "other")
	var count atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		var d result
		json.NewDecoder(r.Body).Decode(&d)
		if d["credential_digest"] != digest([]byte(testConfigKey)) || d["key_id"] != float64(70) || d["model"] != "glm-5.3" || r.URL.Path != "/api/v1/device/actions/connection_check" {
			t.Error("wrong credential or route")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"state":"gateway_visible","key_id":70,"key_name":"模型回归","group_id":4,"model":"glm-5.3","target":"workbuddy","history":"no_matching_record","private":"private-body"}`))
	}))
	defer server.Close()
	a.client = server.Client()
	a.site = server.URL
	if _, e := a.installTarget(70, "workbuddy", "glm-5.3", testConfigKey); e != nil {
		t.Fatal(e)
	}
	s := session{Access: testToken("a"), Refresh: testToken("r"), Until: 4102444800, Expires: 4102445800}
	if e := a.save(s); e != nil {
		t.Fatal(e)
	}
	out, e := a.run([]string{"gateway", "diagnose", "workbuddy"})
	if e != nil || out["key_id"] != int64(70) || out["key_name"] != "模型回归" || out["billable_call_verified"] != false {
		t.Fatal(e)
	}
	data, _ := json.Marshal(out)
	for _, value := range []string{testConfigKey, "private-body", "wrong-gemini", digest([]byte(testConfigKey))} {
		if strings.Contains(string(data), value) {
			t.Fatal("leak")
		}
	}
	if os.WriteFile(path, []byte("[]"), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, e = a.run([]string{"gateway", "probe", "workbuddy"}); e != problem("configuration_changed") || count.Load() != 1 {
		t.Fatal(e, count.Load())
	}
}
