package crawler

import (
	"fmt"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Spec: specs/05-crawler.md C-6 (arbitrary sites), C-BOT (our own bot).

// Reasons a scan cannot run at all (C-6a, C-6e, C-BOT).
const (
	BlockedRobots     = "robots"         // robots.txt disallows the start page for us
	BlockedProtection = "bot_protection" // challenge page, CAPTCHA or 401/403/429/503 on the start page
	BlockedRedirect   = "redirect"       // the start page redirects to another site
)

// BlockedError says the site does not allow (or does not lead to) a scan. The scan ends as `blocked`.
type BlockedError struct {
	Reason string
	Detail string // challenge vendor, or the redirect target
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("crawler: blocked (%s): %s", e.Reason, e.Detail)
}

// MessageDe is the German text shown to the user (C-6a, C-6e, C-BOT).
func (e *BlockedError) MessageDe() string {
	switch e.Reason {
	case BlockedRobots:
		return "Die Seite erlaubt in ihrer robots.txt keine automatische Prüfung durch unseren Bot. Wir halten uns daran."
	case BlockedRedirect:
		return "Die Startseite leitet auf eine andere Website weiter (" + e.Detail + "). Bitte prüfen Sie diese Adresse direkt."
	default:
		m := "Die Seite lässt automatische Prüfungen nicht zu (Bot-Schutz"
		if e.Detail != "" {
			m += ": " + e.Detail
		}
		return m + "). Wir umgehen solche Sperren nicht."
	}
}

// challengeSigns are markers of bot-protection pages, lowercase, with the vendor name shown to the user.
var challengeSigns = []struct{ sign, vendor string }{
	{"challenges.cloudflare.com", "Cloudflare"},
	{"cf-chl-", "Cloudflare"},
	{"_cf_chl_opt", "Cloudflare"},
	{"<title>just a moment...</title>", "Cloudflare"},
	{"<title>attention required! | cloudflare</title>", "Cloudflare"},
	{"captcha-delivery.com", "DataDome"},
	{"px-captcha", "PerimeterX/HUMAN"},
	{"_incapsula_resource", "Imperva"},
	{"sucuri website firewall", "Sucuri"},
	{"ddos-guard", "DDoS-Guard"},
	{"<title>access denied</title>", "Akamai"},
	{"awswaf", "AWS WAF"},
}

// challengeStatus are start-page statuses that mean "not for bots" rather than "page broken".
var challengeStatus = map[int]bool{401: true, 403: true, 429: true, 503: true}

// Challenge reports whether a loaded page is a bot-protection page instead of the real content (C-6a).
// A known marker counts on any status; a blocking status alone counts too, without vendor.
func Challenge(status int, htmlSrc string) (vendor string, ok bool) {
	l := strings.ToLower(htmlSrc)
	for _, c := range challengeSigns {
		if strings.Contains(l, c.sign) {
			return c.vendor, true
		}
	}
	return "", challengeStatus[status]
}

// sameSite reports whether two hosts share their registrable domain (eTLD+1), e.g. shop.example.at and
// www.example.at (C-6e). Hosts without a registrable domain (IPs, localhost) only match themselves.
func sameSite(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if a == b {
		return true
	}
	ra, err1 := publicsuffix.EffectiveTLDPlusOne(a)
	rb, err2 := publicsuffix.EffectiveTLDPlusOne(b)
	return err1 == nil && err2 == nil && ra == rb
}

// MinTextLen is the visible text length below which a page counts as empty after loading (C-6c). Low on purpose:
// a short but complete legal notice has ~100–200 characters, a single-page app that did not render has almost none.
const MinTextLen = 60

// contentSignalsScript measures the visible text length and whether a fixed cookie/consent layer covers the page
// centre (C-6b, C-6c). It only reads the page.
const contentSignalsScript = `(() => {
  const text = (document.body && document.body.innerText || '').replace(/\s+/g, ' ').trim();
  const words = /cookie|consent|einwillig|zustimm|datenschutz|privacy|tracking/i;
  const vw = window.innerWidth, vh = window.innerHeight;
  let overlay = false;
  for (const [fx, fy] of [[0.5, 0.5], [0.3, 0.4], [0.7, 0.4]]) {
    let el = document.elementFromPoint(vw * fx, vh * fy);
    while (el && el !== document.body && el !== document.documentElement) {
      const cs = getComputedStyle(el);
      if (cs.position === 'fixed' || cs.position === 'sticky') {
        // a fixed layer over a point inside the page; it counts if it talks about cookies/consent
        const label = el.id + ' ' + (typeof el.className === 'string' ? el.className : '');
        overlay = words.test((el.innerText || '').slice(0, 2000)) || words.test(label);
        break;
      }
      el = el.parentElement;
    }
    if (overlay) break;
  }
  return { textLen: text.length, overlay };
})()`

type contentSignals struct {
	TextLen int  `json:"textLen"`
	Overlay bool `json:"overlay"`
}
