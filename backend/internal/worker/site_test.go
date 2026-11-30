package worker

import (
	"context"
	"strings"
	"testing"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/r1"
	"compliancechecker/internal/rules/r5"
	"compliancechecker/internal/scan"
)

// Spec: C-6a, C-BOT — a blocked site gives status blocked with the German reason and no results.
func TestRunBlocked(t *testing.T) {
	var released []string
	err := &crawler.BlockedError{Reason: crawler.BlockedProtection, Detail: "Cloudflare"}
	r, st := newRunner(fakeSource{err: err}, &released)
	seed(t, st, "accessibility")
	r.Run(context.Background(), Job{ScanID: "s1", ClientKey: "k"})
	s, _ := st.Get("s1")
	if s.Status != scan.Blocked || !strings.Contains(s.ErrorDe, "Cloudflare") || s.Score != nil || len(s.RuleResults) != 0 {
		t.Fatalf("scan = %+v", s)
	}
	if len(released) != 1 {
		t.Fatal("limiter slot not released")
	}
}

func legalRunner(src PageSource) (*Runner, *scan.MemoryStore) {
	var released []string
	r, st := newRunner(src, &released)
	r.Rules = []rules.Rule{r1.New(), r5.New()}
	return r, st
}

func stateOf(s scan.Scan, id string) scan.RuleResult {
	for _, rr := range s.RuleResults {
		if rr.RuleID == id {
			return rr
		}
	}
	return scan.RuleResult{}
}

// Spec: C-6d — without shop signals R5 is not_applicable and a note says so.
func TestRunNoShop(t *testing.T) {
	r, st := legalRunner(fakeSource{pages: []rules.Page{page(`<html lang="de"><body><h1>Verein Bergfreunde</h1><p>` +
		strings.Repeat("Wandern und mehr. ", 20) + `</p><footer><a href="/impressum">Impressum</a></footer></body></html>`)}})
	seed(t, st, "legal")
	r.Run(context.Background(), Job{ScanID: "s1"})
	s, _ := st.Get("s1")
	if got := stateOf(s, "R5"); got.State != rules.NotApplicable || !strings.Contains(got.NoteDe, "Kein Shop") {
		t.Fatalf("R5 = %+v", got)
	}
	if s.IsShop || !hasNote(s, "kein Shop erkannt") {
		t.Fatalf("isShop=%v notes=%v", s.IsShop, s.NotesDe)
	}
}

// Spec: C-6c — an empty start page makes the legal rules not_assessable instead of "fehlt".
func TestRunEmptyStartPage(t *testing.T) {
	p := page(`<html lang="de"><body><div id="app"></div></body></html>`)
	p.Empty = true
	r, st := legalRunner(fakeSource{pages: []rules.Page{p}})
	seed(t, st, "legal")
	r.Run(context.Background(), Job{ScanID: "s1"})
	s, _ := st.Get("s1")
	for _, id := range []string{"R1", "R5"} {
		if got := stateOf(s, id); got.State != rules.NotAssessable || !strings.Contains(got.NoteDe, "fast leer") {
			t.Errorf("%s = %+v", id, got)
		}
	}
	if len(s.Findings) != 0 {
		t.Errorf("findings on an empty page: %+v", s.Findings)
	}
}

// Spec: C-6b, C-6a, C-6e, C-6f — shop system, scanned host and notes reach the scan.
func TestRunSiteNotes(t *testing.T) {
	p := page(`<html lang="de"><body class="woocommerce"><a href="/warenkorb">Warenkorb</a></body></html>`)
	p.Overlay = true
	var released []string
	r, st := newRunner(fakeSource{pages: []rules.Page{p}, challenged: 2, host: "www.shop.example"}, &released)
	seed(t, st, "accessibility")
	r.Run(context.Background(), Job{ScanID: "s1"})
	s, _ := st.Get("s1")
	if s.ShopSystem != "WooCommerce" || !s.IsShop || s.ScannedHost != "www.shop.example" {
		t.Fatalf("site = %q %v %q", s.ShopSystem, s.IsShop, s.ScannedHost)
	}
	for _, want := range []string{"Cookie-Banner", "2 Seiten zeigten eine Bot-Schutz-Seite", "leitet auf www.shop.example"} {
		if !hasNote(s, want) {
			t.Errorf("note %q missing: %v", want, s.NotesDe)
		}
	}
	if hasNote(s, "kein Shop") {
		t.Error("shop detected, but the no-shop note is there")
	}
}

// Spec: C-1, W6 (fieldtest-1) — cart/checkout disallowed by robots.txt is named in the notes; other skipped pages not.
func TestRunRobotsCartNote(t *testing.T) {
	for _, c := range []struct {
		skipped []string
		want    bool
	}{
		{[]string{"https://shop.example/de/checkout/cart/"}, true},
		{[]string{"https://shop.example/panier"}, true},
		{[]string{"https://shop.example/mein-konto/"}, false},
		{nil, false},
	} {
		var released []string
		r, st := newRunner(fakeSource{pages: []rules.Page{page(`<html lang="de"><body><h1>Shop</h1></body></html>`)}, skipped: c.skipped}, &released)
		seed(t, st, "accessibility")
		r.Run(context.Background(), Job{ScanID: "s1"})
		s, _ := st.Get("s1")
		if got := hasNote(s, "Warenkorb und Kasse wurden nicht geprüft"); got != c.want {
			t.Errorf("%v: note = %v, want %v (%v)", c.skipped, got, c.want, s.NotesDe)
		}
	}
}

func hasNote(s scan.Scan, sub string) bool {
	for _, n := range s.NotesDe {
		if strings.Contains(n, sub) {
			return true
		}
	}
	return false
}

// Spec: C-6g (W7 D9) — a site with no EU language, currency or shipping gets a note; the rule states stay.
func TestRunNonEUNote(t *testing.T) {
	const note = "Der Shop richtet sich nicht erkennbar an Kunden in der EU. Die Rechtsregeln folgen EU-Recht."
	for _, c := range []struct {
		html string
		want bool
	}{
		{`<html lang="en-US"><body><h1>Shop</h1><p>Price $19.99</p></body></html>`, true},
		{`<html lang="de"><body><h1>Shop</h1><p>Preis 19,99 €</p></body></html>`, false},
	} {
		var released []string
		r, st := newRunner(fakeSource{pages: []rules.Page{page(c.html)}}, &released)
		seed(t, st, "accessibility")
		r.Run(context.Background(), Job{ScanID: "s1"})
		s, _ := st.Get("s1")
		if got := hasNote(s, note); got != c.want {
			t.Errorf("%s: note = %v, want %v (%v)", c.html, got, c.want, s.NotesDe)
		}
	}
}
