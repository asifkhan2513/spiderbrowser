package browser

import (
	"encoding/json"
	"strings"
)

// Static selectors also hide new ad slots added by infinite scrolling.
// Never hide the video surface, playback controls or player error notices.
const slots = `
 ins.adsbygoogle, iframe[id^="google_ads_iframe_"], [id^="div-gpt-ad-"],
 [data-ad-slot], [data-ad-client^="ca-pub-"], [data-google-query-id],
 [data-testid="ad-slot"], [aria-label="Advertisement" i], .ad-slot,
 .ad-container, .ad-banner, .ad-wrapper, .adsbygoogle, .advertisement,
 .advertisement-container, .sponsored-ad, #ad-banner, #ad-container,
 iframe[src*="doubleclick.net/"], iframe[src*="googlesyndication.com/"],
 iframe[src*="amazon-adsystem.com/"], .OUTBRAIN, [id^="taboola-"],
 [id^="rcjsload_"], .taboola-placeholder
 {display:none!important}
`

const youtubeSlots = `
 ytd-ad-slot-renderer, ytd-display-ad-renderer, ytd-in-feed-ad-layout-renderer,
 ytd-promoted-sparkles-web-renderer, ytd-promoted-video-renderer,
 ytd-video-masthead-ad-v3-renderer, ytd-companion-slot-renderer,
 ytd-action-companion-ad-renderer, ytd-banner-promo-renderer,
 ytd-player-legacy-desktop-watch-ads-renderer, #masthead-ad, #player-ads,
 .ytp-ad-overlay-container, ytd-rich-item-renderer:has(ytd-ad-slot-renderer)
 {display:none!important}
`

func (a *app) applyCosmetics(t *tab) {
	if t.closed || t.web == nil || !strings.HasPrefix(t.URL, "http") {
		return
	}
	css := ""
	if a.config.Block {
		css = slots
		if isYouTube(t.URL) && !a.config.YouTubeCompat {
			css += youtubeSlots
		}
	}
	data, _ := json.Marshal(css)
	// On YouTube use the site's Skip control only when it is available.
	// Observe the ad UI, not every mutation of the page or the video clock.
	if isYouTube(t.URL) {
		enable := a.config.Block && !a.config.YouTubeCompat
		if enable {
			a.report(t.web.ExecuteScript(skipAvailable))
		} else {
			a.report(t.web.ExecuteScript("window.__spiderStopSkip?.()"))
		}
	}
	a.report(t.web.ExecuteScript(`(()=>{
 const key="spiderbrowser-cosmetic-rules";
 const old=document.querySelector("style#"+key);
 const css=` + string(data) + `;
 if(!css){old?.remove();return}
 const style=old||document.createElement("style");
 style.id=key;style.textContent=css;
 if(!old)(document.head||document.documentElement).append(style)
 })()`))
}

const skipAvailable = `(()=>{
 if(!/(^|\.)youtube\.com$/i.test(location.hostname))return;
 window.__spiderStopSkip?.();
 let target,observer,queued=false;
 function check(){
   queued=false;
   if(!target?.isConnected)return;
   const skip=target.querySelector('button.ytp-skip-ad-button:not([disabled]),button.ytp-ad-skip-button:not([disabled]),button.ytp-ad-skip-button-modern:not([disabled])');
   if(skip&&skip.getClientRects().length&&getComputedStyle(skip).visibility==='visible')skip.click();
 }
 function attach(){
   observer?.disconnect();
   target=document.querySelector('#movie_player .video-ads');
   if(!target)return;
   observer=new MutationObserver(()=>{
     if(!queued){queued=true;requestAnimationFrame(check)}
   });
   observer.observe(target,{childList:true,subtree:true,attributes:true,attributeFilter:['class','disabled','style']});
   check();
 }
 window.__spiderStopSkip=()=>{
   target=null;observer?.disconnect();
   removeEventListener('yt-navigate-finish',attach);
   removeEventListener('load',attach);
   delete window.__spiderStopSkip;
 };
 addEventListener('yt-navigate-finish',attach);
 addEventListener('load',attach);
 attach();
})()`
