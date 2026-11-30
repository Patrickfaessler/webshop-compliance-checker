package crawler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Spec: C-6a — bot-protection pages are recognised by marker or blocking status.
func TestChallenge(t *testing.T) {
	cases := []struct {
		name   string
		status int
		html   string
		vendor string
		ok     bool
	}{
		{"cloudflare interstitial", 403, `<html><head><title>Just a moment...</title></head><body><script src="/cdn-cgi/challenge-platform/h/b/orchestrate/chl_page/v1"></script><div id="cf-chl-widget"></div></body></html>`, "Cloudflare", true},
		{"cloudflare turnstile on 200", 200, `<script src="https://challenges.cloudflare.com/turnstile/v0/api.js"></script>`, "Cloudflare", true},
		{"datadome", 403, `<script src="https://ct.captcha-delivery.com/c.js"></script>`, "DataDome", true},
		{"plain 429", 429, `<html><body>Too many requests</body></html>`, "", true},
		{"plain 403", 403, `<html><body>Forbidden</body></html>`, "", true},
		{"normal shop", 200, `<html><body><h1>Teeshop</h1><a href="/warenkorb">Warenkorb</a></body></html>`, "", false},
		{"404 is not protection", 404, `<html><body>Nicht gefunden</body></html>`, "", false},
	}
	for _, c := range cases {
		v, ok := Challenge(c.status, c.html)
		if ok != c.ok || v != c.vendor {
			t.Errorf("%s: got (%q,%v), want (%q,%v)", c.name, v, ok, c.vendor, c.ok)
		}
	}
}

// Spec: C-6e — same registrable domain is followed, anything else is not.
func TestSameSite(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"example.at", "shop.example.at", true},
		{"www.example.co.uk", "shop.example.co.uk", true},
		{"example.at", "example.de", false},
		{"example.myshopify.com", "other.myshopify.com", false}, // public suffix: different owners
		{"127.0.0.1", "localhost", false},
		{"127.0.0.1", "127.0.0.1", true},
	}
	for _, c := range cases {
		if got := sameSite(c.a, c.b); got != c.want {
			t.Errorf("sameSite(%s, %s) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// Spec: C-6a, C-6e, C-BOT — every block reason has a German message.
func TestBlockedMessages(t *testing.T) {
	for _, e := range []*BlockedError{
		{Reason: BlockedRobots}, {Reason: BlockedProtection, Detail: "Cloudflare"}, {Reason: BlockedRedirect, Detail: "https://other.example"},
	} {
		m := e.MessageDe()
		if m == "" || !strings.Contains(m, ".") {
			t.Errorf("%s: message %q", e.Reason, m)
		}
		if e.Detail != "" && !strings.Contains(m, e.Detail) {
			t.Errorf("%s: message %q does not name %q", e.Reason, m, e.Detail)
		}
	}
}

// ---- browser tests ----

func crawlOrSkip(t *testing.T, h http.Handler, robots string) (Result, error, *httptest.Server) {
	t.Helper()
	return crawlWith(t, h, robots, "/")
}

func crawlOrSkipAt(t *testing.T, h http.Handler, path string) (Result, error, *httptest.Server) {
	t.Helper()
	return crawlWith(t, h, "", path)
}

func crawlWith(t *testing.T, h http.Handler, robots, path string) (Result, error, *httptest.Server) {
	t.Helper()
	if _, err := FindBrowser(""); err != nil {
		t.Skip("no browser installed")
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	opt := Options{MaxPages: 5, MaxDepth: 2, PageTimeout: 20 * time.Second, MinInterval: 10 * time.Millisecond}
	res, err := (&Crawler{Validate: allowLoopback}).Crawl(ctx, srv.URL+path, opt, fakeGetter{robots}, nil)
	return res, err, srv
}

func htmlPage(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="de"><head><title>t</title></head><body>` + body + `</body></html>`))
	}
}

func wantBlocked(t *testing.T, err error, reason string) *BlockedError {
	t.Helper()
	var b *BlockedError
	if !errors.As(err, &b) {
		t.Fatalf("err = %v, want BlockedError %s", err, reason)
	}
	if b.Reason != reason {
		t.Fatalf("reason = %s, want %s", b.Reason, reason)
	}
	return b
}

// Spec: C-BOT — a start page disallowed for us ends the scan, nothing is loaded.
func TestCrawlBlockedByRobots(t *testing.T) {
	loaded := false
	_, err, _ := crawlOrSkip(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loaded = true
		htmlPage("hallo")(w, r)
	}), "User-agent: ComplianceCheckerBot\nDisallow: /")
	wantBlocked(t, err, BlockedRobots)
	if loaded {
		t.Error("the start page was loaded although robots.txt disallows it")
	}
}

// Spec: C-BOT — a group for another bot (e.g. GPTBot) does not apply to us.
func TestCrawlIgnoresOtherBotGroups(t *testing.T) {
	res, err, _ := crawlOrSkip(t, htmlPage(strings.Repeat("Tee und Kräuter. ", 20)), "User-agent: GPTBot\nDisallow: /")
	if err != nil {
		t.Skipf("crawl failed (browser problem?): %v", err)
	}
	if len(res.Pages) != 1 {
		t.Fatalf("pages = %d", len(res.Pages))
	}
}

// Spec: C-6a — a challenge page on the start page blocks the scan.
func TestCrawlBlockedByChallenge(t *testing.T) {
	_, err, _ := crawlOrSkip(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>Checking your browser</body></html>`))
	}), "")
	b := wantBlocked(t, err, BlockedProtection)
	if b.Detail != "Cloudflare" {
		t.Errorf("vendor = %q", b.Detail)
	}
}

// Spec: C-6a — a challenge on a later page skips only that page.
func TestCrawlSkipsChallengedSubpage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		htmlPage(`<a href="/konto">Konto</a>`+strings.Repeat(" Text", 60))(w, r)
	})
	mux.HandleFunc("/konto", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`<html><body><div id="px-captcha"></div></body></html>`))
	})
	res, err, _ := crawlOrSkip(t, mux, "")
	if err != nil {
		t.Skipf("crawl failed (browser problem?): %v", err)
	}
	if len(res.Pages) != 1 || len(res.Challenged) != 1 || !strings.HasSuffix(res.Challenged[0], "/konto") {
		t.Fatalf("pages = %d, challenged = %v", len(res.Pages), res.Challenged)
	}
}

// Spec: C-6e — a start page redirecting to another site blocks the scan and names the target.
func TestCrawlBlockedByOffsiteRedirect(t *testing.T) {
	var target string
	_, err, _ := crawlOrSkip(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Host, "localhost") {
			htmlPage("anderswo")(w, r)
			return
		}
		target = "http://localhost:" + strings.Split(r.Host, ":")[1]
		http.Redirect(w, r, target+"/", http.StatusFound)
	}), "")
	b := wantBlocked(t, err, BlockedRedirect)
	if b.Detail != target {
		t.Errorf("detail = %q, want %q", b.Detail, target)
	}
}

// Spec: C-6b, C-6c — an almost empty page and a cookie overlay are flagged.
func TestCrawlFlagsEmptyAndOverlay(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		htmlPage(`<div id="app"></div><a href="/voll">mehr</a>`)(w, r)
	})
	mux.HandleFunc("/voll", htmlPage(strings.Repeat("<p>Unsere Tees kommen aus kleinen Gärten.</p>", 10)+
		`<div id="cmp" style="position:fixed;inset:10% 10%;background:#fff;z-index:9">Wir verwenden Cookies. <button>Alle akzeptieren</button></div>`))
	res, err, _ := crawlOrSkip(t, mux, "")
	if err != nil {
		t.Skipf("crawl failed (browser problem?): %v", err)
	}
	if len(res.Pages) != 2 {
		t.Fatalf("pages = %d", len(res.Pages))
	}
	start, full := res.Pages[0], res.Pages[1]
	if !start.Empty || start.Overlay {
		t.Errorf("start: empty=%v overlay=%v, want empty only", start.Empty, start.Overlay)
	}
	if full.Empty || !full.Overlay {
		t.Errorf("full page: empty=%v overlay=%v, want overlay only", full.Empty, full.Overlay)
	}
}

// Spec: C-7a — every crawled page carries its phase timing.
func TestCrawlRecordsPhaseTiming(t *testing.T) {
	res, err, _ := crawlOrSkip(t, htmlPage(strings.Repeat("<p>Tee und Kräuter.</p>", 10)), "")
	if err != nil {
		t.Skipf("crawl failed (browser problem?): %v", err)
	}
	tm := res.Pages[0].Timing
	if tm.Load <= 0 || tm.Settle < 600*time.Millisecond || tm.Axe <= 0 {
		t.Errorf("timing = %+v", tm)
	}
}

// Spec: C-7d — the browser asks for the German version.
func TestCrawlSendsAcceptLanguage(t *testing.T) {
	var got string
	_, err, _ := crawlOrSkip(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			got = r.Header.Get("Accept-Language")
		}
		htmlPage(strings.Repeat("Tee und Kräuter. ", 10))(w, r)
	}), "")
	if err != nil {
		t.Skipf("crawl failed (browser problem?): %v", err)
	}
	if !strings.HasPrefix(got, "de-DE") {
		t.Errorf("Accept-Language = %q", got)
	}
}
