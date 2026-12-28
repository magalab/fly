package subscription

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/magalab/fly/internal/config"
)

const (
	defaultUserAgent = "clash.meta/v1.19 Fly/0.1"
	maxBodyBytes     = 20 * 1024 * 1024 // 20 MB guard
)

// Result holds the downloaded subscription YAML and parsed metadata headers.
type Result struct {
	RawYAML  []byte
	Metadata map[string]string
}

// Fetcher downloads and validates remote Clash YAML subscriptions.
type Fetcher struct {
	Client    *http.Client
	UserAgent string
}

// NewFetcher constructs a Fetcher with sensible HTTP timeouts.
func NewFetcher() *Fetcher {
	return &Fetcher{
		Client: &http.Client{
			Timeout: 25 * time.Second,
		},
		UserAgent: defaultUserAgent,
	}
}

// Fetch downloads a Clash YAML subscription from rawURL and validates its YAML structure.
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (Result, error) {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return Result{}, errors.New("订阅地址无效，仅支持 http:// 或 https:// URL")
	}

	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Result{}, fmt.Errorf("create request: %w", err)
	}
	ua := f.UserAgent
	if ua == "" {
		ua = defaultUserAgent
	}
	req.Header.Set("User-Agent", ua)

	resp, err := client.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("拉取订阅失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Result{}, fmt.Errorf("订阅服务器返回异常状态码: HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return Result{}, fmt.Errorf("读取订阅内容失败: %w", err)
	}
	if len(body) > maxBodyBytes {
		return Result{}, errors.New("订阅内容超过 20MB 限制")
	}
	if _, err := config.Merge(body, config.Override{}); err != nil {
		return Result{}, fmt.Errorf("订阅内容不是有效的 Clash YAML: %w", err)
	}

	meta := parseUserInfoHeader(resp.Header.Get("Subscription-Userinfo"))
	if interval := strings.TrimSpace(resp.Header.Get("Profile-Update-Interval")); interval != "" {
		meta["update_interval_hours"] = interval
	}
	if web := strings.TrimSpace(resp.Header.Get("Profile-Web-Page-Url")); web != "" {
		meta["web_page_url"] = web
	}

	return Result{
		RawYAML:  body,
		Metadata: meta,
	}, nil
}

// parseUserInfoHeader parses standard Clash `Subscription-Userinfo` header:
// e.g. "upload=123; download=456; total=1073741824; expire=1735689600"
func parseUserInfoHeader(header string) map[string]string {
	meta := make(map[string]string)
	if strings.TrimSpace(header) == "" {
		return meta
	}
	var upload, download, total, expire int64
	for _, part := range strings.Split(header, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(kv[0]))
		v, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil {
			continue
		}
		switch k {
		case "upload":
			upload = v
		case "download":
			download = v
		case "total":
			total = v
		case "expire":
			expire = v
		}
	}
	if total > 0 {
		used := upload + download
		meta["traffic_summary"] = fmt.Sprintf("已用 %s / %s", formatBytes(used), formatBytes(total))
	}
	if expire > 0 {
		meta["expire_at"] = time.Unix(expire, 0).Format("2006-01-02")
	}
	return meta
}

func formatBytes(b int64) string {
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
		tb = gb * 1024.0
	)
	v := float64(b)
	switch {
	case v >= tb:
		return fmt.Sprintf("%.2f TB", v/tb)
	case v >= gb:
		return fmt.Sprintf("%.2f GB", v/gb)
	case v >= mb:
		return fmt.Sprintf("%.1f MB", v/mb)
	case v >= kb:
		return fmt.Sprintf("%.0f KB", v/kb)
	default:
		return fmt.Sprintf("%d B", b)
	}
}
