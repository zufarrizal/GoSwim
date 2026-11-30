package shields

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FilterListDef describes a toggleable community or built-in filter list.
type FilterListDef struct {
	ID    string
	Label string
	URL   string
}

// AvailableFilterLists lists the supported filter lists in GoSwim.
var AvailableFilterLists = []FilterListDef{
	{ID: "easylist", Label: "Core Ads (EasyList)", URL: "https://easylist.to/easylist/easylist.txt"},
	{ID: "easyprivacy", Label: "Trackers (EasyPrivacy)", URL: "https://easylist.to/easylist/easyprivacy.txt"},
	{ID: "easylist_cookie", Label: "Cookie Notice Blocker (EasyList Cookie)", URL: "https://secure.fanboy.co.nz/fanboy-cookiemonster.txt"},
	{ID: "fanboy_annoyances", Label: "Annoying Distractions (Fanboy's Annoyances)", URL: "https://easylist.to/easylist/fanboy-annoyance.txt"},
	{ID: "fanboy_social", Label: "Social Media Blocker (Fanboy's Social)", URL: "https://easylist.to/easylist/fanboy-social.txt"},
	{ID: "adguard_tracking", Label: "Tracking URL Blocker (AdGuard)", URL: "https://filters.adtidy.org/extension/ublock/filters/17.txt"},
	{ID: "abpindo", Label: "Indonesian Website Ad Blocker (ABPindo)", URL: "https://raw.githubusercontent.com/ABPindo/indonesianadblockrules/master/subscriptions/abpindo.txt"},
	{ID: "yt_shorts", Label: "YouTube Shorts Blocker", URL: ""},
	{ID: "yt_end_elements", Label: "YouTube End Video Elements Blocker", URL: ""},
}

// SyncFilterLists loads cached filter lists into fe immediately and downloads any missing
// or stale (>24h) enabled lists in the background, calling onUpdated when rules reload.
func SyncFilterLists(cacheDir string, fe *FilterEngine, enabledIDs []string, onUpdated func(count int)) {
	if fe == nil {
		return
	}
	filterDir := filepath.Join(cacheDir, "filters")
	_ = os.MkdirAll(filterDir, 0o755)

	enabled := make(map[string]bool, len(enabledIDs))
	for _, id := range enabledIDs {
		enabled[id] = true
	}

	applyCached := func() int {
		var rules []string
		for _, def := range AvailableFilterLists {
			if !enabled[def.ID] || def.URL == "" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(filterDir, def.ID+".txt"))
			if err == nil && len(data) > 0 {
				lines := strings.Split(string(data), "\n")
				rules = append(rules, lines...)
			}
		}
		fe.LoadExternalRules(rules, enabled)
		return fe.RuleCount()
	}

	// Apply immediately from disk cache
	count := applyCached()
	if onUpdated != nil {
		onUpdated(count)
	}

	// Fetch missing or stale lists in background
	go func() {
		client := &http.Client{Timeout: 15 * time.Second}
		changed := false
		for _, def := range AvailableFilterLists {
			if !enabled[def.ID] || def.URL == "" {
				continue
			}
			p := filepath.Join(filterDir, def.ID+".txt")
			if info, err := os.Stat(p); err == nil && info.Size() > 0 && time.Since(info.ModTime()) < 24*time.Hour {
				continue
			}
			resp, err := client.Get(def.URL)
			if err != nil {
				continue
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 12*1024*1024))
			resp.Body.Close()
			if err == nil && len(body) > 256 {
				tmp := p + ".tmp"
				if os.WriteFile(tmp, body, 0o644) == nil {
					_ = os.Rename(tmp, p)
					changed = true
				}
			}
		}
		if changed {
			newCount := applyCached()
			if onUpdated != nil {
				onUpdated(newCount)
			}
		}
	}()
}
