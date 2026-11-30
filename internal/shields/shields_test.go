package shields

import "testing"

func TestFilterEngineDomainsAndExceptions(t *testing.T) {
	fe := NewFilterEngine()
	blocked, reason := fe.ShouldBlock("https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js")
	if !blocked || reason == "" {
		t.Fatalf("expected googlesyndication to be blocked, got blocked=%v reason=%q", blocked, reason)
	}
	blocked, _ = fe.ShouldBlock("https://example.com/index.html")
	if blocked {
		t.Fatalf("expected example.com not to be blocked")
	}
	fe.AddRule("||ads.example.org^")
	if blocked, _ := fe.ShouldBlock("https://sub.ads.example.org/banner.js"); !blocked {
		t.Fatalf("expected sub.ads.example.org to be blocked")
	}
	fe.AddRule("@@||sub.ads.example.org^")
	if blocked, _ := fe.ShouldBlock("https://sub.ads.example.org/banner.js"); blocked {
		t.Fatalf("expected exception rule to allow sub.ads.example.org")
	}
}

func TestSanitizeURLAndNormalizeInput(t *testing.T) {
	cleaned, upgraded, stripped := SanitizeURL("http://example.com/post?id=42&utm_source=x&fbclid=abc", true, true)
	if !upgraded || stripped != 2 || cleaned != "https://example.com/post?id=42" {
		t.Fatalf("unexpected sanitize result: cleaned=%s upgraded=%v stripped=%d", cleaned, upgraded, stripped)
	}
	if got := NormalizeInput("example.com", "duckduckgo"); got != "https://example.com" {
		t.Fatalf("expected https://example.com, got %s", got)
	}
	if got := NormalizeInput("golang browser", "startpage"); got != "https://www.startpage.com/do/search?q=golang+browser" {
		t.Fatalf("unexpected search URL: %s", got)
	}
}

func TestYouTubeAntiAdblockSafeFiltering(t *testing.T) {
	fe := NewFilterEngine()

	// Essential YouTube & ad-bait paths must not be hard-canceled on youtube.com
	if blocked, _ := fe.ShouldBlockForPage("https://www.youtube.com/youtubei/v1/player", "www.youtube.com"); blocked {
		t.Fatalf("expected youtube player API not to be hard-blocked")
	}
	if blocked, _ := fe.ShouldBlockForPage("https://googleads.g.doubleclick.net/pagead/id", "www.youtube.com"); blocked {
		t.Fatalf("expected doubleclick bait on youtube.com to be handled by scriptlet rather than hard-blocked")
	}
	// Third-party trackers still blocked on YouTube
	if blocked, _ := fe.ShouldBlockForPage("https://connect.facebook.net/en_US/fbevents.js", "www.youtube.com"); !blocked {
		t.Fatalf("expected third-party tracker to still be blocked on youtube.com")
	}

	ytScript := BuildSiteScript("https://www.youtube.com/watch?v=123", true, true)
	if !stringsContainsAll(ytScript, []string{"pruneAds", "adPlacements", "ytInitialPlayerResponse"}) {
		t.Fatalf("expected YouTube JSON-prune scriptlet in BuildSiteScript")
	}
	otherScript := BuildSiteScript("https://example.com", true, false)
	if stringsContainsAll(otherScript, []string{"ytInitialPlayerResponse"}) {
		t.Fatalf("did not expect YouTube scriptlet on example.com")
	}
}

func stringsContainsAll(s string, subs []string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
