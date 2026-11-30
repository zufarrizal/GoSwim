package shields

import (
	"net"
	"net/url"
	"strings"
)

var trackingParams = map[string]struct{}{
	"utm_source": {}, "utm_medium": {}, "utm_campaign": {}, "utm_term": {},
	"utm_content": {}, "utm_id": {}, "fbclid": {}, "gclid": {}, "dclid": {},
	"msclkid": {}, "mc_cid": {}, "mc_eid": {}, "yclid": {}, "igshid": {},
	"_hsenc": {}, "_hsmi": {}, "mkt_tok": {}, "vero_id": {}, "ref_src": {}, "ref_url": {},
}

// SanitizeURL upgrades HTTP to HTTPS (when enabled for non-local hosts) and strips tracking query parameters.
func SanitizeURL(rawURL string, upgradeHTTPS bool, stripTracking bool) (cleaned string, upgraded bool, strippedCount int) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" {
		return rawURL, false, 0
	}

	if upgradeHTTPS && strings.EqualFold(u.Scheme, "http") && !isLocalHost(u.Hostname()) {
		u.Scheme = "https"
		upgraded = true
	}

	if stripTracking && u.RawQuery != "" {
		q := u.Query()
		changed := false
		for key := range q {
			if _, isTracker := trackingParams[strings.ToLower(key)]; isTracker {
				q.Del(key)
				strippedCount++
				changed = true
			}
		}
		if changed {
			u.RawQuery = q.Encode()
		}
	}

	return u.String(), upgraded, strippedCount
}

// NormalizeInput converts user address-bar input into a valid URL or a search engine query URL.
func NormalizeInput(input string, searchEngine string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "about:blank"
	}

	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "about:") {
		return trimmed
	}

	if !strings.ContainsAny(trimmed, " \t\n") {
		if strings.HasPrefix(lower, "localhost") || strings.Contains(trimmed, ".") {
			return "https://" + trimmed
		}
	}

	encoded := url.QueryEscape(trimmed)
	switch strings.ToLower(searchEngine) {
	case "google":
		return "https://www.google.com/search?q=" + encoded
	case "startpage":
		return "https://www.startpage.com/do/search?q=" + encoded
	default:
		return "https://duckduckgo.com/?q=" + encoded
	}
}

func isLocalHost(host string) bool {
	if host == "" {
		return true
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".local") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate()
}
