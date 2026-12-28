package webdav

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/profile"
)

type mockWebDAV struct {
	mu    sync.Mutex
	files map[string][]byte
	dirs  map[string]bool
	user  string
	pass  string
}

func newMockWebDAV(user, pass string) *mockWebDAV {
	return &mockWebDAV{
		files: make(map[string][]byte),
		dirs:  make(map[string]bool),
		user:  user,
		pass:  pass,
	}
}

func (m *mockWebDAV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u, p, ok := r.BasicAuth()
	if !ok || u != m.user || p != m.pass {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	key := strings.TrimPrefix(r.URL.Path, "/")
	switch r.Method {
	case "MKCOL":
		if m.dirs[key] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		m.dirs[key] = true
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		data, exists := m.files[key]
		if !exists {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	case http.MethodPut:
		data, _ := io.ReadAll(r.Body)
		m.files[key] = data
		w.WriteHeader(http.StatusCreated)
	case "MOVE":
		destHeader := r.Header.Get("Destination")
		destURL, err := url.Parse(destHeader)
		if err != nil {
			http.Error(w, "bad destination", http.StatusBadRequest)
			return
		}
		destKey := strings.TrimPrefix(destURL.Path, "/")
		data, exists := m.files[key]
		if !exists {
			http.NotFound(w, r)
			return
		}
		m.files[destKey] = data
		delete(m.files, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func TestNewClientEnforcesHTTPS(t *testing.T) {
	if _, err := NewClient(Config{BaseURL: "http://dav.example.com"}); err == nil {
		t.Fatal("expected HTTPS enforcement error for plain http:// URL")
	}
	if _, err := NewClient(Config{BaseURL: "https://dav.example.com"}); err != nil {
		t.Fatalf("expected https:// to succeed, got %v", err)
	}
}

func TestWebDAVSyncUploadDownloadAndConflictProtection(t *testing.T) {
	mock := newMockWebDAV("alice", "s3cr3t")
	srv := httptest.NewServer(mock)
	defer srv.Close()

	ctx := context.Background()
	devA, err := NewClient(Config{
		BaseURL:           srv.URL,
		Username:          "alice",
		Password:          "s3cr3t",
		DeviceID:          "macbook",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("NewClient A: %v", err)
	}
	devB, err := NewClient(Config{
		BaseURL:           srv.URL,
		Username:          "alice",
		Password:          "s3cr3t",
		DeviceID:          "windows-pc",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("NewClient B: %v", err)
	}

	snapA := Snapshot{
		Settings: profile.AppSettings{MixedPort: 7890, TestURL: "https://www.gstatic.com/generate_204"},
		Profiles: []SyncedProfile{
			{ID: "prof-1", Name: "主力订阅", Type: config.ProfileRemote, Source: "https://sub.example.com/a"},
		},
	}

	// 1. Device A performs initial upload -> v1.
	resA, err := devA.Sync(ctx, snapA, LocalSyncMeta{}, StrategyAuto)
	if err != nil {
		t.Fatalf("initial upload failed: %v", err)
	}
	if resA.Action != ActionUploaded || resA.Version != 1 {
		t.Fatalf("expected uploaded v1, got %+v", resA)
	}

	// 2. Device B has never synced and has different local state -> must detect conflict, NOT silently overwrite!
	snapB := Snapshot{
		Settings: profile.AppSettings{MixedPort: 8890, TestURL: "https://www.gstatic.com/generate_204"},
	}
	resBConflict, err := devB.Sync(ctx, snapB, LocalSyncMeta{}, StrategyAuto)
	if !errors.Is(err, ErrConflict) || resBConflict.Action != ActionConflict {
		t.Fatalf("expected ErrConflict for unsynced device B, got action=%s err=%v", resBConflict.Action, err)
	}

	// 3. Device B explicitly chooses StrategyKeepRemote -> downloads v1.
	resBDown, err := devB.Sync(ctx, snapB, LocalSyncMeta{}, StrategyKeepRemote)
	if err != nil || resBDown.Action != ActionDownloaded || resBDown.Downloaded == nil {
		t.Fatalf("StrategyKeepRemote failed: res=%+v err=%v", resBDown, err)
	}
	if len(resBDown.Downloaded.Profiles) != 1 || resBDown.Downloaded.Profiles[0].Name != "主力订阅" {
		t.Fatalf("unexpected downloaded snapshot: %+v", resBDown.Downloaded)
	}

	// 4. Both A and B edit after v1 -> A uploads v2, then B tries auto sync -> must detect conflict.
	snapA2 := snapA
	snapA2.Settings.MixedPort = 7891
	resA2, err := devA.Sync(ctx, snapA2, resA.NewMeta, StrategyAuto)
	if err != nil || resA2.Version != 2 {
		t.Fatalf("device A v2 upload failed: res=%+v err=%v", resA2, err)
	}

	snapB2 := *resBDown.Downloaded
	snapB2.Settings.MixedPort = 7892
	if _, err := devB.Sync(ctx, snapB2, resBDown.NewMeta, StrategyAuto); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict when both A and B diverged, got %v", err)
	}

	// 5. Device B resolves with StrategyKeepLocal -> uploads v3 and creates backup of v2 manifest.
	resB3, err := devB.Sync(ctx, snapB2, resBDown.NewMeta, StrategyKeepLocal)
	if err != nil || resB3.Version != 3 {
		t.Fatalf("StrategyKeepLocal failed: res=%+v err=%v", resB3, err)
	}
	mock.mu.Lock()
	foundBackup := false
	for k := range mock.files {
		if strings.HasPrefix(k, "Fly/backups/manifest-v2-") {
			foundBackup = true
			break
		}
	}
	mock.mu.Unlock()
	if !foundBackup {
		t.Fatal("expected backup of v2 manifest in Fly/backups/")
	}
}
