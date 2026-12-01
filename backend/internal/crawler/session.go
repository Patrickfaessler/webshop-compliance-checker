// Package crawler renders pages in headless Chromium (via chromedp, ADR-4), runs axe-core and
// collects links. Spec: specs/05-crawler.md.
package crawler

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"compliancechecker/internal/domutil"
	appfetch "compliancechecker/internal/fetch"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/ssrf"
)

// axe-core 4.10.2 (MPL-2.0), sha256 B511CD9DEC01C76F4B2AD1723B66B6DB37D4C2EB4ED199076E1829D9EE7B75E3.
//
//go:embed axe/axe.min.js
var axeSource string

// axeRules are the axe rule ids the rules A1-A3 and A7 use (plus none else, to keep runs fast).
var axeRules = []string{
	"color-contrast",
	"image-alt", "input-image-alt", "area-alt", "svg-img-alt",
	"label", "select-name", "aria-input-field-name",
	"link-name", "button-name", // A7
}

// ErrNoBrowser means no Chromium-family binary was found.
var ErrNoBrowser = errors.New("crawler: no Chromium/Edge/Chrome binary found (set CHROME_PATH)")

// Crawler opens browser sessions.
type Crawler struct {
	// ExecPath is the browser binary. Empty = CHROME_PATH or auto-detect.
	ExecPath string
	// NoSandbox disables the Chromium sandbox; needed inside some containers only.
	NoSandbox bool
	// Validate decides whether the browser may request a URL. Default: ssrf.Validate (C-SSRF).
	Validate func(ctx context.Context, rawURL string) error
}

func (c *Crawler) validate(ctx context.Context, rawURL string) error {
	if c.Validate != nil {
		return c.Validate(ctx, rawURL)
	}
	_, _, err := ssrf.Validate(ctx, rawURL, nil)
	return err
}

// FindBrowser returns a usable browser binary path.
func FindBrowser(preferred string) (string, error) {
	cands := []string{preferred, os.Getenv("CHROME_PATH")}
	cands = append(cands,
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		"/usr/bin/chromium", "/usr/bin/chromium-browser", "/usr/bin/google-chrome",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	)
	for _, p := range cands {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "msedge"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", ErrNoBrowser
}

// Session is one running browser. Close it when done.
type Session struct {
	c      *Crawler
	bctx   context.Context
	cancel context.CancelFunc
}

// Open starts the browser.
func (c *Crawler) Open(ctx context.Context) (*Session, error) {
	path, err := FindBrowser(c.ExecPath)
	if err != nil {
		return nil, err
	}
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts,
		chromedp.ExecPath(path),
		chromedp.UserAgent(appfetch.UserAgent),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("mute-audio", true),
	)
	if c.NoSandbox {
		opts = append(opts, chromedp.NoSandbox)
	}
	actx, acancel := chromedp.NewExecAllocator(ctx, opts...)
	bctx, bcancel := chromedp.NewContext(actx)
	if err := chromedp.Do(bctx); err != nil { // no steps: just starts the browser
		bcancel()
		acancel()
		return nil, fmt.Errorf("crawler: starting browser %s: %w", path, err)
	}
	return &Session{c: c, bctx: bctx, cancel: func() { bcancel(); acancel() }}, nil
}

// Close stops the browser.
func (s *Session) Close() { s.cancel() }

// Rendered is one rendered page plus what the crawler needs to continue.
type Rendered struct {
	Page     rules.Page
	Links    []string
	Status   int
	FinalURL string
}

// Render loads rawURL, waits for it to settle, runs axe-core and returns the result.
// Every request the page makes is validated first (C-SSRF).
func (s *Session) Render(ctx context.Context, rawURL string, timeout time.Duration) (Rendered, error) {
	return s.run(ctx, timeout, rawURL, "", nil)
}

// AnalyzeHTML renders an HTML string (no network needed) and runs axe-core on it. Used by the corpus.
func (s *Session) AnalyzeHTML(ctx context.Context, pageURL, htmlSrc string, timeout time.Duration) (rules.Page, error) {
	return s.analyze(ctx, pageURL, htmlSrc, timeout, KeyboardOptions{}) // A5: the corpus always probes
}

// loaded is a rendered page whose tab is still open, so the keyboard probe can run later, in crawl order (C-7b).
type loaded struct {
	r     Rendered
	sig   pageSignals // page type signals for the A5 sample (A5-5)
	tctx  context.Context
	close context.CancelFunc
}

// run loads a page, probes it if the plan says so, and closes its tab.
func (s *Session) run(ctx context.Context, timeout time.Duration, target, displayURL string, plan *probePlan) (Rendered, error) {
	l, err := s.load(ctx, timeout, target, displayURL)
	if err != nil {
		return Rendered{}, err
	}
	defer l.close()
	if plan != nil && plan.decide != nil && (plan.accept == nil || plan.accept(l.r.FinalURL, l.r.Status)) {
		if typ, ok := plan.decide(l.r.Page.URL, l.sig); ok {
			l.probe(ctx, plan.presses, typ)
		}
	}
	return l.r, nil
}

// probe runs the A5 keyboard probe in the page's tab with its own time budget (A5-9) and stores the result.
// A failed probe keeps the page.
func (l *loaded) probe(ctx context.Context, presses int, typ PageType) {
	pctx, pcancel := context.WithTimeout(l.tctx, probeTimeout)
	defer pcancel()
	pstop := context.AfterFunc(ctx, pcancel)
	defer pstop()
	t0 := time.Now()
	k, err := probeKeyboardIn(pctx, presses)
	if err != nil {
		log.Printf("crawler: keyboard probe on %s: %v", shortURL(l.r.Page.URL), err)
		return
	}
	k.PageType = string(typ)
	k.Duration = time.Since(t0)
	l.r.Page.Timing.Probe = k.Duration
	l.r.Page.Keyboard = k
}

// load renders one page in a new tab and leaves the tab open; the caller must call close.
func (s *Session) load(ctx context.Context, timeout time.Duration, target, displayURL string) (_ *loaded, err error) {
	// One tab per page. The listener is registered first: that also opens the tab. A timeout must not
	// be set before the tab exists, so the time limit is applied to a child context afterwards.
	tctx, tcancel := chromedp.NewContext(s.bctx)
	defer func() {
		if err != nil {
			tcancel()
		}
	}()

	var (
		mu      sync.Mutex
		status  int
		headers map[string]string // I1-3, I1-4
	)
	netw := newInflight()
	// The listener runs inside the tab's message loop: it must be quick and must not run commands itself.
	if err := chromedp.Listen(tctx, func(ev any) {
		netw.observe(ev)
		switch e := ev.(type) {
		case *fetch.EventRequestPaused:
			go s.decide(tctx, e)
		case *network.EventResponseReceived:
			if e.Type == network.ResourceTypeDocument && e.Response != nil {
				mu.Lock()
				if status == 0 {
					status = int(e.Response.Status)
					headers = pickHeaders(e.Response.Headers)
				}
				mu.Unlock()
			}
		}
	}); err != nil {
		return nil, fmt.Errorf("crawler: opening tab: %w", err)
	}

	rctx, rcancel := context.WithTimeout(tctx, timeout)
	defer rcancel()
	stop := context.AfterFunc(ctx, rcancel) // the caller's context ends the page load too
	defer stop()

	if _, err := chromedp.Call(rctx, network.Enable, network.EnableParams{}); err != nil {
		return nil, fmt.Errorf("crawler: enabling network events: %w", err)
	}
	if _, err := chromedp.Call(rctx, fetch.Enable, fetch.EnableParams{}); err != nil {
		return nil, fmt.Errorf("crawler: enabling request interception: %w", err)
	}
	// C-7d: ask for the German version; shops otherwise choose by the scanner's IP
	if _, err := chromedp.Call(rctx, network.SetExtraHTTPHeaders, network.SetExtraHTTPHeadersParams{
		Headers: network.Headers{"Accept-Language": appfetch.AcceptLanguage}}); err != nil {
		return nil, fmt.Errorf("crawler: setting Accept-Language: %w", err)
	}
	// C-5c, C-7b: several tabs are open at once; key events must reach this one even when it is not in front
	if _, err := chromedp.Call(rctx, emulation.SetFocusEmulationEnabled, emulation.SetFocusEmulationEnabledParams{Enabled: true}); err != nil {
		return nil, fmt.Errorf("crawler: enabling focus emulation: %w", err)
	}
	var tm rules.PageTiming // C-7a
	mark := time.Now()
	lap := func(d *time.Duration) { now := time.Now(); *d = now.Sub(mark); mark = now }
	// C-9: judge the desktop layout the report screenshots show
	if err := chromedp.Do(rctx, chromedp.EmulateViewport(ViewportWidth, ViewportHeight)); err != nil {
		return nil, fmt.Errorf("crawler: setting viewport: %w", err)
	}
	if err := chromedp.Do(rctx, chromedp.Navigate(target)); err != nil {
		return nil, fmt.Errorf("crawler: navigating to %s: %w", shortURL(target), err)
	}
	lap(&tm.Load)
	// C-1b: a script may replace the document while it settles or is read; then read the new one, at most twice
	var rd pageRead
	for attempt := 0; ; attempt++ {
		rd, err = readPage(rctx, netw, &tm, lap)
		if err == nil || !replaced(err) || attempt == maxReplaced {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	finalURL, docHTML, sig, links, report := rd.finalURL, rd.html, rd.sig, rd.links, rd.report
	pageURL := finalURL
	if displayURL != "" {
		pageURL = displayURL
	}
	mu.Lock()
	st, hdr := status, headers
	mu.Unlock()

	// A5: the keyboard probe runs later (probe), so it cannot change what the other rules see
	return &loaded{
		r: Rendered{
			Page: rules.Page{URL: pageURL, HTML: docHTML, Axe: report,
				Empty: sig.TextLen < MinTextLen, Overlay: sig.Overlay, Headers: hdr, Timing: tm},
			Links:    links,
			Status:   st,
			FinalURL: finalURL,
		},
		sig:   readSignals(rctx),
		tctx:  tctx,
		close: tcancel,
	}, nil
}

// maxReplaced is how often a page may replace its document by script before it is given up (C-1b).
const maxReplaced = 2

// pageRead is what readPage reads from a settled document.
type pageRead struct {
	finalURL, html string
	sig            contentSignals
	links          []string
	report         *rules.AxeReport
}

// readPage waits until the current document settled and reads DOM, links and the axe result (C-1a). An error for
// which replaced reports true means a script replaced the document meanwhile (C-1b).
func readPage(rctx context.Context, netw *inflight, tm *rules.PageTiming, lap func(*time.Duration)) (pageRead, error) {
	// let scripts settle: open requests, DOM changes and loading indicators (C-1a)
	if err := waitSettled(rctx, netw); err != nil {
		return pageRead{}, err
	}
	// W4: let finite animations end (a fading-in cookie banner measured half transparent gave false contrast
	// findings); infinite ones (spinners) are ignored; at most animationWait; a failure only loses the wait
	_, _ = chromedp.Run(rctx, chromedp.Evaluate[bool](animationWaitScript, chromedp.EvalAwaitPromise))
	lap(&tm.Settle)

	finalURL, err := chromedp.Run(rctx, chromedp.Location())
	if err != nil {
		return pageRead{}, fmt.Errorf("crawler: reading location: %w", err)
	}
	// W1: mark elements the browser does not render, before the DOM is read and axe runs; a failure only loses the marks
	_, _ = chromedp.Run(rctx, chromedp.Evaluate[int](markHiddenScript))
	docHTML, err := chromedp.Run(rctx, chromedp.Evaluate[string](`"<!DOCTYPE html>" + document.documentElement.outerHTML`))
	if err != nil {
		return pageRead{}, fmt.Errorf("crawler: reading DOM: %w", err)
	}
	// C-6b/C-6c: text length and cookie overlay, read before axe touches the page; a failure only loses the hints
	sig, err := chromedp.Run(rctx, chromedp.Evaluate[contentSignals](contentSignalsScript))
	if err != nil {
		sig = contentSignals{TextLen: MinTextLen}
	}
	links, err := chromedp.Run(rctx, chromedp.Evaluate[[]string](`Array.from(document.querySelectorAll('a[href]')).map(a => a.href)`))
	if err != nil {
		return pageRead{}, fmt.Errorf("crawler: reading links: %w", err)
	}
	lap(&tm.DOM)
	if _, err := chromedp.Run(rctx, chromedp.Evaluate[chromedp.Void](axeSource)); err != nil {
		return pageRead{}, fmt.Errorf("crawler: injecting axe-core: %w", err)
	}
	axeOut, err := chromedp.Run(rctx, chromedp.Evaluate[string](axeRunScript(), chromedp.EvalAwaitPromise))
	if err != nil {
		return pageRead{}, fmt.Errorf("crawler: running axe-core: %w", err)
	}

	report, err := parseAxe(axeOut)
	if err != nil {
		return pageRead{}, err
	}
	lap(&tm.Axe)
	return pageRead{finalURL: finalURL, html: docHTML, sig: sig, links: links, report: report}, nil
}

// replaced reports whether a CDP error means the page's document was replaced (navigation by script) while a
// command ran (C-1b).
func replaced(err error) bool {
	if err == nil {
		return false
	}
	m := err.Error()
	for _, s := range []string{"Inspected target navigated or closed", "Execution context was destroyed",
		"Cannot find context with specified id", "Cannot find default execution context"} {
		if strings.Contains(m, s) {
			return true
		}
	}
	return false
}

// decide continues or blocks one browser request after the SSRF check.
func (s *Session) decide(tctx context.Context, e *fetch.EventRequestPaused) {
	u := e.Request.URL
	allowed := false
	switch {
	case strings.HasPrefix(u, "data:"), strings.HasPrefix(u, "blob:"), strings.HasPrefix(u, "about:"):
		allowed = true // no network access
	default:
		allowed = s.c.validate(tctx, u) == nil
	}
	// errors are ignored on purpose: the tab may already be closed
	if allowed {
		_, _ = chromedp.Call(tctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: e.RequestID})
	} else {
		_, _ = chromedp.Call(tctx, fetch.FailRequest, fetch.FailRequestParams{
			RequestID: e.RequestID, ErrorReason: network.ErrorReasonBlockedByClient,
		})
	}
}

func shortURL(u string) string {
	if strings.HasPrefix(u, "data:") {
		return "data: URL"
	}
	return u
}

func axeRunScript() string {
	ids, _ := json.Marshal(axeRules)
	return `(async () => {
  const r = await axe.run(document, {
    runOnly: { type: 'rule', values: ` + string(ids) + ` },
    resultTypes: ['violations', 'incomplete', 'inapplicable'], elementRef: true
  });
` + pseudoRecheckJS + `
  const sel = n => Array.isArray(n.target[0]) ? n.target[0].join(' ') : String(n.target[0]);
  const map = list => list.map(x => ({ id: x.id, nodes: (x.nodes || []).map(n => ({
    selector: sel(n), html: String(n.html || '').slice(0, 300),
    data: (n.any && n.any[0] && n.any[0].data) || null })) }));
  return JSON.stringify({ violations: map(r.violations), incomplete: map(r.incomplete),
                          inapplicable: r.inapplicable.map(x => x.id) });
})()`
}

// pseudoRecheckJS implements A1 Logic 6 (W7 D4). axe gives up ("incomplete", messageKey pseudoContent) on every text
// whose ancestor draws a background with ::before/::after, even a thin bar far away. For those nodes the boxes of the
// ancestors' pseudo-elements are computed from their styles (absolute/fixed position, px insets and sizes, no
// transform); when none with a visible background intersects the node, axe re-runs color-contrast for exactly those
// nodes with ignorePseudo and its result replaces the incomplete one. A box that cannot be computed counts as
// overlapping, so the node stays incomplete (never a false alarm from a button drawing its background with ::before).
// It runs inside the axe script and expects r (the first result, run with elementRef) in scope.
const pseudoRecheckJS = `
  try {
    const cc = r.incomplete.find(x => x.id === 'color-contrast');
    const px = v => (typeof v === 'string' && /^-?[\d.]+px$/.test(v)) ? parseFloat(v) : null;
    const visibleBg = cs => {
      const m = /rgba?\(([^)]+)\)/.exec(cs.backgroundColor || '');
      const a = m ? (m[1].split(/[\s,\/]+/).filter(Boolean)[3]) : undefined;
      const colour = m && (a === undefined || parseFloat(a) > 0);
      return colour || (cs.backgroundImage && cs.backgroundImage !== 'none');
    };
    // box of el's ::before/::after, or null when it cannot be computed (then it counts as overlapping)
    const pseudoBox = (el, pseudo, cs) => {
      if (cs.transform && cs.transform !== 'none') return null;
      let cb;
      if (cs.position === 'fixed') cb = { left: 0, top: 0, width: innerWidth, height: innerHeight };
      else if (cs.position === 'absolute') {
        // containing block: the nearest positioned element, el itself when positioned (padding box)
        let c = el;
        while (c && c !== document.documentElement && getComputedStyle(c).position === 'static') c = c.parentElement;
        if (!c) return null;
        const b = c.getBoundingClientRect(), ccs = getComputedStyle(c);
        cb = { left: b.left + parseFloat(ccs.borderLeftWidth), top: b.top + parseFloat(ccs.borderTopWidth),
               width: c.clientWidth || b.width, height: c.clientHeight || b.height };
      } else return null; // in flow: no box to compute
      const axis = (start, end, size, cbStart, cbSize) => {
        const s0 = px(start), e0 = px(end); let sz = px(size);
        if (sz === null && s0 !== null && e0 !== null) sz = cbSize - s0 - e0;
        if (sz === null) return null;
        if (s0 !== null) return [cbStart + s0, sz];
        if (e0 !== null) return [cbStart + cbSize - e0 - sz, sz];
        return null;
      };
      const h = axis(cs.left, cs.right, cs.width, cb.left, cb.width), v = axis(cs.top, cs.bottom, cs.height, cb.top, cb.height);
      if (!h || !v) return null;
      return { left: h[0], right: h[0] + h[1], top: v[0], bottom: v[0] + v[1] };
    };
    const textBox = el => { const rg = document.createRange(); rg.selectNodeContents(el);
      const b = rg.getBoundingClientRect(); return (b.width || b.height) ? b : el.getBoundingClientRect(); };
    const meets = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
    const free = el => {
      const t = textBox(el);
      for (let a = el; a && a.nodeType === 1; a = a.parentElement) {
        for (const pseudo of ['::before', '::after']) {
          const cs = getComputedStyle(a, pseudo);
          if (!cs.content || cs.content === 'none' || cs.content === 'normal' || cs.display === 'none') continue;
          if (!visibleBg(cs)) continue;
          const box = pseudoBox(a, pseudo, cs);
          if (!box || meets(box, t)) return false;
        }
      }
      return true;
    };
    const redo = cc ? cc.nodes.filter(n => n.element && n.any && n.any[0] && n.any[0].data &&
      n.any[0].data.messageKey === 'pseudoContent' && free(n.element)) : [];
    if (redo.length) {
      const r2 = await axe.run({ include: redo.map(n => n.element) }, {
        runOnly: { type: 'rule', values: ['color-contrast'] }, elementRef: true,
        checks: { 'color-contrast': { options: { ignorePseudo: true } } } });
      const done = new Set(redo.map(n => n.element));
      const v2 = (r2.violations.find(x => x.id === 'color-contrast') || { nodes: [] }).nodes.filter(n => done.has(n.element));
      const i2 = (r2.incomplete.find(x => x.id === 'color-contrast') || { nodes: [] }).nodes.filter(n => done.has(n.element));
      cc.nodes = cc.nodes.filter(n => !done.has(n.element)).concat(i2);
      if (v2.length) {
        let cv = r.violations.find(x => x.id === 'color-contrast');
        if (!cv) { cv = { id: 'color-contrast', nodes: [] }; r.violations.push(cv); }
        cv.nodes = cv.nodes.concat(v2);
      }
      if (!cc.nodes.length) r.incomplete = r.incomplete.filter(x => x !== cc);
    }
  } catch (e) { /* the first result stands */ }
`

type axeJSON struct {
	Violations   []axeResultJSON `json:"violations"`
	Incomplete   []axeResultJSON `json:"incomplete"`
	Inapplicable []string        `json:"inapplicable"`
}

type axeResultJSON struct {
	ID    string `json:"id"`
	Nodes []struct {
		Selector string         `json:"selector"`
		HTML     string         `json:"html"`
		Data     map[string]any `json:"data"`
	} `json:"nodes"`
}

func parseAxe(raw string) (*rules.AxeReport, error) {
	var j axeJSON
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return nil, fmt.Errorf("crawler: bad axe output: %w", err)
	}
	conv := func(in []axeResultJSON) []rules.AxeResult {
		out := make([]rules.AxeResult, 0, len(in))
		for _, r := range in {
			ar := rules.AxeResult{ID: r.ID}
			for _, n := range r.Nodes {
				h, hidden := domutil.StripHiddenMark(n.HTML)
				ar.Nodes = append(ar.Nodes, rules.AxeNode{Selector: n.Selector, HTML: h, Data: n.Data, Hidden: hidden})
			}
			out = append(out, ar)
		}
		return out
	}
	return &rules.AxeReport{Violations: conv(j.Violations), Incomplete: conv(j.Incomplete), Inapplicable: j.Inapplicable}, nil
}

// normalizeLink resolves href against base, drops fragments and rejects non-page links.
// ok is false for other schemes and obvious non-HTML files. Spec: C-1, C-2.
func normalizeLink(base, href string) (string, bool) {
	b, err := url.Parse(base)
	if err != nil {
		return "", false
	}
	u, err := b.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	u.Fragment = ""
	if !cleanQuery(u) { // C-7c
		return "", false
	}
	switch ext := strings.ToLower(pathExt(u.Path)); ext {
	case ".pdf", ".zip", ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".mp4", ".mp3", ".css", ".js", ".xml", ".ico", ".woff", ".woff2":
		return "", false
	}
	return u.String(), true
}

func pathExt(p string) string {
	i := strings.LastIndex(p, ".")
	if i < 0 || strings.Contains(p[i:], "/") {
		return ""
	}
	return p[i:]
}

// markHiddenScript marks the elements the rules look at that the browser does not render (no box: display:none on
// them or an ancestor, closed <dialog>/<details>, fallback content of <video>/<audio>; or visibility:hidden) with
// data-wcc-hidden="1" (W1, specs/05-crawler.md C-8). Elements without a box that are still shown (<area>) are not
// in the list. Returns the number of marked elements.
const markHiddenScript = `(() => {
  const SEL = 'img,svg,input,select,textarea,button,a[href],h1,h2,h3,h4,h5,h6,[role],iframe,video,audio,object';
  let n = 0;
  document.querySelectorAll(SEL).forEach(el => {
    // fallback content of media elements is never shown, but checkVisibility() reports it as visible
    const fallback = !!(el.parentElement && el.parentElement.closest("video,audio,object"));
    const shown = !fallback && (el.checkVisibility ? el.checkVisibility({visibilityProperty: true}) : el.getClientRects().length > 0);
    if (!shown) { el.setAttribute("` + domutil.HiddenMark + `", "1"); n++; }
  });
  return n;
})()`

// animationWait caps the wait for running animations before the DOM is read and axe runs (W4, C-1).
const animationWait = 1500 * time.Millisecond

// animationWaitScript resolves when every running finite animation has finished or after animationWait.
var animationWaitScript = `(() => {
  const finite = a => { try { const t = a.effect && a.effect.getComputedTiming(); return a.playState === "running" && t && isFinite(t.endTime); } catch (e) { return false; } };
  const list = document.getAnimations ? document.getAnimations().filter(finite) : [];
  if (!list.length) return Promise.resolve(true);
  return Promise.race([
    Promise.all(list.map(a => a.finished.catch(() => null))).then(() => true),
    new Promise(r => setTimeout(() => r(false), ` + fmt.Sprint(animationWait.Milliseconds()) + `)),
  ]);
})()`
