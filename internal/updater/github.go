package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultGitHubRepo is the upstream repository serving Fly releases.
	DefaultGitHubRepo = "magalab/fly"
)

// CurrentVersion is the semantic version of this Fly build.
// Override at build time via -ldflags "-X github.com/magalab/fly/internal/updater.CurrentVersion=x.y.z".
var CurrentVersion = "0.2.3"

// Release describes a newer version discovered from GitHub Releases.
type Release struct {
	Version     string
	TagName     string
	Notes       string
	HTMLURL     string
	AssetName   string
	DownloadURL string
	AssetSize   int64
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
	} `json:"assets"`
}

// CheckGitHubLatest queries GitHub's latest release API for repo (e.g. "magalab/fly").
// It returns (nil, nil) when currentVersion is already up to date.
// assetSuffix (e.g. ".apk") picks the matching release asset if present.
func CheckGitHubLatest(ctx context.Context, client *http.Client, apiBase, repo, currentVersion, assetSuffix string) (*Release, error) {
	if strings.TrimSpace(repo) == "" {
		repo = DefaultGitHubRepo
	}
	if strings.TrimSpace(apiBase) == "" {
		apiBase = "https://api.github.com"
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(apiBase, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Fly/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github releases returned HTTP %d", resp.StatusCode)
	}

	var raw ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode release metadata: %w", err)
	}

	latestVer := strings.TrimPrefix(strings.TrimSpace(raw.TagName), "v")
	if latestVer == "" || !IsNewerVersion(latestVer, currentVersion) {
		return nil, nil
	}

	rel := &Release{
		Version: latestVer,
		TagName: raw.TagName,
		Notes:   raw.Body,
		HTMLURL: raw.HTMLURL,
	}
	if assetSuffix != "" {
		for _, a := range raw.Assets {
			if strings.HasSuffix(strings.ToLower(a.Name), strings.ToLower(assetSuffix)) {
				rel.AssetName = a.Name
				rel.DownloadURL = a.BrowserDownloadURL
				rel.AssetSize = a.Size
				break
			}
		}
	}
	return rel, nil
}

// DownloadToFile streams downloadURL into destPath with optional progress reporting.
func DownloadToFile(ctx context.Context, client *http.Client, downloadURL, destPath string, progress func(downloaded, total int64)) error {
	if strings.TrimSpace(downloadURL) == "" {
		return errors.New("download URL is empty")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Fly/"+CurrentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	tmpPath := destPath + ".part"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	buf := make([]byte, 32*1024)
	var written int64
	total := resp.ContentLength
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				_ = os.Remove(tmpPath)
				return wErr
			}
			written += int64(n)
			if progress != nil {
				progress(written, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = f.Close()
			_ = os.Remove(tmpPath)
			return readErr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, destPath)
}

// IsNewerVersion returns true when candidate > current using numeric semver comparison.
func IsNewerVersion(candidate, current string) bool {
	c := parseSemver(candidate)
	cur := parseSemver(current)
	for i := 0; i < 3; i++ {
		if c[i] != cur[i] {
			return c[i] > cur[i]
		}
	}
	return false
}

func parseSemver(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}
