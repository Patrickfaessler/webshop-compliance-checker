package worker

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/rules"
)

// C-7d: shops redirect by IP and language. When the start page lands on another locale or language than its
// address implies, the report says so.

var localeSegment = regexp.MustCompile(`^[a-z]{2}([-_][a-z]{2,4})?$`)

// tldLang is the language a country domain implies; other domains (.com, .eu, …) imply none.
var tldLang = map[string]string{"de": "de", "at": "de", "ch": "de", "fr": "fr", "it": "it", "es": "es", "nl": "nl", "pl": "pl",
	"cz": "cs", "dk": "da", "se": "sv", "pt": "pt", "fi": "fi", "hu": "hu", "ro": "ro", "sk": "sk", "si": "sl", "hr": "hr"}

func firstSeg(u *url.URL) string {
	seg, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	return strings.ToLower(seg)
}

// htmlLang returns the primary language subtag of <html lang>, lowercase; "" if missing.
func htmlLang(src string) string {
	lang := ""
	domutil.Walk(domutil.Parse(src), func(n *html.Node) bool {
		if domutil.IsElement(n, "html") {
			lang, _ = domutil.Attr(n, "lang")
			return false
		}
		return lang == ""
	})
	primary, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(lang)), "-")
	return primary
}

// localeNote returns the German C-7d note for the start page, or "".
func localeNote(start rules.Page) string {
	req, err1 := url.Parse(start.RequestedURL)
	fin, err2 := url.Parse(start.URL)
	if err1 != nil || err2 != nil || start.RequestedURL == "" {
		return ""
	}
	lang := htmlLang(start.HTML)
	const tail = " Kundinnen und Kunden in Ihrem Land sehen möglicherweise eine andere Version."
	if to := firstSeg(fin); to != firstSeg(req) && localeSegment.MatchString(to) {
		note := "Der Shop hat uns auf die Version „/" + to + "/“ weitergeleitet"
		if lang != "" {
			note += " (Sprache der Seite: " + lang + ")"
		}
		return note + "." + tail
	}
	host := strings.ToLower(req.Hostname())
	want := tldLang[host[strings.LastIndex(host, ".")+1:]]
	if want != "" && lang != "" && lang != want {
		return "Die Startseite wurde uns in der Sprache „" + lang + "“ ausgeliefert, obwohl die Adresse auf „" + want + "“ schließen lässt." + tail
	}
	return ""
}
