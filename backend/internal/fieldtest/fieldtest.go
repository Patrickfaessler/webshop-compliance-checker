// Package fieldtest scans a private list of real shops and evaluates the manual review (specs/09-testing.md T-4).
// Shop names and results stay in the git-ignored fieldtest/ folder; Markdown metrics are aggregates only (T-4a, T-4d).
package fieldtest

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/scan"
	"compliancechecker/internal/worker"
)

// Shop is one line of the shop list (T-4a): url,system,lang,added.
type Shop struct {
	URL    string `json:"url"`
	System string `json:"system"`
	Lang   string `json:"lang"`
	Added  string `json:"added"`
}

// ParseList reads the CSV shop list. The header line and lines starting with # are skipped; url is required and
// must be http(s), the other columns are optional.
func ParseList(r io.Reader) ([]Shop, error) {
	cr := csv.NewReader(r)
	cr.Comment = '#'
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	var out []Shop
	seen := map[string]bool{}
	for line := 1; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if len(rec) == 0 || strings.TrimSpace(rec[0]) == "" || strings.EqualFold(strings.TrimSpace(rec[0]), "url") {
			continue
		}
		col := func(i int) string {
			if i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		u, err := url.Parse(col(0))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("shop list line %d: %q is not an http(s) URL", line, col(0))
		}
		s := Shop{URL: u.String(), System: col(1), Lang: col(2), Added: col(3)}
		if seen[Slug(s.URL)] {
			return nil, fmt.Errorf("shop list line %d: %s is listed twice", line, s.URL)
		}
		seen[Slug(s.URL)] = true
		out = append(out, s)
	}
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug is the file name of a shop's results: host and path, lowercase, other characters as "-".
func Slug(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "invalid"
	}
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(strings.TrimPrefix(u.Hostname(), "www.")+u.Path), "-"), "-")
	if s == "" {
		return "invalid"
	}
	return s
}

// RuleOutcome is one rule result of a scan.
type RuleOutcome struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	DecidedBy string `json:"decidedBy,omitempty"`
}

// FindingRef is one finding, enough to find it on the page during the review.
type FindingRef struct {
	ID       string `json:"id"`
	Rule     string `json:"rule"`
	Sub      string `json:"sub,omitempty"`
	URL      string `json:"url"`
	Selector string `json:"selector,omitempty"`
	Snippet  string `json:"snippet,omitempty"`
}

// Result is what the runner writes per shop and day (T-4b, T-4d).
type Result struct {
	Format       string    `json:"format"` // "fieldtest-result"
	Version      int       `json:"version"`
	Shop         Shop      `json:"shop"`
	Date         string    `json:"date"` // YYYY-MM-DD
	StartedAt    time.Time `json:"startedAt"`
	RuntimeSec   float64   `json:"runtimeSec"`
	Status       string    `json:"status"`
	ErrorDe      string    `json:"errorDe,omitempty"`
	Crashed      bool      `json:"crashed"`
	Panic        string    `json:"panic,omitempty"`
	PagesScanned int       `json:"pagesScanned"`
	// C-5 "measure first": A5 keyboard probe time per probed page, in crawl order
	ProbeSec []float64 `json:"probeSec"`
	// C-7a: crawl phases per crawled page, in crawl order
	Phases         []Phases      `json:"phases"`
	DetectedSystem string        `json:"detectedSystem,omitempty"`
	IsShop         bool          `json:"isShop"`
	NotesDe        []string      `json:"notesDe,omitempty"`
	Rules          []RuleOutcome `json:"rules"`
	Findings       []FindingRef  `json:"findings"`
}

// Scan runs one shop through the normal pipeline (worker.Runner with its store) and never panics: a crash is
// recorded in the result (T-4d). validate is the SSRF check of the start URL (C-SSRF).
func Scan(ctx context.Context, r *worker.Runner, shop Shop, validate func(context.Context, string) error,
	now func() time.Time) (res Result, sc scan.Scan) {
	start := now()
	res = Result{Format: "fieldtest-result", Version: 1, Shop: shop, Date: start.Format("2006-01-02"), StartedAt: start,
		Rules: []RuleOutcome{}, Findings: []FindingRef{}, ProbeSec: []float64{}, Phases: []Phases{}}
	defer func() { res.RuntimeSec = now().Sub(start).Seconds() }()

	if err := validate(ctx, shop.URL); err != nil {
		res.Status, res.ErrorDe = string(scan.Failed), "Adresse nicht erlaubt: "+err.Error()
		return res, sc
	}
	id, err := scan.NewID()
	if err != nil {
		res.Status, res.ErrorDe = string(scan.Failed), err.Error()
		return res, sc
	}
	u, _ := url.Parse(shop.URL)
	if err := r.Store.Create(scan.Scan{ID: id, Host: u.Hostname(), TargetKey: shop.URL, StartURL: shop.URL,
		Areas: []string{"accessibility", "legal"}, Status: scan.Queued, CreatedAt: start,
		ExpiresAt: start.Add(scan.Retention), KeyboardMaxPresses: 200}); err != nil {
		res.Status, res.ErrorDe = string(scan.Failed), err.Error()
		return res, sc
	}
	func() {
		defer func() {
			if p := recover(); p != nil {
				res.Crashed, res.Panic = true, fmt.Sprint(p)
			}
		}()
		rr := *r // observe the crawled pages without changing the shared runner
		rr.Source = pageTimer{src: r.Source, res: &res}
		rr.Run(ctx, worker.Job{ScanID: id})
	}()
	sc, _ = r.Store.Get(id)
	fill(&res, sc)
	return res, sc
}

func fill(res *Result, sc scan.Scan) {
	res.Status, res.ErrorDe = string(sc.Status), sc.ErrorDe
	if res.Crashed {
		res.Status = string(scan.Failed)
	}
	res.PagesScanned = sc.PagesDone
	res.DetectedSystem, res.IsShop, res.NotesDe = sc.ShopSystem, sc.IsShop, sc.NotesDe
	for _, rr := range sc.RuleResults {
		res.Rules = append(res.Rules, RuleOutcome{ID: rr.RuleID, State: string(rr.State), DecidedBy: string(rr.DecidedBy)})
	}
	for _, f := range sc.Findings {
		res.Findings = append(res.Findings, FindingRef{ID: f.ID, Rule: f.RuleID, Sub: f.Sub, URL: f.URL,
			Selector: f.Selector, Snippet: f.Snippet})
	}
}

// Phases are the crawl phases of one page in seconds (C-7a).
type Phases struct {
	Load   float64 `json:"load"`
	Settle float64 `json:"settle"`
	DOM    float64 `json:"dom"`
	Axe    float64 `json:"axe"`
	Probe  float64 `json:"probe"`
}

// pageTimer records the keyboard probe time (C-5) and the phase timing (C-7a) of every crawled page.
type pageTimer struct {
	src worker.PageSource
	res *Result
}

func (p pageTimer) Pages(ctx context.Context, startURL string, kb crawler.KeyboardOptions, progress func(int, int)) (worker.Crawled, error) {
	c, err := p.src.Pages(ctx, startURL, kb, progress)
	for _, pg := range c.Pages {
		if pg.Keyboard != nil {
			p.res.ProbeSec = append(p.res.ProbeSec, pg.Keyboard.Duration.Seconds())
		}
		t := pg.Timing
		p.res.Phases = append(p.res.Phases, Phases{Load: t.Load.Seconds(), Settle: t.Settle.Seconds(), DOM: t.DOM.Seconds(),
			Axe: t.Axe.Seconds(), Probe: t.Probe.Seconds()})
	}
	return c, err
}
