package subscription

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetcherDownloadsValidYAMLAndParsesHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1073741824; download=2147483648; total=10737418240; expire=1893456000")
		w.Header().Set("Profile-Update-Interval", "24")
		_, _ = w.Write([]byte("mixed-port: 7890\nmode: rule\nrules:\n  - MATCH,DIRECT\n"))
	}))
	defer srv.Close()

	f := NewFetcher()
	f.Client = srv.Client()

	res, err := f.Fetch(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if !strings.Contains(string(res.RawYAML), "mixed-port: 7890") {
		t.Fatalf("unexpected YAML body: %s", string(res.RawYAML))
	}
	if got := res.Metadata["traffic_summary"]; !strings.Contains(got, "3.00 GB / 10.00 GB") {
		t.Fatalf("traffic_summary = %q, want 3.00 GB / 10.00 GB", got)
	}
	if got := res.Metadata["update_interval_hours"]; got != "24" {
		t.Fatalf("update_interval_hours = %q, want 24", got)
	}
}

func TestFetcherRejectsInvalidURLAndBrokenYAML(t *testing.T) {
	f := NewFetcher()
	if _, err := f.Fetch(context.Background(), "ftp://invalid.example/sub"); err == nil {
		t.Fatal("expected error for unsupported scheme")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(":\n  - [\nbad yaml"))
	}))
	defer srv.Close()
	f.Client = srv.Client()

	if _, err := f.Fetch(context.Background(), srv.URL); err == nil {
		t.Fatal("expected error for malformed YAML body")
	}
}
