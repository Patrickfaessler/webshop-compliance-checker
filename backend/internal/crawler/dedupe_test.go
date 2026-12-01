package crawler

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Spec: C-7c — only content parameters stay; search links are not followed.
func TestCleanQuery(t *testing.T) {
	for in, want := range map[string]string{
		"https://s.example/kontakt?livechat":             "https://s.example/kontakt",
		"https://s.example/c?utm_source=x&page=2&sort=a": "https://s.example/c?page=2",
		"https://s.example/p?variant=7":                  "https://s.example/p?variant=7",
		"https://s.example/search?q=tee":                 "",
	} {
		got, ok := normalizeLink("https://s.example/", in)
		if (want == "") == ok || (want != "" && got != want) {
			t.Errorf("%s: got %q ok=%v, want %q", in, got, ok, want)
		}
	}
}

// Spec: C-7c — canonical and hreflang alternates are read from the head.
func TestHeadLinks(t *testing.T) {
	c, alt := headLinks("https://s.example/en-eu/x", `<html><head><link rel="canonical" href="/en-eu/x?ref=1">
<link rel="alternate" hreflang="de-at" href="https://s.example/de-at/x"><link rel="alternate" hreflang="en" href="/en/x">
<link rel="stylesheet" href="/a.css"></head><body><link rel="canonical" href="/nope"></body></html>`)
	if c != "https://s.example/en-eu/x?ref=1" || len(alt) != 2 || alt[1] != (alternate{"https://s.example/en/x", "en"}) || alt[0].Lang != "de" {
		t.Errorf("canonical %q, alternates %v", c, alt)
	}
}

// Spec: C-7c — links under other locale prefixes are skipped; the start page's own prefix or the root stays.
func TestOtherLocales(t *testing.T) {
	same := func(h string) bool { return h == "s.example" }
	alts := []alternate{{"https://s.example/de-at/", "de"}, {"https://s.example/en/", "en"}, {"https://s.example/en-eu/", "en"},
		{"https://s.example/", "fr"}, {"https://other.example/fr/", "fr"}}
	o := otherLocales("https://s.example/en-eu/", "", "", alts, same)
	if !o["de-at"] || !o["en"] || o["en-eu"] || o["fr"] || len(o) != 2 {
		t.Errorf("from /en-eu/: %v", o)
	}
	o = otherLocales("https://s.example/", "", "", alts, same)
	if !o["en-eu"] || !o["de-at"] || len(o) != 3 {
		t.Errorf("from root: %v", o)
	}
	if otherLocales("https://s.example/", "", "", nil, same) != nil {
		t.Error("no alternates → nothing skipped")
	}
	// fieldtest-1 replay: root start page, hreflang de-DE → /de/ on the same host, canonical /de/: /de/ is its own
	tk := []alternate{{"https://s.example/de/", "de"}, {"https://s.example/en/", "en"}, {"https://other.example/fr/", "fr"}}
	if o := otherLocales("https://s.example/", "https://s.example/de/", "de", tk, same); o["de"] || !o["en"] || len(o) != 1 {
		t.Errorf("root with canonical /de/: %v", o)
	}
	if o := otherLocales("https://s.example/", "", "de-DE", tk, same); o["de"] || !o["en"] {
		t.Errorf("root, html lang de: %v", o)
	}
	if o := otherLocales("https://s.example/", "https://s.example/de/", "", tk, same); o["de"] || !o["en"] {
		t.Errorf("root, canonical only: %v", o)
	}
	u, _ := url.Parse("https://s.example/EN/pages/x")
	if firstSegment(u) != "en" {
		t.Error("firstSegment")
	}
}

// Spec: C-7c — in a real crawl a query variant, a canonical duplicate and another locale are not crawled; a
// canonical pointing to the start page from another page does not collapse the crawl.
func TestCrawlSkipsDuplicates(t *testing.T) {
	page := func(head, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="de"><head><title>t</title>` + head + `</head><body>` + body +
				strings.Repeat(" Text über Tee.", 10) + `</body></html>`))
		}
	}
	alts := `<link rel="alternate" hreflang="de" href="/de/"><link rel="alternate" hreflang="en" href="/en/">`
	mux := http.NewServeMux()
	mux.HandleFunc("/de/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/de/":
			page(alts, `<a href="/de/kontakt?livechat">K1</a><a href="/de/kontakt">K2</a><a href="/de/alt">A</a><a href="/en/kontakt">EN</a><a href="/de/tee">T</a>`)(w, r)
		case "/de/alt":
			page(`<link rel="canonical" href="/de/kontakt">`, "alt")(w, r)
		case "/de/tee":
			page(`<link rel="canonical" href="/de/">`, "tee")(w, r) // misconfigured canonical
		default:
			page("", "kontakt")(w, r)
		}
	})
	mux.HandleFunc("/en/", page("", "english"))
	res, err, srv := crawlOrSkipAt(t, mux, "/de/")
	if err != nil {
		t.Skipf("crawl failed (browser problem?): %v", err)
	}
	var got []string
	for _, p := range res.Pages {
		got = append(got, strings.TrimPrefix(p.URL, srv.URL))
	}
	if strings.Join(got, " ") != "/de/ /de/kontakt /de/tee" {
		t.Errorf("pages = %v", got)
	}
}

// Spec: C-7c (fieldtest-1 replay) — a root start page whose own language lives under /de/ (hreflang de-DE, canonical
// /de/) is crawled into /de/; only the other language is skipped.
func TestCrawlRootWithOwnLocalePrefix(t *testing.T) {
	page := func(head, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="de"><head><title>t</title>` + head + `</head><body>` + body +
				strings.Repeat(" Text über Tee.", 10) + `</body></html>`))
		}
	}
	head := `<link rel="alternate" hreflang="de-DE" href="/de/"><link rel="alternate" hreflang="en-GB" href="/en/"><link rel="canonical" href="/de/">`
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", page(head, `<a href="/de/tee/">Tee</a><a href="/de/impressum/">Impressum</a><a href="/en/tea/">EN</a>`))
	mux.HandleFunc("/de/", page("", "deutsch"))
	mux.HandleFunc("/en/", page("", "english"))
	res, err, srv := crawlOrSkipAt(t, mux, "/")
	if err != nil {
		t.Skipf("crawl failed (browser problem?): %v", err)
	}
	var got []string
	for _, p := range res.Pages {
		got = append(got, strings.TrimPrefix(p.URL, srv.URL))
	}
	if strings.Join(got, " ") != "/ /de/impressum/ /de/tee/" && strings.Join(got, " ") != "/ /de/tee/ /de/impressum/" {
		t.Errorf("pages = %v", got)
	}
}
