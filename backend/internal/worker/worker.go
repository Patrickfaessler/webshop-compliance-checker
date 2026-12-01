// Package worker runs scan jobs: collect pages, run rules, score, store.
// Interim in-process runner; it moves to cmd/worker with a PostgreSQL job queue later (specs/07-architecture.md).
package worker

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"compliancechecker/internal/assistant"
	"compliancechecker/internal/crawler"
	"compliancechecker/internal/fixes"
	"compliancechecker/internal/llm"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/i1"
	"compliancechecker/internal/scan"
	"compliancechecker/internal/scoring"
	"compliancechecker/internal/shopsys"
)

// PageSource delivers the pages of a scan. Implementations: CrawlSource (browser, up to 50 pages)
// and FetchSource (start page only, no browser). Tests use a fake.
type PageSource interface {
	// Pages returns the pages found; Incomplete is true if the time limit stopped the crawl.
	// progress may be nil. kb selects the A5 keyboard probe mode and Tab limit.
	// A *crawler.BlockedError means the site cannot be scanned (C-6a, C-6e, C-BOT).
	Pages(ctx context.Context, startURL string, kb crawler.KeyboardOptions, progress func(done, total int)) (Crawled, error)
}

// Crawled is what a PageSource delivers.
type Crawled struct {
	Pages      []rules.Page
	Incomplete bool
	Challenged int    // pages skipped because they returned a bot-protection page (C-6a)
	Host       string // host scanned after a same-site redirect of the start page (C-6e); "" = start host
	Files      rules.SiteFiles
	Skipped    []string // URLs not loaded because robots.txt disallows them (C-1)
}

// Job identifies a scan to run and the rate-limit key to release afterwards.
type Job struct {
	ScanID    string
	ClientKey string
}

// Annotator takes screenshots of the pages with findings and locates each finding on them, after the rules ran
// (specs/11-report.md RP-1). It returns the shots and the findings with Position/Box set. Errors are not fatal.
type Annotator interface {
	Annotate(ctx context.Context, findings []scan.Finding, pageOrder []string) ([]scan.Shot, []scan.Finding)
}

type Runner struct {
	Store     scan.Store
	Source    PageSource
	Annotator Annotator // nil = no screenshots (no browser)
	Rules     []rules.Rule
	Release   func(clientKey string) // may be nil
	Now       func() time.Time
	Timeout   time.Duration // total scan time, C-1 (5 min)
	// TimeoutAllPages is the total scan time in A5 mode "alle Seiten" (C-1: 10 min); 0 = Timeout.
	TimeoutAllPages time.Duration
	// AI assistant (specs/13-ai-assistant.md): nil LLM = off (AI-4b). Images come from Cropper (AI-5c), nil = no
	// pictures, so AI-A2 is not checked. After the rules the crops get AICropTimeout (0 = 20 s), then the model
	// calls get AITimeout (0 = 60 s) of their own (AI-4c).
	LLM           llm.Client
	AIBudget      assistant.Budget
	Cropper       Cropper
	AICropTimeout time.Duration
	AITimeout     time.Duration
}

// Cropper renders the pages in order and returns JPEG pictures of the targets, keyed by CropKey(page, selector),
// long side at most assistant.MaxImageSide (AI-5c: re-encoded screenshot crops, no original image bytes). A target
// whose element does not match its snippet (RP-3a) gets no picture.
type Cropper interface {
	Crops(ctx context.Context, pages []string, targets map[string][]crawler.Target) map[string][]byte
}

// CropKey is the key of one picture returned by a Cropper.
func CropKey(pageURL, selector string) string { return pageURL + "\x00" + selector }

// Loop processes jobs until ctx is cancelled or jobs is closed.
func (r *Runner) Loop(ctx context.Context, jobs <-chan Job) {
	for {
		select {
		case <-ctx.Done():
			return
		case j, ok := <-jobs:
			if !ok {
				return
			}
			r.Run(ctx, j)
		}
	}
}

// Run executes one scan.
func (r *Runner) Run(ctx context.Context, job Job) {
	if r.Release != nil {
		defer r.Release(job.ClientKey)
	}
	now := r.Now
	if now == nil {
		now = time.Now
	}
	s, ok := r.Store.Get(job.ScanID)
	if !ok {
		return
	}
	timeout := r.Timeout
	if s.KeyboardAllPages && r.TimeoutAllPages > 0 {
		timeout = r.TimeoutAllPages // C-1
	}
	base := ctx // the AI assistant gets its own time after the rules (AI-4c)
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	r.Store.Update(job.ScanID, func(s *scan.Scan) { s.Status = scan.Running })

	progress := func(done, total int) {
		r.Store.Update(job.ScanID, func(s *scan.Scan) { s.PagesDone, s.PagesTotal = done, total })
	}
	kb := crawler.KeyboardOptions{AllPages: s.KeyboardAllPages, MaxPresses: s.KeyboardMaxPresses}
	got, err := r.Source.Pages(ctx, s.StartURL, kb, progress)
	var blocked *crawler.BlockedError
	if errors.As(err, &blocked) {
		r.Store.Update(job.ScanID, func(s *scan.Scan) { // C-6a, C-6e, C-BOT: no rule results, never a guess
			s.Status, s.ErrorDe, s.FinishedAt = scan.Blocked, blocked.MessageDe(), now()
		})
		return
	}
	pages, incomplete := got.Pages, got.Incomplete
	if err != nil || len(pages) == 0 {
		r.fail(job.ScanID, now(), "Die Startseite konnte nicht geladen werden.")
		return
	}

	site := shopsys.Detect(pages) // C-6d, C-6f
	site.Files = got.Files        // robots.txt, TDMRep, llms.txt (I1)
	in := rules.Input{Pages: pages, Site: &site}
	notes := siteNotes(got, site)
	var (
		results  []scan.RuleResult
		findings []scan.Finding
		outcomes []scoring.Outcome
	)
	for _, rule := range r.Rules {
		m := rule.Meta()
		if !slices.Contains(s.Areas, m.Area) {
			continue
		}
		var res rules.Result
		if m.Area == "legal" && pages[0].Empty {
			// C-6c: the start page did not render; its links and texts are missing, so no legal verdict
			res = rules.Result{State: rules.NotAssessable, DecidedBy: rules.DecidedStructural, NoteDe: noteEmptyStart}
		} else if res, err = rule.Check(ctx, in); err != nil {
			res = rules.Result{State: rules.NotAssessable}
		}
		affected := map[string]struct{}{}
		for i, f := range res.Findings {
			affected[f.PageURL] = struct{}{}
			if f.Fix != nil { // FX-3
				if w := fixes.WhereDe(m.ID, f.Sub, site.System); w != "" {
					c := *f.Fix
					c.WhereDe = w
					f.Fix = &c
				}
			}
			findings = append(findings, scan.Finding{
				ID:            fmt.Sprintf("%s-%s-%d", job.ScanID, m.ID, i+1),
				RuleID:        m.ID,
				Severity:      m.Severity,
				URL:           f.PageURL,
				Selector:      f.Selector,
				Snippet:       f.Snippet,
				Evidence:      f.Evidence,
				Sub:           f.Sub,
				SummaryDe:     m.SummaryDe,
				Fix:           f.Fix,
				ExplanationDe: m.ExplanationDe,
			})
		}
		results = append(results, scan.RuleResult{
			RuleID: m.ID, State: res.State, DecidedBy: res.DecidedBy, PagesAffected: len(affected), NoteDe: res.NoteDe, Info: res.Info,
		})
		outcomes = append(outcomes, scoring.Outcome{Severity: m.Severity, State: res.State})
	}

	order := make([]string, len(pages))
	for i, p := range pages {
		order[i] = p.URL
	}
	scan.AssignGroups(findings, order) // RP-14
	var shots []scan.Shot
	if r.Annotator != nil && len(findings) > 0 && ctx.Err() == nil {
		shots, findings = r.Annotator.Annotate(ctx, findings, order)
	}

	var probed []string // A5: pages with a keyboard result
	for _, p := range pages {
		if p.Keyboard != nil {
			probed = append(probed, p.URL)
		}
	}

	withAI := s.AIAssistant && r.LLM != nil

	score, scoreOK := scoring.Score(outcomes)
	r.Store.Update(job.ScanID, func(s *scan.Scan) {
		s.RuleResults, s.Findings, s.Shots, s.KeyboardPages = results, findings, shots, probed
		s.ShopSystem, s.IsShop, s.NotesDe = site.System, site.IsShop, notes
		if withAI { // AI-4c: the result is stored first, the hints follow
			s.AI = &assistant.Report{Status: assistant.StatusRunning, NoteDe: assistant.NoteRunning}
		}
		if got.Host != "" {
			s.ScannedHost = got.Host
		}
		s.PagesDone = len(pages)
		if s.PagesTotal < len(pages) {
			s.PagesTotal = len(pages)
		}
		s.Score = nil
		if scoreOK {
			s.Score = &score
		}
		s.Status = scan.Done
		if incomplete {
			s.Status = scan.Incomplete
		}
		s.FinishedAt = now()
	})

	if withAI {
		ai := r.runAssistant(base, in, s.Areas)
		r.Store.Update(job.ScanID, func(s *scan.Scan) { s.AI = ai })
	}
}

// MaxCropPages limits the pages rendered again for AI-A2 pictures.
const MaxCropPages = 5

// runAssistant runs the AI assistant after the result is stored. It reads the pages only; rule results, findings
// and score are already computed and are not passed in (AI-3a).
func (r *Runner) runAssistant(base context.Context, in rules.Input, areas []string) *assistant.Report {
	res, _ := i1.New().Check(base, in) // AI-4e, also when the legal area was not selected
	opt := assistant.Options{Budget: r.AIBudget, Areas: areas}
	switch i1.Reservation(res) {
	case i1.ReservationReserved:
		opt.Reserved = true
	case i1.ReservationUnknown:
		opt.ReservationUnknown = true
	}
	if r.Cropper != nil && !opt.Reserved && !opt.ReservationUnknown && slices.Contains(areas, "accessibility") {
		crops := r.crops(base, in)
		opt.Images = func(pageURL, selector string) []byte { return crops[CropKey(pageURL, selector)] }
	}

	t := r.AITimeout
	if t <= 0 {
		t = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(base, t)
	defer cancel()
	rep := assistant.Run(ctx, in, r.LLM, opt)
	return &rep
}

// crops cuts the AI-A2 pictures within their own budget (AI-4c), at most MaxCropPages pages.
func (r *Runner) crops(base context.Context, in rules.Input) map[string][]byte {
	t := r.AICropTimeout
	if t <= 0 {
		t = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(base, t)
	defer cancel()
	items, _ := assistant.Collect(in, nil)
	targets := map[string][]crawler.Target{}
	var order []string
	for _, it := range items {
		if it.Check != assistant.CheckA2 {
			continue
		}
		if _, ok := targets[it.PageURL]; !ok {
			if len(order) == MaxCropPages {
				continue
			}
			order = append(order, it.PageURL)
		}
		targets[it.PageURL] = append(targets[it.PageURL], crawler.Target{Selector: it.Selector, Snippet: it.Snippet,
			Match: map[string]string{"alt": it.RawAlt}}) // AI-5c
	}
	crops := r.Cropper.Crops(ctx, order, targets)
	if crops == nil {
		crops = map[string][]byte{}
	}
	return crops
}

func (r *Runner) fail(id string, at time.Time, msgDe string) {
	r.Store.Update(id, func(s *scan.Scan) {
		s.Status = scan.Failed
		s.ErrorDe = msgDe
		s.FinishedAt = at
	})
}

const noteNotEU = "Der Shop richtet sich nicht erkennbar an Kunden in der EU. Die Rechtsregeln folgen EU-Recht."

const noteEmptyStart = "Die Startseite war nach dem Laden fast leer (z. B. eine App, die ohne Interaktion nichts anzeigt). Rechtliche Angaben bitte manuell prüfen."

// siteNotes are the German hints about the crawl shown at the top of the report (C-6b, C-6c, C-6a, C-6d, C-6e, C-6g).
func siteNotes(got Crawled, site rules.Site) []string {
	var notes []string
	if got.Host != "" {
		notes = append(notes, "Die Startseite leitet auf "+got.Host+" weiter; geprüft wurde diese Adresse.")
	}
	if len(got.Pages) > 0 {
		if n := localeNote(got.Pages[0]); n != "" { // C-7d
			notes = append(notes, n)
		}
	}
	var overlay, empty int
	for _, p := range got.Pages {
		if p.Overlay {
			overlay++
		}
		if p.Empty {
			empty++
		}
	}
	if overlay > 0 {
		notes = append(notes, fmt.Sprintf("Ein Cookie-Banner überdeckte die Seite (%d %s). Elemente dahinter wurden nur geprüft, soweit sie im Seitencode erreichbar waren.", overlay, pagesDe(overlay)))
	}
	if empty > 0 {
		notes = append(notes, fmt.Sprintf("%d %s waren nach dem Laden fast leer; dort fehlen möglicherweise Befunde.", empty, pagesDe(empty)))
	}
	// W6: shops often forbid cart and checkout in robots.txt; then forms there (address, payment) went unchecked
	if slices.ContainsFunc(got.Skipped, crawler.IsCartOrCheckout) {
		notes = append(notes, "Warenkorb und Kasse wurden nicht geprüft: Die robots.txt des Shops verbietet Bots den Zugriff. Formulare dort (z. B. Adresse, Zahlung) bitte selbst prüfen.")
	}
	if got.Challenged > 0 {
		notes = append(notes, fmt.Sprintf("%d %s zeigten eine Bot-Schutz-Seite und wurden nicht geprüft.", got.Challenged, pagesDe(got.Challenged)))
	}
	if !shopsys.EUTargeted(got.Pages) { // C-6g (W7 D9): only a hint, ADR-2
		notes = append(notes, noteNotEU)
	}
	if !site.IsShop {
		notes = append(notes, "Auf den geprüften Seiten wurde kein Shop erkannt (kein Warenkorb, keine Produktdaten). Shop-Pflichten wurden daher nicht geprüft.")
	}
	return notes
}

func pagesDe(n int) string {
	if n == 1 {
		return "Seite"
	}
	return "Seiten"
}
