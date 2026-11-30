// Package e2e crawls the test shops (testshops/site) end to end and compares the rule results with each
// shop's expected.json. Spec: specs/09-testing.md (T-3). Needs a Chromium-family browser; skipped otherwise.
package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/fetch"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/a1"
	"compliancechecker/internal/rules/a2"
	"compliancechecker/internal/rules/a3"
	"compliancechecker/internal/rules/a4"
	"compliancechecker/internal/rules/a5"
	"compliancechecker/internal/rules/a6"
	"compliancechecker/internal/rules/a7"
	"compliancechecker/internal/rules/i1"
	"compliancechecker/internal/rules/r1"
	"compliancechecker/internal/rules/r2"
	"compliancechecker/internal/rules/r5"
	"compliancechecker/internal/scoring"
	"compliancechecker/internal/shopsys"
)

const siteDir = "../../../testshops/site"

type expectation struct {
	Shop          string            `json:"shop"`
	StartPath     string            `json:"startPath"`
	Expected      map[string]string `json:"expected"`
	ExpectedScore int               `json:"expectedScore"`
	Pages         []string          `json:"pages"`
	Planted       []planted         `json:"planted"`
	// KnownGaps names checks ("pages" or a rule ID) where today's scanner is known to differ from the
	// correct result in Expected; such a mismatch is logged, not failed (T-3a).
	KnownGaps map[string]string `json:"knownGaps"`
}

// ruleGap reports whether a known gap names a rule (not only "pages"), so the score may differ (T-3a).
func (e expectation) ruleGap() bool {
	for k := range e.KnownGaps {
		if k != "pages" {
			return true
		}
	}
	return false
}

// mismatch fails the test, or only logs it when the shop lists the check as a known gap. Spec: T-3a.
func (e expectation) mismatch(t *testing.T, key, format string, args ...any) {
	t.Helper()
	if gap, ok := e.KnownGaps[key]; ok {
		t.Logf("known gap %s: "+format+" (%s)", append([]any{key}, append(args, gap)...)...)
		return
	}
	t.Errorf(format, args...)
}

// planted is one defect built into a test shop on purpose.
type planted struct {
	Page string `json:"page"`
	Rule string `json:"rule"`
}

// allowLoopback lets the crawler reach the local test server; everything else stays blocked.
func allowLoopback(_ context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" {
		return errors.New("blocked in test")
	}
	return nil
}

// Spec: T-3 — every test shop gives the expected rule states and score, and the crawler finds all its pages.
func TestShops(t *testing.T) {
	if _, err := crawler.FindBrowser(""); err != nil {
		t.Skip("no browser installed")
	}
	if _, err := os.Stat(siteDir); err != nil {
		t.Skip("testshops/site not generated")
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(siteDir)))
	defer srv.Close()

	ruleList := []rules.Rule{a1.New(), a2.New(), a3.New(), a4.New(), a5.New(), a6.New(), a7.New(), r1.New(), r2.New(), r5.New(), i1.New()}
	dirs, _ := filepath.Glob(filepath.Join(siteDir, "*", "expected.json"))
	if len(dirs) == 0 {
		t.Fatal("no shops found")
	}
	for _, expPath := range dirs {
		raw, err := os.ReadFile(expPath)
		if err != nil {
			t.Fatal(err)
		}
		var exp expectation
		if err := json.Unmarshal(raw, &exp); err != nil {
			t.Fatal(err)
		}
		t.Run(exp.Shop, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			c := &crawler.Crawler{Validate: allowLoopback}
			opt := crawler.DefaultOptions()
			opt.MinInterval = 50 * time.Millisecond
			res, err := c.Crawl(ctx, srv.URL+"/"+exp.StartPath, opt, httpGetter{}, nil)
			if err != nil {
				t.Fatalf("crawl: %v", err)
			}

			// all pages of the shop are found, and nothing outside it
			var got []string
			for _, p := range res.Pages {
				u, _ := url.Parse(p.URL)
				rel, _ := filepath.Rel("/"+exp.StartPath, u.Path)
				if rel == "." {
					rel = "index.html"
				}
				got = append(got, filepath.ToSlash(rel))
			}
			sort.Strings(got)
			want := append([]string(nil), exp.Pages...)
			sort.Strings(want)
			if !equalStrings(got, want) {
				exp.mismatch(t, "pages", "pages crawled = %v, want %v", got, want)
			} else if _, ok := exp.KnownGaps["pages"]; ok {
				t.Logf("known gap pages no longer occurs: remove it from %s", expPath)
			}

			var outcomes []scoring.Outcome
			for _, r := range ruleList {
				m := r.Meta()
				site := shopsys.Detect(res.Pages) // as the worker does (C-6d, I1)
				site.Files = res.Files
				result, err := r.Check(ctx, rules.Input{Pages: res.Pages, Site: &site})
				if err != nil {
					t.Fatal(err)
				}
				if want := exp.Expected[m.ID]; string(result.State) != want {
					exp.mismatch(t, m.ID, "%s: state = %s, want %s; findings: %+v", m.ID, result.State, want, result.Findings)
				} else if _, ok := exp.KnownGaps[m.ID]; ok {
					t.Logf("known gap %s no longer occurs: remove it from %s", m.ID, expPath)
				}
				outcomes = append(outcomes, scoring.Outcome{Severity: m.Severity, State: result.State})
			}
			if score, _ := scoring.Score(outcomes); score != exp.ExpectedScore {
				if exp.ruleGap() { // T-3a: only a known rule gap may move the score; a page-count gap never does
					t.Logf("score = %d, want %d (shop has known rule gaps)", score, exp.ExpectedScore)
				} else {
					t.Errorf("score = %d, want %d", score, exp.ExpectedScore)
				}
			}
		})
	}
}

// Spec: A5-5, A5-6, T-3 — sample mode probes the start page and one page per type (max 5);
// mode "alle Seiten" probes every crawled page.
func TestShopKeyboardModes(t *testing.T) {
	if _, err := crawler.FindBrowser(""); err != nil {
		t.Skip("no browser installed")
	}
	if _, err := os.Stat(siteDir); err != nil {
		t.Skip("testshops/site not generated")
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(siteDir)))
	defer srv.Close()
	for _, all := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		c := &crawler.Crawler{Validate: allowLoopback}
		opt := crawler.DefaultOptions()
		opt.MinInterval = 50 * time.Millisecond
		opt.Keyboard = crawler.KeyboardOptions{AllPages: all}
		res, err := c.Crawl(ctx, srv.URL+"/radwerk/", opt, nil, nil)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		types := map[string]int{}
		probed := 0
		for _, p := range res.Pages {
			if p.Keyboard != nil {
				probed++
				types[p.Keyboard.PageType]++
			}
		}
		if all {
			if probed != len(res.Pages) {
				t.Errorf("all pages: probed %d of %d", probed, len(res.Pages))
			}
			continue
		}
		if probed > crawler.MaxKeyboardSample {
			t.Errorf("sample: probed %d pages", probed)
		}
		for _, typ := range []string{"start", "category", "product", "cart", "checkout"} {
			if types[typ] != 1 {
				t.Errorf("sample: %d pages of type %q, want 1 (%v)", types[typ], typ, types)
			}
		}
	}
}

// equalStrings reports whether two sorted lists are equal (duplicates count).
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// httpGetter fetches robots.txt and the other site files from the local test server (crawler.Getter, no SSRF
// filter: the test only talks to its own httptest server).
type httpGetter struct{}

func (httpGetter) Get(ctx context.Context, raw string) (fetch.Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return fetch.Page{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fetch.Page{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return fetch.Page{FinalURL: raw, Status: resp.StatusCode, Body: body}, err
}
