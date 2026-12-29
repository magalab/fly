package subscription

import (
	"net/url"
	"strings"
)

// ParseInstallURL parses clash://install-config?url=...&name=... (as well as
// clashmeta://, mihomo://, fly://) and returns the extracted subscription URL and
// optional display name. If raw is already an http(s) URL, it returns it directly.
func ParseInstallURL(raw string) (subURL, name string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", false
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return "", "", false
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https":
		return trimmed, fallbackSubName(u), true
	case "clash", "clashmeta", "mihomo", "fly":
		q := u.Query()
		target := strings.TrimSpace(q.Get("url"))
		if target == "" {
			return "", "", false
		}
		targetURL, err := url.Parse(target)
		if err != nil {
			return "", "", false
		}
		ts := strings.ToLower(targetURL.Scheme)
		if ts != "http" && ts != "https" {
			return "", "", false
		}
		displayName := strings.TrimSpace(q.Get("name"))
		if displayName == "" {
			displayName = fallbackSubName(targetURL)
		}
		return target, displayName, true
	default:
		return "", "", false
	}
}

func fallbackSubName(u *url.URL) string {
	if u == nil {
		return "Imported Subscription"
	}
	host := strings.TrimSpace(u.Hostname())
	if host != "" {
		return host
	}
	return "Imported Subscription"
}
