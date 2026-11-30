package a6

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/rules"
)

// noteHelper names a page that visitors only see inside a popup (spec A6 "Helper documents", W7 D9).
const noteHelper = "Hilfsdokument (in einem Popup geöffnet): Auch diese Datei braucht ein lang-Attribut."

// popupAttrs and popupClasses mark a link that opens its target in a lightbox or modal instead of navigating.
var (
	popupAttrs   = []string{"data-lightbox", "data-fancybox", "data-featherlight", "data-lity", "data-glightbox", "data-modal"}
	popupClasses = []string{"lightbox", "fancybox", "colorbox", "magnific", "glightbox", "popup", "modal", "lity", "venobox"}
)

// helperDocuments returns the pages (by pageKey) that the crawled pages reference only from a popup link or as an
// <iframe> source, never from a plain link.
func helperDocuments(pages []rules.Page) map[string]bool {
	popup, plain := map[string]bool{}, map[string]bool{}
	for _, p := range pages {
		base, err := url.Parse(p.URL)
		if err != nil {
			continue
		}
		domutil.Walk(domutil.Parse(p.HTML), func(n *html.Node) bool {
			var ref string
			isPopup := false
			switch {
			case domutil.IsElement(n, "iframe"):
				ref, _ = domutil.Attr(n, "src")
				isPopup = true
			case domutil.IsElement(n, "a"):
				ref, _ = domutil.Attr(n, "href")
				isPopup = popupLink(n)
			default:
				return true
			}
			u, err := base.Parse(strings.TrimSpace(ref))
			if ref == "" || err != nil {
				return true
			}
			if k := pageKey(u.String()); isPopup {
				popup[k] = true
			} else {
				plain[k] = true
			}
			return true
		})
	}
	for k := range plain {
		delete(popup, k)
	}
	return popup
}

func popupLink(n *html.Node) bool {
	for _, a := range popupAttrs {
		if _, ok := domutil.Attr(n, a); ok {
			return true
		}
	}
	if t, _ := domutil.Attr(n, "data-toggle"); t == "lightbox" || t == "modal" {
		return true
	}
	rel, _ := domutil.Attr(n, "rel")
	cls, _ := domutil.Attr(n, "class")
	s := strings.ToLower(rel + " " + cls)
	for _, c := range popupClasses {
		if strings.Contains(s, c) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(rel), "prettyphoto")
}

// pageKey normalises a URL for matching: no fragment, no trailing slash.
func pageKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	return strings.TrimSuffix(u.String(), "/")
}
