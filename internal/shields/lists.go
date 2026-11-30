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
	ID       string
	Category string // "general" or "regional"
	Label    string
	URL      string
}

// AvailableFilterLists lists all general, YouTube, annoyance, and regional filter lists in GoSwim.
var AvailableFilterLists = []FilterListDef{
	// General, Annoyances & YouTube
	{ID: "easylist", Category: "general", Label: "Core Ads (EasyList)", URL: "https://easylist.to/easylist/easylist.txt"},
	{ID: "easyprivacy", Category: "general", Label: "Trackers (EasyPrivacy)", URL: "https://easylist.to/easylist/easyprivacy.txt"},
	{ID: "easylist_cookie", Category: "general", Label: "Cookie notice blocker (EasyList Cookie)", URL: "https://secure.fanboy.co.nz/fanboy-cookiemonster.txt"},
	{ID: "fanboy_annoyances", Category: "general", Label: "Annoying distractions blocker (Fanboy's Annoyances)", URL: "https://easylist.to/easylist/fanboy-annoyance.txt"},
	{ID: "ai_suggestions", Category: "general", Label: "AI suggestions blocker", URL: ""},
	{ID: "newsletter_popup", Category: "general", Label: "Newsletter popup blocker (Fanboy's Anti-Newsletter)", URL: "https://easylist.to/easylist/fanboy-newsletter.txt"},
	{ID: "mobile_app_promo", Category: "general", Label: "Mobile app promo blocker (Fanboy's Mobile Notifications)", URL: "https://secure.fanboy.co.nz/fanboy-mobile-notifications.txt"},
	{ID: "fanboy_social", Category: "general", Label: "Social media blocker (Fanboy's Social)", URL: "https://easylist.to/easylist/fanboy-social.txt"},
	{ID: "yt_shorts", Category: "general", Label: "YouTube Shorts blocker", URL: ""},
	{ID: "yt_playables", Category: "general", Label: "YouTube Playables blocker", URL: ""},
	{ID: "yt_mobile_recs", Category: "general", Label: "YouTube recommendations blocker (mobile-only)", URL: ""},
	{ID: "yt_autodubbed", Category: "general", Label: "YouTube autodubbed videos blocker", URL: ""},
	{ID: "yt_end_elements", Category: "general", Label: "YouTube end video elements blocker", URL: ""},
	{ID: "yt_members_only", Category: "general", Label: "YouTube members-only video blocker", URL: ""},
	{ID: "yt_mobile_distractions", Category: "general", Label: "YouTube distractions elements blocker (mobile-only)", URL: ""},
	{ID: "yt_thumbnails", Category: "general", Label: "YouTube thumbnail image blocker", URL: ""},
	{ID: "adguard_tracking", Category: "general", Label: "Tracking URL blocker (AdGuard URL Tracking)", URL: "https://filters.adtidy.org/extension/ublock/filters/17.txt"},
	{ID: "chat_app_blocker", Category: "general", Label: "Chat app blocker (Fanboy's Anti-chat Apps)", URL: ""},

	// Regional & Special Lists
	{ID: "anti_porn", Category: "regional", Label: "Porn blocker (Blocklists Anti-Porn)", URL: "https://raw.githubusercontent.com/StevenBlack/hosts/master/alternates/porn-only/hosts"},
	{ID: "lang_ar", Category: "regional", Label: "Arabic (Liste AR)", URL: "https://easylist-downloads.adblockplus.org/liste_ar.txt"},
	{ID: "lang_bg", Category: "regional", Label: "Bulgarian (Bulgarian Adblock list)", URL: "https://stanev.org/abp/adblock_bg.txt"},
	{ID: "lang_zh", Category: "regional", Label: "Chinese (AdGuard Chinese)", URL: "https://filters.adtidy.org/extension/ublock/filters/224.txt"},
	{ID: "lang_zh_annoyances", Category: "regional", Label: "Chinese annoyances (CJX's Annoyance)", URL: "https://raw.githubusercontent.com/cjx82630/cjxlist/master/cjx-annoyance.txt"},
	{ID: "lang_cs_sk", Category: "regional", Label: "Czech and Slovak (EasyList Czech and Slovak)", URL: "https://raw.githubusercontent.com/tomasko126/easylistczechandslovak/master/filters.txt"},
	{ID: "lang_nl", Category: "regional", Label: "Dutch (AdGuard Dutch)", URL: "https://filters.adtidy.org/extension/ublock/filters/8.txt"},
	{ID: "lang_et", Category: "regional", Label: "Estonian (Eesti saitidele kohandatud filter)", URL: "https://adblock.ee/list.php"},
	{ID: "lang_fi", Category: "regional", Label: "Finnish (EasyList Finnish)", URL: "https://raw.githubusercontent.com/finnish-easylist-addition/finnish-easylist-addition/master/Finland_adb.txt"},
	{ID: "lang_fr", Category: "regional", Label: "French (AdGuard Français)", URL: "https://filters.adtidy.org/extension/ublock/filters/16.txt"},
	{ID: "lang_de", Category: "regional", Label: "German (EasyList Germany)", URL: "https://easylist.to/easylistgermany/easylistgermany.txt"},
	{ID: "lang_el", Category: "regional", Label: "Greek (Greek AdBlock Filter)", URL: "https://www.void.gr/kargig/void-gr-filters.txt"},
	{ID: "lang_he", Category: "regional", Label: "Hebrew (EasyList Hebrew)", URL: "https://raw.githubusercontent.com/easylist/EasyListHebrew/master/EasyListHebrew.txt"},
	{ID: "lang_hi", Category: "regional", Label: "Hindi (IndianList)", URL: "https://easylist-downloads.adblockplus.org/indianlist.txt"},
	{ID: "lang_hu", Category: "regional", Label: "Hungarian (Hufilter)", URL: "https://raw.githubusercontent.com/hufilter/hufilter/master/hufilter-ublock.txt"},
	{ID: "lang_is", Category: "regional", Label: "Icelandic (Icelandic ABP List)", URL: "https://adblock.gardar.net/is.abp.txt"},
	{ID: "abpindo", Category: "regional", Label: "Indonesian (ABPindo)", URL: "https://raw.githubusercontent.com/ABPindo/indonesianadblockrules/master/subscriptions/abpindo.txt"},
	{ID: "lang_it", Category: "regional", Label: "Italian (EasyList Italy)", URL: "https://easylist-downloads.adblockplus.org/easylistitaly.txt"},
	{ID: "lang_ja", Category: "regional", Label: "Japanese (AdGuard Japanese)", URL: "https://filters.adtidy.org/extension/ublock/filters/7.txt"},
	{ID: "lang_ko", Category: "regional", Label: "Korean (List KR)", URL: "https://raw.githubusercontent.com/List-KR/List-KR/master/filter.txt"},
	{ID: "lang_lv", Category: "regional", Label: "Latvian (Latvian List)", URL: "https://notabug.org/latvian-list/adblock-latvian/raw/master/lists/latvian-list.txt"},
	{ID: "lang_lt", Category: "regional", Label: "Lithuanian (EasyList Lithuania)", URL: "https://raw.githubusercontent.com/EasyList-Lithuania/easylist_lithuania/master/easylistlithuania.txt"},
	{ID: "lang_mk", Category: "regional", Label: "Macedonian (Macedonian adBlock Filters)", URL: "https://raw.githubusercontent.com/RandomAdversary/Macedonian-adBlock-Filters/master/Filters"},
	{ID: "lang_nordic", Category: "regional", Label: "Nordic (Dandelion Sprout's Nordic)", URL: "https://raw.githubusercontent.com/DandelionSprout/adfilt/master/NorwegianList.txt"},
	{ID: "lang_fa", Category: "regional", Label: "Persian (PersianBlocker)", URL: "https://raw.githubusercontent.com/MasterKia/PersianBlocker/main/PersianBlocker.txt"},
	{ID: "lang_pl", Category: "regional", Label: "Polish (Oficjalne Polskie Filtry)", URL: "https://raw.githubusercontent.com/MajkiIT/polish-ads-filter/master/polish-adblock-filters/adblock.txt"},
	{ID: "lang_ro", Category: "regional", Label: "Romanian (ROad Block List Light)", URL: "https://www.zoso.ro/pages/rolist.txt"},
	{ID: "lang_ru_adguard", Category: "regional", Label: "Russian (AdGuard Russian)", URL: "https://filters.adtidy.org/extension/ublock/filters/1.txt"},
	{ID: "lang_ru_adlist", Category: "regional", Label: "Russian (RU AdList)", URL: "https://easylist-downloads.adblockplus.org/ruadlist+easylist.txt"},
	{ID: "lang_sl", Category: "regional", Label: "Slovenian (Slovenian List)", URL: "https://raw.githubusercontent.com/betterwebleon/slovenian-list/master/filters.txt"},
	{ID: "lang_es", Category: "regional", Label: "Spanish (EasyList Spanish)", URL: "https://easylist-downloads.adblockplus.org/easylistspanish.txt"},
	{ID: "lang_es_pt", Category: "regional", Label: "Spanish and Portuguese (AdGuard ES/PT)", URL: "https://filters.adtidy.org/extension/ublock/filters/9.txt"},
	{ID: "lang_sv", Category: "regional", Label: "Swedish (Frellwit's Swedish Filter)", URL: "https://raw.githubusercontent.com/lassekongo83/Frellwits-filter-lists/master/Frellwits-Swedish-Filter.txt"},
	{ID: "lang_th", Category: "regional", Label: "Thai (EasyList Thailand)", URL: "https://raw.githubusercontent.com/easylist-thailand/easylist-thailand/master/subscription/easylist-thailand.txt"},
	{ID: "lang_tr", Category: "regional", Label: "Turkish (AdGuard Turkish)", URL: "https://filters.adtidy.org/extension/ublock/filters/13.txt"},
	{ID: "lang_vi", Category: "regional", Label: "Vietnamese (ABPVN)", URL: "https://raw.githubusercontent.com/abpvn/abpvn/master/filter/abpvn.txt"},
	{ID: "experimental_rules", Category: "regional", Label: "Experimental ad blocker", URL: ""},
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

	count := applyCached()
	if onUpdated != nil {
		onUpdated(count)
	}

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
