package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/magalab/fly/internal/engine/adapter"
)

type mihomoProxiesResp struct {
	Proxies map[string]mihomoProxyItem `json:"proxies"`
}

type mihomoProxyItem struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Now     string   `json:"now"`
	All     []string `json:"all"`
	UDP     bool     `json:"udp"`
	Alive   bool     `json:"alive"`
	History []struct {
		Delay int `json:"delay"`
	} `json:"history"`
}

func (a *SubprocessAdapter) GetProxies(ctx context.Context) ([]adapter.Proxy, error) {
	var resp mihomoProxiesResp
	if err := a.doJSON(ctx, http.MethodGet, "/proxies", nil, &resp); err != nil {
		return nil, err
	}

	out := make([]adapter.Proxy, 0, len(resp.Proxies))
	for name, item := range resp.Proxies {
		if len(item.All) > 0 {
			continue
		}
		delay := -1
		if n := len(item.History); n > 0 {
			delay = item.History[n-1].Delay
		}
		out = append(out, adapter.Proxy{
			Name:    name,
			Type:    item.Type,
			UDP:     item.UDP,
			Alive:   item.Alive,
			DelayMs: delay,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (a *SubprocessAdapter) GetGroups(ctx context.Context) ([]adapter.ProxyGroup, error) {
	var resp mihomoProxiesResp
	if err := a.doJSON(ctx, http.MethodGet, "/proxies", nil, &resp); err != nil {
		return nil, err
	}

	out := make([]adapter.ProxyGroup, 0)
	for name, item := range resp.Proxies {
		if len(item.All) == 0 {
			continue
		}
		out = append(out, adapter.ProxyGroup{
			Name: name,
			Type: item.Type,
			Now:  item.Now,
			All:  append([]string(nil), item.All...),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (a *SubprocessAdapter) SelectProxy(ctx context.Context, group, proxy string) error {
	payload, _ := json.Marshal(map[string]string{"name": proxy})
	path := "/proxies/" + url.PathEscape(group)
	return a.doJSON(ctx, http.MethodPut, path, payload, nil)
}

// SetMode hot-switches Mihomo's routing mode ("rule", "global", or "direct")
// via PATCH /configs without restarting the kernel.
func (a *SubprocessAdapter) SetMode(ctx context.Context, mode string) error {
	payload, _ := json.Marshal(map[string]string{"mode": mode})
	return a.doJSON(ctx, http.MethodPatch, "/configs", payload, nil)
}

// CloseAllConnections closes all currently active connections in Mihomo via DELETE /connections.
func (a *SubprocessAdapter) CloseAllConnections(ctx context.Context) error {
	return a.doJSON(ctx, http.MethodDelete, "/connections", nil, nil)
}

// CloseConnection closes a single active connection by ID via DELETE /connections/{id}.
func (a *SubprocessAdapter) CloseConnection(ctx context.Context, id string) error {
	return a.doJSON(ctx, http.MethodDelete, "/connections/"+url.PathEscape(id), nil, nil)
}

// FlushFakeIP clears Mihomo's in-memory Fake-IP DNS cache via POST /cache/fakeip/flush.
func (a *SubprocessAdapter) FlushFakeIP(ctx context.Context) error {
	return a.doJSON(ctx, http.MethodPost, "/cache/fakeip/flush", nil, nil)
}

// UpdateGeo triggers Mihomo to update GeoIP/GeoSite databases via POST /configs/geo.
func (a *SubprocessAdapter) UpdateGeo(ctx context.Context) error {
	return a.doJSON(ctx, http.MethodPost, "/configs/geo", nil, nil)
}

// GetConnections fetches currently active connections from Mihomo's GET /connections endpoint.
func (a *SubprocessAdapter) GetConnections(ctx context.Context) ([]adapter.Connection, error) {
	var resp struct {
		Connections []struct {
			ID       string   `json:"id"`
			Upload   int64    `json:"upload"`
			Download int64    `json:"download"`
			Rule     string   `json:"rule"`
			Chains   []string `json:"chains"`
			Metadata struct {
				Network         string `json:"network"`
				Host            string `json:"host"`
				DestinationIP   string `json:"destinationIP"`
				DestinationPort string `json:"destinationPort"`
			} `json:"metadata"`
		} `json:"connections"`
	}
	if err := a.doJSON(ctx, http.MethodGet, "/connections", nil, &resp); err != nil {
		return nil, err
	}

	out := make([]adapter.Connection, 0, len(resp.Connections))
	for _, c := range resp.Connections {
		host := c.Metadata.Host
		if host == "" {
			host = c.Metadata.DestinationIP
		}
		if c.Metadata.DestinationPort != "" && host != "" {
			host = host + ":" + c.Metadata.DestinationPort
		}
		chain := ""
		if len(c.Chains) > 0 {
			chain = c.Chains[0]
		}
		out = append(out, adapter.Connection{
			ID:       c.ID,
			Host:     host,
			Network:  strings.ToUpper(c.Metadata.Network),
			Rule:     c.Rule,
			Chain:    chain,
			Upload:   c.Upload,
			Download: c.Download,
		})
	}
	return out, nil
}

func (a *SubprocessAdapter) TestDelay(ctx context.Context, proxy, testURL string, timeout time.Duration) (time.Duration, error) {
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	q := url.Values{}
	q.Set("url", testURL)
	q.Set("timeout", fmt.Sprintf("%d", timeout.Milliseconds()))

	var resp struct {
		Delay int `json:"delay"`
	}
	path := "/proxies/" + url.PathEscape(proxy) + "/delay?" + q.Encode()
	if err := a.doJSON(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return 0, err
	}
	return time.Duration(resp.Delay) * time.Millisecond, nil
}

// StreamTraffic subscribes to Mihomo's chunked /traffic endpoint until ctx is cancelled.
func (a *SubprocessAdapter) StreamTraffic(ctx context.Context, onSample func(adapter.TrafficSample)) error {
	a.mu.RLock()
	baseClient := a.httpClient
	baseURL := a.baseURL
	secret := a.secret
	a.mu.RUnlock()

	if baseClient == nil {
		return errors.New("mihomo controller client is not initialized")
	}

	// Use a client without a fixed request timeout for long-lived streaming.
	streamClient := &http.Client{Transport: baseClient.Transport}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/traffic", nil)
	if err != nil {
		return err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}

	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mihomo /traffic failed: HTTP %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var sample adapter.TrafficSample
		if err := json.Unmarshal(line, &sample); err == nil && onSample != nil {
			onSample(sample)
		}
	}
	return scanner.Err()
}

func (a *SubprocessAdapter) waitReady(ctx context.Context, waitDone <-chan error) (string, error) {
	deadline := time.NewTimer(readyTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		var ver struct {
			Version string `json:"version"`
		}
		if err := a.doJSON(ctx, http.MethodGet, "/version", nil, &ver); err == nil {
			return ver.Version, nil
		}

		select {
		case err := <-waitDone:
			return "", fmt.Errorf("mihomo exited during startup: %w", err)
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline.C:
			return "", errors.New("timed out waiting for mihomo controller")
		case <-ticker.C:
		}
	}
}

func (a *SubprocessAdapter) doJSON(ctx context.Context, method, path string, body []byte, out any) error {
	a.mu.RLock()
	client := a.httpClient
	baseURL := a.baseURL
	secret := a.secret
	a.mu.RUnlock()

	if client == nil {
		return errors.New("mihomo controller client is not initialized")
	}

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("mihomo api %s %s failed (%d): %s", method, path, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
