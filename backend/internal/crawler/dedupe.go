package crawler

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
)

// Duplicate pages on real shops (C-7c): query variants, canonical URLs and locale copies.

// contentParams are the query parameters that select different content and are kept; all others (tracking,
// sorting, UI state) are dropped before a link is queued.
var contentParams = map[string]bool{"page": true, "p": true, "id": true, "product": true, "variant": true}

// cleanQuery removes non-content query parameters; ok is false for links that must not be followed (search
// results, q=…).
func cleanQuery(u *url.URL) bool {
	if u.RawQuery == "" {
		return true
	}
	q := u.Query()
	if q.Has("q") {
		return false
	}
	for k := range q {
		if !contentParams[strings.ToLower(k)] {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return true
}

// alternate is one <link rel="alternate" hreflang> of a page: its URL and the primary language subtag of hreflang
// ("de" for de-DE, "x" for x-default).
type alternate struct{ URL, Lang string }

// headLinks returns the canonical URL and the hreflang alternates declared in the page, resolved against pageURL.
func headLinks(pageURL, htmlSrc string) (canonical string, alternates []alternate) {
	base, err := url.Parse(pageURL)
	if err != nil {
		return "", nil
	}
	domutil.Walk(domutil.Parse(htmlSrc), func(n *html.Node) bool {
		if domutil.IsElement(n, "body") {
			return false
		}
		if !domutil.IsElement(n, "link") {
			return true
		}
		rel, _ := domutil.Attr(n, "rel")
		href, ok := domutil.Attr(n, "href")
		if !ok {
			return false
		}
		u, err := base.Parse(strings.TrimSpace(href))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return false
		}
		u.Fragment = ""
		switch rels := strings.Fields(strings.ToLower(rel)); {
		case contains(rels, "canonical") && canonical == "":
			canonical = u.String()
		case contains(rels, "alternate"):
			if hl, has := domutil.Attr(n, "hreflang"); has {
				alternates = append(alternates, alternate{URL: u.String(), Lang: primaryLang(hl)})
			}
		}
		return false
	})
	return canonical, alternates
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// firstSegment is the first path segment ("en-eu" for /en-eu/pages/x), lowercase; "" for the root.
func firstSegment(u *url.URL) string {
	seg, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	return strings.ToLower(seg)
}

// otherLocales returns the locale path prefixes of the hreflang alternates that are not the start page's own
// (C-7c): links under them are not followed. Alternates on other hosts or without a path prefix are ignored.
// The start page's own prefix is the first path segment of its URL or of its canonical; a prefix whose hreflang
// names the start page's language (<html lang>, pageLang) is also its own: a root page "/" that declares
// hreflang="de-DE" → /de/ and canonical /de/ is the German shop, not another language (fieldtest-1 replay: the
// whole shop was skipped).
func otherLocales(startURL, canonical, pageLang string, alternates []alternate, same func(host string) bool) map[string]bool {
	su, err := url.Parse(startURL)
	if err != nil {
		return nil
	}
	langs := map[string][]string{} // prefix → hreflang languages
	for _, a := range alternates {
		au, err := url.Parse(a.URL)
		if err != nil || !same(au.Hostname()) {
			continue
		}
		if seg := firstSegment(au); seg != "" {
			langs[seg] = append(langs[seg], a.Lang)
		}
	}
	own := map[string]bool{firstSegment(su): true}
	if cu, err := url.Parse(canonical); err == nil && canonical != "" && same(cu.Hostname()) {
		own[firstSegment(cu)] = true
	}
	pageLang = primaryLang(pageLang)
	prefixes := map[string]bool{}
	for seg, ls := range langs {
		if own[seg] || (pageLang != "" && contains(ls, pageLang)) {
			continue
		}
		prefixes[seg] = true
	}
	if len(prefixes) == 0 {
		return nil
	}
	return prefixes
}

// primaryLang is the lowercase primary subtag of a language tag: "de" for "de-DE", "" for "".
func primaryLang(tag string) string {
	p, _, _ := strings.Cut(strings.TrimSpace(tag), "-")
	p, _, _ = strings.Cut(p, "_")
	return strings.ToLower(p)
}

// htmlLang is the lang attribute of the page's <html> element, "" if missing.
func htmlLang(htmlSrc string) string {
	lang := ""
	domutil.Walk(domutil.Parse(htmlSrc), func(n *html.Node) bool {
		if domutil.IsElement(n, "html") {
			lang, _ = domutil.Attr(n, "lang")
			return false
		}
		return true
	})
	return lang
}
