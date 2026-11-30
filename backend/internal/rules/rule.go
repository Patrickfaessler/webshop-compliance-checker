// Package rules defines the contract every check implements.
// Spec: specs/07-architecture.md (Rule interface), specs/04-scoring.md (states, severity).
package rules

import (
	"context"
	"time"
)

// State is the outcome of a rule for a scan. Spec: 04-scoring.md.
type State string

const (
	Passed        State = "passed"
	Failed        State = "failed"
	NotApplicable State = "not_applicable"
	NotAssessable State = "not_assessable"
	// Info is the only state of information checks (I-rules): no duty, never in the score (S-5).
	Info State = "info"
)

// Severity of a rule. Spec: 04-scoring.md.
type Severity string

const (
	Critical Severity = "critical"
	Warning  Severity = "warning"
	Notice   Severity = "notice"
)

// Weight returns the scoring weight g of the severity (S-1).
func (s Severity) Weight() int {
	switch s {
	case Critical:
		return 3
	case Warning:
		return 2
	case Notice:
		return 1
	default:
		return 0
	}
}

// DecidedBy records which detection stage produced a result. Spec: 06-detection-and-ai.md (D-1).
type DecidedBy string

const (
	DecidedStructural DecidedBy = "structural"
	DecidedDictionary DecidedBy = "dictionary"
	DecidedPattern    DecidedBy = "pattern"
	DecidedAI         DecidedBy = "ai"
)

// Meta describes a rule.
type Meta struct {
	ID         string // "A1", "R6"
	Name       string
	NameDe     string // German rule name for the UI and the PDF report
	Area       string // "accessibility" or "legal"
	Severity   Severity
	AIFallback bool   // whether the rule spec allows the Claude fallback
	SummaryDe  string // one-line German summary shown in the findings list
	// ExplanationDe is the German explanation from the rule spec, shown in the finding detail (F8).
	ExplanationDe string
}

// Page is one crawled, rendered page.
type Page struct {
	URL string
	// RequestedURL is the URL the crawler asked for, before redirects (C-2); equal to URL without a redirect.
	RequestedURL string
	HTML         string     // rendered DOM serialised
	Axe          *AxeReport // nil if axe-core did not run on this page (no browser)
	// Keyboard is the A5 probe result; nil = not probed (not in the sample, no browser, probe failed).
	Keyboard *KeyboardReport
	// Empty: the visible body text had fewer than 60 characters after loading (C-6c), e.g. a single-page app that
	// did not render. Legal rules do not read such a page. Only set by the browser crawler.
	Empty bool
	// Overlay: a fixed cookie/consent layer covered the page centre when it was read (C-6b).
	Overlay bool
	// Headers are selected response headers of the document, lowercase keys (I1-3, I1-4: x-robots-tag,
	// tdm-reservation, tdm-policy, content-usage). Only set by the browser crawler.
	Headers map[string]string
	// Timing is how long each crawl phase took on this page (C-7a); zero without the browser crawler. Not shown.
	Timing PageTiming
}

// PageTiming are the crawl phases of one page (C-7a).
type PageTiming struct {
	Load   time.Duration // navigation until the load event
	Settle time.Duration // fixed wait for scripts and banners
	DOM    time.Duration // location, DOM, content signals, links
	Axe    time.Duration // inject and run axe-core, parse the result
	Probe  time.Duration // A5 keyboard probe; 0 = not probed
}

// KeyboardNode is one element found by the keyboard probe. Spec: specs/rules/A5-keyboard.md.
type KeyboardNode struct {
	Selector string
	Snippet  string
}

// KeyboardReport is the result of the A5 keyboard probe on one page.
type KeyboardReport struct {
	PageType                                       string // start, category, product, cart, checkout; "" = other (mode "alle Seiten")
	MaxPresses                                     int
	Presses                                        int
	Completed                                      bool          // focus left the document after the last element before the limit
	ModalOnly                                      bool          // only a modal dialog open on load was probed, not the page behind it (A5 Logic 6)
	Duration                                       time.Duration // probe time on this page (C-5 "measure first"); not shown
	Unreachable, NoFocusStyle, Traps, NotFocusable []KeyboardNode
	WeakFocus                                      []KeyboardNode // focus change only a colour change below 3:1: hint, no finding (A5-12)
	EscapeExits                                    int            // suspected traps left with Escape (A5-10)
}

// AxeReport is the subset of an axe-core run that rules need. Spec: specs/rules/A1..A3.
type AxeReport struct {
	Violations   []AxeResult
	Incomplete   []AxeResult
	Inapplicable []string // axe rule ids that found nothing to test on this page
}

// AxeResult is one axe rule with the elements it flagged.
type AxeResult struct {
	ID    string
	Nodes []AxeNode
}

// AxeNode is one flagged element.
type AxeNode struct {
	Selector string
	HTML     string
	Data     map[string]any // check data, e.g. contrast ratio and colours
	// Hidden: the browser does not render the element (W1 mark); rules drop such nodes
	Hidden bool
}

// Input is what a rule receives. It grows as crawler features land
// (browser states, request logs, llm client); see specs/05-crawler.md.
type Input struct {
	Pages []Page
	// Site is what the crawl found out about the whole site (C-6d, C-6f); nil = not detected (corpus, tests),
	// rules then assume a shop.
	Site *Site
}

// Site describes the scanned site as a whole. Spec: specs/05-crawler.md C-6d, C-6f.
type Site struct {
	System string // shop system name ("WooCommerce", "Shopify", …), "" = unknown
	IsShop bool   // shop signals found (system, product data, cart/checkout)
	Files  SiteFiles
}

// SiteFiles are the site-wide files read once per scan (C-1 robots.txt, I1 TDMRep and llms.txt).
// A status of 0 means the file could not be fetched (network error, timeout); Fetched is false without fetcher.
type SiteFiles struct {
	Fetched      bool
	RobotsStatus int
	RobotsTxt    string
	TDMRepStatus int
	TDMRep       string // /.well-known/tdmrep.json
	LLMsTxt      bool   // /llms.txt exists as a text file
}

// Finding is one violation with its location. Spec: 02-requirements.md F8.
type Finding struct {
	PageURL  string
	Selector string
	Snippet  string
	Evidence string // quoted source text, required for AI-derived results (D-5)
	Sub      string // sub-rule name, e.g. "skipped-level" (A4); optional
	Fix      *Fix   // suggested fix from the rule's template (F8, D-3); nil if the rule has none
}

// Fix is a suggested correction built from a rule's fix template (D-3). Values taken from the page are
// HTML-escaped in Code (see package fixes). The origin is "template".
type Fix struct {
	TextDe string // German instruction
	Code   string // optional code to copy
	NoteDe string // optional German note, e.g. "bitte anpassen"
	// After is the finding's snippet with the fix applied (FX-1b: "Vorher" is the snippet itself). Empty when the
	// fix cannot be shown as changed markup (keyboard traps, missing pages).
	After string
	// WhereDe says where the change is usually made in the detected shop system (FX-3); set by the worker.
	WhereDe string
	// Template makes the fix adjustable (FX-2): TextDe, Code and After are its strings filled with the
	// parameter defaults. nil = fixed text only.
	Template *FixTemplate
	// Preview tells the annotator how to show the fix on the page (FX-1c); nil = no visual preview.
	Preview *FixPreview
}

// FixTemplate holds the unfilled strings of a fix and its parameters (FX-2a). Placeholders are {{name}};
// values are HTML-escaped when filled (fixes.Fill), in Go and in the app alike (FX-2b).
type FixTemplate struct {
	TextDe, Code, After string
	Params              []FixParam
}

// FixParam is one adjustable value of a fix template (FX-2a).
type FixParam struct {
	Name    string   // placeholder name
	Kind    string   // "color", "text" or "select"
	LabelDe string   // German field label
	Value   string   // default value (the one the filled fix uses)
	Options []string // for "select"
	// Check names the deterministic live check the app runs (FX-2c): "contrast", "alt", "label", "lang" or "".
	Check string
	// Context holds what the check needs, e.g. {"bg": "#ffffff", "min": "4.5"} for "contrast".
	Context map[string]string
}

// FixPreview is a declarative change the annotator applies to the live page to capture an "after" crop
// (FX-1c). Only these kinds exist; no script from the rules runs on the page.
type FixPreview struct {
	Kind  string // "style" (set a CSS property on the element) or "label" (insert a visible label before it)
	Prop  string // CSS property for "style", e.g. "color"
	Value string // CSS value or label text
}

// Result is the outcome of one rule for one scan.
type Result struct {
	State     State
	DecidedBy DecidedBy
	Findings  []Finding
	NoteDe    string      // German note on the result, e.g. A5 limit reached (A5-7); empty = none
	Info      *InfoReport // details of an information check (S-5, I1); nil for other rules
}

// InfoReport is what an information check reports: a table and copyable examples (S-5, I1).
type InfoReport struct {
	Rows  []InfoRow
	Codes []InfoCode
}

// InfoRow is one line of the table. QuoteDe is the source it is based on (e.g. the robots.txt line), may be empty.
type InfoRow struct {
	LabelDe, ValueDe, QuoteDe string
}

// InfoCode is a copyable example with a German title and note.
type InfoCode struct {
	TitleDe, Code, NoteDe string
}

// Rule is implemented by every check module (N5).
type Rule interface {
	Meta() Meta
	Check(ctx context.Context, in Input) (Result, error)
}
