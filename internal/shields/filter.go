package shields

import (
	"net/url"
	"strings"
	"sync"
)

// FilterEngine evaluates network request URLs against domain and pattern blocklists.
type FilterEngine struct {
	mu             sync.RWMutex
	blockedDomains map[string]struct{}
	allowedDomains map[string]struct{}
	urlPatterns    []string
	customRules    []string
	enabledLists   map[string]bool
}

// NewFilterEngine creates a FilterEngine preloaded with default ad and tracker rules.
func NewFilterEngine() *FilterEngine {
	fe := &FilterEngine{
		blockedDomains: make(map[string]struct{}, len(defaultBlockedDomains)),
		allowedDomains: make(map[string]struct{}),
		urlPatterns:    append([]string(nil), defaultURLPatterns...),
		enabledLists:   map[string]bool{"easylist": true, "easyprivacy": true, "easylist_cookie": true, "fanboy_annoyances": true},
	}
	for _, d := range defaultBlockedDomains {
		fe.blockedDomains[d] = struct{}{}
	}
	return fe
}

// LoadExternalRules merges downloaded filter list lines and custom rules into the engine.
func (fe *FilterEngine) LoadExternalRules(listRules []string, enabled map[string]bool) {
	fe.mu.Lock()
	defer fe.mu.Unlock()

	fe.blockedDomains = make(map[string]struct{}, len(defaultBlockedDomains)+len(listRules)/4)
	fe.allowedDomains = make(map[string]struct{})
	fe.urlPatterns = append([]string(nil), defaultURLPatterns...)
	if enabled != nil {
		fe.enabledLists = enabled
	}

	for _, d := range defaultBlockedDomains {
		fe.blockedDomains[d] = struct{}{}
	}
	for _, r := range listRules {
		fe.addRuleLocked(r, false)
	}
	for _, r := range fe.customRules {
		fe.addRuleLocked(r, false)
	}
}

// IsListEnabled reports whether a built-in feature list (e.g. yt_shorts) is enabled.
func (fe *FilterEngine) IsListEnabled(id string) bool {
	fe.mu.RLock()
	defer fe.mu.RUnlock()
	return fe.enabledLists[id]
}

// LoadCustomRules replaces custom rules and re-applies them to the engine.
func (fe *FilterEngine) LoadCustomRules(rules []string) {
	fe.mu.Lock()
	defer fe.mu.Unlock()

	fe.blockedDomains = make(map[string]struct{}, len(defaultBlockedDomains)+len(rules))
	fe.allowedDomains = make(map[string]struct{})
	fe.urlPatterns = append([]string(nil), defaultURLPatterns...)
	fe.customRules = nil

	for _, d := range defaultBlockedDomains {
		fe.blockedDomains[d] = struct{}{}
	}
	for _, r := range rules {
		fe.addRuleLocked(r, true)
	}
}

// AddRule parses and registers a single EasyList, hosts-file, or pattern rule.
func (fe *FilterEngine) AddRule(rule string) {
	fe.mu.Lock()
	defer fe.mu.Unlock()
	fe.addRuleLocked(rule, true)
}

func (fe *FilterEngine) addRuleLocked(raw string, saveCustom bool) {
	rule := strings.TrimSpace(raw)
	if rule == "" || strings.HasPrefix(rule, "!") || strings.HasPrefix(rule, "#") || strings.HasPrefix(rule, "[") {
		return
	}
	// Skip cosmetic / scriptlet lines during network rule parsing
	if strings.Contains(rule, "##") || strings.Contains(rule, "#@#") || strings.Contains(rule, "#?#") {
		return
	}
	if saveCustom {
		fe.customRules = append(fe.customRules, rule)
	}

	if idx := strings.IndexByte(rule, '$'); idx != -1 {
		rule = rule[:idx]
		if rule == "" {
			return
		}
	}

	if strings.HasPrefix(rule, "@@||") {
		dom := strings.TrimSuffix(strings.TrimPrefix(rule, "@@||"), "^")
		if dom != "" && !strings.ContainsAny(dom, "*?/") {
			fe.allowedDomains[strings.ToLower(dom)] = struct{}{}
		}
		return
	}

	if strings.HasPrefix(rule, "0.0.0.0 ") || strings.HasPrefix(rule, "127.0.0.1 ") {
		fields := strings.Fields(rule)
		if len(fields) >= 2 {
			fe.blockedDomains[strings.ToLower(fields[1])] = struct{}{}
		}
		return
	}

	if strings.HasPrefix(rule, "||") {
		dom := strings.TrimPrefix(rule, "||")
		if strings.HasSuffix(dom, "^") && !strings.ContainsAny(dom[:len(dom)-1], "*?/") {
			fe.blockedDomains[strings.ToLower(dom[:len(dom)-1])] = struct{}{}
			return
		}
		if idx := strings.IndexAny(dom, "^/$"); idx != -1 {
			hostPart := dom[:idx]
			rest := dom[idx:]
			if rest == "^" || rest == "" {
				if hostPart != "" && !strings.ContainsAny(hostPart, "*?") {
					fe.blockedDomains[strings.ToLower(hostPart)] = struct{}{}
				}
				return
			}
		}
	}

	if !strings.Contains(rule, "/") && strings.Contains(rule, ".") && !strings.ContainsAny(rule, "*?=") {
		fe.blockedDomains[strings.ToLower(rule)] = struct{}{}
		return
	}

	if len(rule) >= 6 && !strings.ContainsAny(rule, "*?") {
		fe.urlPatterns = append(fe.urlPatterns, strings.ToLower(rule))
	}
}

// ShouldBlock reports whether rawURL should be blocked and returns the matched rule reason.
func (fe *FilterEngine) ShouldBlock(rawURL string) (bool, string) {
	return fe.ShouldBlockForPage(rawURL, "")
}

// ShouldBlockForPage evaluates rawURL with awareness of the top-level pageHost
// (avoiding hard network cancellations on first-party media/anti-adblock bait paths).
func (fe *FilterEngine) ShouldBlockForPage(rawURL string, pageHost string) (bool, string) {
	lower := strings.ToLower(rawURL)
	if strings.HasPrefix(lower, "about:") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "blob:") ||
		strings.HasPrefix(lower, "chrome:") ||
		strings.HasPrefix(lower, "devtools:") {
		return false, ""
	}

	u, err := url.Parse(lower)
	if err != nil || u.Host == "" {
		return false, ""
	}
	host := u.Hostname()

	// On YouTube, avoid hard-canceling YouTube/GoogleVideo/DoubleClick ad-bait network calls
	// that trigger anti-adblock detection; ad payloads are pruned via Brave-style JSON-prune scriptlets.
	if isYouTubeHost(pageHost) {
		if isYouTubeHost(host) ||
			strings.HasSuffix(host, ".googlevideo.com") ||
			strings.HasSuffix(host, ".ytimg.com") ||
			strings.HasSuffix(host, ".ggpht.com") ||
			host == "youtubei.googleapis.com" ||
			strings.Contains(lower, "doubleclick.net") ||
			strings.Contains(lower, "googlesyndication.com") {
			return false, ""
		}
	}

	fe.mu.RLock()
	defer fe.mu.RUnlock()

	if fe.matchDomainLocked(host, fe.allowedDomains) != "" {
		return false, ""
	}
	if matched := fe.matchDomainLocked(host, fe.blockedDomains); matched != "" {
		return true, "domain:" + matched
	}

	for _, pat := range fe.urlPatterns {
		if strings.Contains(lower, pat) {
			return true, "pattern:" + pat
		}
	}
	return false, ""
}

func isYouTubeHost(host string) bool {
	h := strings.ToLower(host)
	return h == "youtube.com" || strings.HasSuffix(h, ".youtube.com") || h == "youtu.be"
}

func (fe *FilterEngine) matchDomainLocked(host string, table map[string]struct{}) string {
	cur := host
	for cur != "" {
		if _, ok := table[cur]; ok {
			return cur
		}
		dot := strings.IndexByte(cur, '.')
		if dot == -1 {
			break
		}
		cur = cur[dot+1:]
	}
	return ""
}

// RuleCount returns the total number of active domain and pattern rules.
func (fe *FilterEngine) RuleCount() int {
	fe.mu.RLock()
	defer fe.mu.RUnlock()
	return len(fe.blockedDomains) + len(fe.urlPatterns)
}

var defaultBlockedDomains = []string{
	"doubleclick.net", "googlesyndication.com", "googleadservices.com", "googletagmanager.com",
	"google-analytics.com", "ssl.google-analytics.com", "adservice.google.com",
	"pagead2.googlesyndication.com", "tpc.googlesyndication.com", "analytics.google.com",
	"ads.youtube.com", "s.youtube.com",
	"connect.facebook.net", "pixel.facebook.com", "an.facebook.com",
	"ads-twitter.com", "static.ads-twitter.com", "analytics.twitter.com",
	"ads.tiktok.com", "analytics.tiktok.com", "business-api.tiktok.com",
	"ads.linkedin.com", "px.ads.linkedin.com", "snap.licdn.com",
	"ads.pinterest.com", "ct.pinterest.com", "trk.pinterest.com",
	"sc-static.net", "tr.snapchat.com", "ads.reddit.com", "alb.reddit.com", "events.reddit.com",
	"bat.bing.com", "c.bing.com", "ads.yahoo.com", "analytics.yahoo.com", "gemini.yahoo.com",
	"criteo.com", "criteo.net", "outbrain.com", "taboola.com",
	"amazon-adsystem.com", "aax.amazon-adsystem.com", "adnxs.com", "appnexus.com",
	"pubmatic.com", "rubiconproject.com", "openx.net", "casalemedia.com", "indexww.com",
	"adsrvr.org", "bidswitch.net", "smartadserver.com", "yieldmo.com", "teads.tv",
	"mgid.com", "revcontent.com", "propellerads.com", "popads.net", "exoclick.com",
	"juicyads.com", "trafficjunky.net", "adroll.com", "mediavine.com", "adthrive.com",
	"raptive.com", "ezoic.net", "ezoic.com", "triplelift.com", "sharethrough.com",
	"33across.com", "lijit.com", "sovrn.com", "zemanta.com", "adform.net",
	"serving-sys.com", "sizmek.com", "flashtalking.com", "innovid.com", "spotxchange.com",
	"spotx.tv", "springserve.com", "lkqd.net", "stickyadstv.com", "mediamath.com",
	"mathtag.com", "turn.com", "zedo.com", "buysellads.com", "carbonads.com",
	"scorecardresearch.com", "b.scorecardresearch.com", "sb.scorecardresearch.com",
	"comscore.com", "quantserve.com", "hotjar.com", "mixpanel.com", "segment.io",
	"segment.com", "amplitude.com", "clarity.ms", "fullstory.com", "mouseflow.com",
	"crazyegg.com", "heap.io", "heapanalytics.com", "pendo.io", "chartbeat.com",
	"parsely.com", "optimizely.com", "vwo.com", "visualwebsiteoptimizer.com", "kissmetrics.com",
	"hs-analytics.net", "hs-scripts.com", "hsadspixel.net", "mktoresp.com", "pardot.com",
	"newrelic.com", "nr-data.net", "bam.nr-data.net", "sentry.io", "browser.sentry-cdn.com",
	"bugsnag.com", "rollbar.com", "datadoghq-browser-agent.com", "branch.io", "app.link",
	"appsflyer.com", "adjust.com", "kochava.com", "singular.net", "moatads.com",
	"doubleverify.com", "adsafeprotected.com", "imrworldwide.com", "demdex.net",
	"omtrdc.net", "2o7.net", "krxd.net", "bluekai.com", "eyeota.net", "exelator.com",
	"addthis.com", "sharethis.com", "mc.yandex.ru", "an.yandex.ru", "top-fwz1.mail.ru",
}

var defaultURLPatterns = []string{
	"/pagead/", "/adserver/", "/ads/js/", "/ads/api/", "/adsystem/", "/adsense/",
	"/fbevents.js", "/gtag/js", "/gtm.js", "/analytics.js", "/pixel.gif", "/tr/?id=",
	"doubleclick.net/gampad", "/prebid", "/gpt/pubads",
	"youtube.com/api/stats/ads", "youtube.com/pagead/",
}
