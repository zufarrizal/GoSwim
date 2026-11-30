package shields

import (
	"net/url"
	"strings"
)

// BuildInitScript returns general cosmetic ad hiding and fingerprint hardening JS.
func BuildInitScript(shieldsOn bool, fingerprintOn bool) string {
	return BuildSiteScriptWithFilter("", shieldsOn, fingerprintOn, nil)
}

// BuildSiteScript returns site-aware ad-blocking, JSON-pruning scriptlets (for YouTube),
// cosmetic hiding, and fingerprint hardening JS.
func BuildSiteScript(pageURL string, shieldsOn bool, fingerprintOn bool) string {
	return BuildSiteScriptWithFilter(pageURL, shieldsOn, fingerprintOn, nil)
}

// BuildSiteScriptWithFilter builds site-aware JS including enabled FilterList toggles
// (YouTube Shorts, YouTube End Elements, Cookie banners).
func BuildSiteScriptWithFilter(pageURL string, shieldsOn bool, fingerprintOn bool, fe *FilterEngine) string {
	if !shieldsOn {
		return ""
	}

	host := ""
	if pageURL != "" {
		if u, err := url.Parse(strings.ToLower(pageURL)); err == nil {
			host = u.Hostname()
		}
	}

	var b strings.Builder
	b.WriteString(`(function(){if(window.__goswimInit)return;window.__goswimInit=true;`)

	if isYouTubeHost(host) {
		extraCSS := ""
		if fe != nil && fe.IsListEnabled("yt_shorts") {
			extraCSS += `ytd-rich-shelf-renderer[is-shorts],ytd-reel-shelf-renderer,ytd-guide-entry-renderer a[title="Shorts"],ytd-mini-guide-entry-renderer[aria-label="Shorts"]{display:none!important;}`
		}
		if fe != nil && fe.IsListEnabled("yt_playables") {
			extraCSS += `ytd-mini-game-card-view-model,ytd-guide-entry-renderer a[title="Playables"]{display:none!important;}`
		}
		if fe != nil && fe.IsListEnabled("yt_end_elements") {
			extraCSS += `.ytp-ce-element,.ytp-endscreen-content{display:none!important;}`
		}
		if fe != nil && fe.IsListEnabled("yt_members_only") {
			extraCSS += `ytd-rich-item-renderer:has(.badge-style-type-members-only),ytd-video-renderer:has(.badge-style-type-members-only){display:none!important;}`
		}
		if fe != nil && fe.IsListEnabled("yt_thumbnails") {
			extraCSS += `ytd-thumbnail img,yt-thumbnail-view-model img{visibility:hidden!important;}`
		}
		if fe != nil && (fe.IsListEnabled("yt_mobile_recs") || fe.IsListEnabled("yt_mobile_distractions")) {
			extraCSS += `ytm-rich-section-renderer,ytm-reel-shelf-renderer{display:none!important;}`
		}
		b.WriteString(`
function pruneAds(obj){
  if(!obj||typeof obj!=="object")return obj;
  try{
    delete obj.adPlacements;
    delete obj.playerAds;
    delete obj.adSlots;
    delete obj.adBreakHeartbeatParams;
    if(obj.playerResponse&&typeof obj.playerResponse==="object"){pruneAds(obj.playerResponse);}
  }catch(_){}
  return obj;
}
try{
  var origParse=JSON.parse;
  JSON.parse=function(text,reviver){
    var res=origParse.apply(this,arguments);
    if(res&&typeof res==="object"&&(res.adPlacements||res.playerAds||res.adSlots||res.playerResponse)){
      pruneAds(res);
    }
    return res;
  };
  if(typeof Response!=="undefined"&&Response.prototype.json){
    var origJson=Response.prototype.json;
    Response.prototype.json=function(){
      return origJson.apply(this,arguments).then(function(data){return pruneAds(data);});
    };
  }
  if(window.ytInitialPlayerResponse){pruneAds(window.ytInitialPlayerResponse);}
  var _ytpr=window.ytInitialPlayerResponse;
  Object.defineProperty(window,"ytInitialPlayerResponse",{
    configurable:true,
    get:function(){return _ytpr;},
    set:function(v){_ytpr=pruneAds(v);}
  });
}catch(_){}
function injectStyle(){
  try{
    if(document.getElementById("goswim-cosmetic-shield"))return;
    var s=document.createElement("style");
    s.id="goswim-cosmetic-shield";
    s.textContent="ytd-ad-slot-renderer,ytd-promoted-sparkles-web-renderer,ytd-banner-promo-renderer,ytd-display-ad-renderer,.ytp-ad-overlay-container,.ytp-ad-message-container{display:none!important;}` + extraCSS + `";
    (document.head||document.documentElement).appendChild(s);
  }catch(_){}
}
if(document.readyState==="loading"){window.addEventListener("DOMContentLoaded",injectStyle);}else{injectStyle();}
setInterval(function(){
  try{
    var player=document.querySelector(".html5-video-player");
    if(player&&player.classList.contains("ad-showing")){
      var v=player.querySelector("video");
      if(v){v.muted=true;if(isFinite(v.duration)&&v.duration>0){v.currentTime=v.duration;}}
      var btn=document.querySelector(".ytp-ad-skip-button,.ytp-skip-ad-button,.ytp-ad-skip-button-modern");
      if(btn){btn.click();}
    }
    var enf=document.querySelector("ytd-enforcement-message-view-model");
    if(enf){enf.remove();}
  }catch(_){}
},400);
`)
	} else {
		extraCSS := ""
		if fe != nil && fe.IsListEnabled("easylist_cookie") {
			extraCSS += `#onetrust-banner-sdk,#CybotCookiebotDialog,.qc-cmp2-container,[id*='cookie-banner'],[class*='cookie-banner'],[id*='cookie-consent'],[class*='cookie-consent']{display:none!important;}`
		}
		if fe != nil && fe.IsListEnabled("ai_suggestions") {
			extraCSS += `[data-attrid="SGE"],[aria-label*="AI Overview"],.M8OgIe{display:none!important;}`
		}
		if fe != nil && fe.IsListEnabled("newsletter_popup") {
			extraCSS += `[class*="newsletter-modal"],[id*="newsletter-popup"],[class*="newsletter-popup"]{display:none!important;}`
		}
		if fe != nil && fe.IsListEnabled("chat_app_blocker") {
			extraCSS += `#intercom-container,#drift-widget,.crisp-client,#launcher{display:none!important;}`
		}
		b.WriteString(`
function injectStyle(){
  try{
    if(document.getElementById("goswim-cosmetic-shield"))return;
    var s=document.createElement("style");
    s.id="goswim-cosmetic-shield";
    s.textContent="ins.adsbygoogle,[id^='google_ads_'],[id^='div-gpt-ad'],[data-ad],[data-ad-slot],[aria-label='Advertisement'],.adsbygoogle,.ad-banner,.ad-container,.ad-slot,.ad-wrapper,.advertisement,.sponsored-post{display:none!important;}` + extraCSS + `";
    (document.head||document.documentElement).appendChild(s);
  }catch(_){}
}
if(document.readyState==="loading"){window.addEventListener("DOMContentLoaded",injectStyle);}else{injectStyle();}
`)
	}

	if fingerprintOn {
		b.WriteString(`try{Object.defineProperty(navigator,"doNotTrack",{get:function(){return "1";}});if(typeof WebGLRenderingContext!=="undefined"){var orig=WebGLRenderingContext.prototype.getParameter;WebGLRenderingContext.prototype.getParameter=function(p){if(p===37445)return "Generic Vendor";if(p===37446)return "Generic Renderer";return orig.apply(this,arguments);};}}catch(_){}`)
	}
	b.WriteString(`})();`)
	return b.String()
}
