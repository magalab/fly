package mihomo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSubprocessAdapterAPICalls(t *testing.T) {
	const testSecret = "unit-test-secret"
	var selectedGroup, selectedProxy string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+testSecret {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/proxies":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"proxies": map[string]any{
					"PROXY": map[string]any{
						"name": "PROXY",
						"type": "Selector",
						"now":  "HK-01",
						"all":  []string{"HK-01", "JP-01"},
					},
					"HK-01": map[string]any{
						"name":    "HK-01",
						"type":    "Shadowsocks",
						"udp":     true,
						"alive":   true,
						"history": []map[string]int{{"delay": 42}},
					},
					"JP-01": map[string]any{
						"name":  "JP-01",
						"type":  "Trojan",
						"udp":   true,
						"alive": true,
					},
				},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/proxies/PROXY":
			var body struct {
				Name string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			selectedGroup = "PROXY"
			selectedProxy = body.Name
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/proxies/HK-01/delay":
			_ = json.NewEncoder(w).Encode(map[string]int{"delay": 37})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	a := NewSubprocessAdapter()
	a.httpClient = srv.Client()
	a.baseURL = srv.URL
	a.secret = testSecret

	ctx := context.Background()

	groups, err := a.GetGroups(ctx)
	if err != nil {
		t.Fatalf("GetGroups: %v", err)
	}
	if len(groups) != 1 || groups[0].Name != "PROXY" || groups[0].Now != "HK-01" {
		t.Fatalf("unexpected groups: %+v", groups)
	}

	proxies, err := a.GetProxies(ctx)
	if err != nil {
		t.Fatalf("GetProxies: %v", err)
	}
	if len(proxies) != 2 || proxies[0].Name != "HK-01" || proxies[0].DelayMs != 42 || proxies[1].DelayMs != -1 {
		t.Fatalf("unexpected proxies: %+v", proxies)
	}

	if err := a.SelectProxy(ctx, "PROXY", "JP-01"); err != nil {
		t.Fatalf("SelectProxy: %v", err)
	}
	if selectedGroup != "PROXY" || selectedProxy != "JP-01" {
		t.Fatalf("SelectProxy recorded (%q, %q), want (PROXY, JP-01)", selectedGroup, selectedProxy)
	}

	delay, err := a.TestDelay(ctx, "HK-01", "", 2*time.Second)
	if err != nil {
		t.Fatalf("TestDelay: %v", err)
	}
	if delay != 37*time.Millisecond {
		t.Fatalf("TestDelay = %v, want 37ms", delay)
	}
}
