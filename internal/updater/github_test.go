package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		cand, cur string
		want      bool
	}{
		{"0.2.0", "0.1.0", true},
		{"v1.0.0", "0.9.9", true},
		{"0.1.1", "0.1.0", true},
		{"0.1.0", "0.1.0", false},
		{"0.0.9", "0.1.0", false},
		{"v0.2.0-beta.1", "0.1.9", true},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.cand, tc.cur); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.cand, tc.cur, got, tc.want)
		}
	}
}

func TestCheckGitHubLatestAndDownload(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/magalab/fly/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.2.0",
			"body": "Bug fixes and improvements",
			"html_url": "https://github.com/magalab/fly/releases/tag/v0.2.0",
			"assets": [
				{"name": "fly-0.2.0.apk", "browser_download_url": "http://` + r.Host + `/fly-0.2.0.apk", "size": 11}
			]
		}`))
	})
	mux.HandleFunc("/fly-0.2.0.apk", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("apk-payload"))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	rel, err := CheckGitHubLatest(context.Background(), srv.Client(), srv.URL, "magalab/fly", "0.1.0", ".apk")
	if err != nil {
		t.Fatalf("CheckGitHubLatest: %v", err)
	}
	if rel == nil || rel.Version != "0.2.0" || rel.AssetName != "fly-0.2.0.apk" {
		t.Fatalf("unexpected release: %+v", rel)
	}

	// Up-to-date check should return nil, nil
	upToDate, err := CheckGitHubLatest(context.Background(), srv.Client(), srv.URL, "magalab/fly", "0.2.0", ".apk")
	if err != nil || upToDate != nil {
		t.Fatalf("expected up-to-date nil, got (%+v, %v)", upToDate, err)
	}

	dest := filepath.Join(t.TempDir(), "fly.apk")
	var lastDownloaded int64
	if err := DownloadToFile(context.Background(), srv.Client(), rel.DownloadURL, dest, func(d, _ int64) {
		lastDownloaded = d
	}); err != nil {
		t.Fatalf("DownloadToFile: %v", err)
	}
	raw, err := os.ReadFile(dest)
	if err != nil || string(raw) != "apk-payload" || lastDownloaded != 11 {
		t.Fatalf("unexpected downloaded file: %q (bytes=%d, err=%v)", string(raw), lastDownloaded, err)
	}
}
