// Package report builds the downloadable report of a finished scan (ADR-6): JSON (F13) and PDF (F10).
package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"compliancechecker/internal/assistant"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/scan"
)

// Format and Version identify the JSON layout; bump Version on incompatible changes.
const (
	Format  = "webshop-check-report"
	Version = 1
)

// ErrNotFinished is returned for scans that are still queued or running, or that failed.
var ErrNotFinished = errors.New("report: scan is not finished")

type Report struct {
	Format       string       `json:"format"`
	Version      int          `json:"version"`
	GeneratedAt  time.Time    `json:"generatedAt"`
	DisclaimerDe string       `json:"disclaimerDe"`
	Scan         ScanInfo     `json:"scan"`
	RuleResults  []RuleResult `json:"ruleResults"`
	Findings     []Finding    `json:"findings"`
	Pages        []Page       `json:"pages,omitempty"` // captured pages (specs/11-report.md RP-1)
	// AI is the AI assistant's output (specs/13-ai-assistant.md AI-3b); nil = not requested or not available.
	AI *AIReport `json:"aiAssistant,omitempty"`
}

// AIReport are the AI assistant's hints, separate from rule results and findings (AI-3b).
type AIReport struct {
	Status       string    `json:"status"` // done, skipped, error
	NoteDe       string    `json:"noteDe,omitempty"`
	DisclaimerDe string    `json:"disclaimerDe"`
	Hints        []AIHint  `json:"hints"`
	Checks       []AICheck `json:"checks"`
}

// AIHint is one hint with its quote, model and prompt version (AI-2, AI-2d).
type AIHint struct {
	Check         string   `json:"check"`
	CheckNameDe   string   `json:"checkNameDe"`
	URL           string   `json:"url"`
	Selector      string   `json:"selector,omitempty"`
	Text          string   `json:"text,omitempty"`
	Verdict       string   `json:"verdict"`
	VerdictDe     string   `json:"verdictDe"`
	Quote         string   `json:"quote"`
	ReasonDe      string   `json:"reasonDe"`
	SuggestionDe  string   `json:"suggestionDe,omitempty"`
	MissingDe     []string `json:"missingDe,omitempty"`
	Model         string   `json:"model"`
	PromptVersion string   `json:"promptVersion"`
}

// AICheck says what happened to one check (AI-1c, AI-2b, AI-4c).
type AICheck struct {
	Check       string `json:"check"`
	CheckNameDe string `json:"checkNameDe"`
	Checked     int    `json:"checked"` // items with a usable answer (AI-2e)
	Beyond      int    `json:"beyond"`
	NotChecked  int    `json:"notChecked"`
	Unquoted    int    `json:"unquoted"`
	SkippedDe   string `json:"skippedDe,omitempty"`
	Error       bool   `json:"error"`
}

// ToAI converts the assistant report for JSON (report and API); nil stays nil.
func ToAI(a *assistant.Report) *AIReport {
	if a == nil {
		return nil
	}
	out := &AIReport{Status: a.Status, NoteDe: a.NoteDe, DisclaimerDe: assistant.DisclaimerDe, Hints: []AIHint{}, Checks: []AICheck{}}
	for _, h := range a.Hints {
		out.Hints = append(out.Hints, AIHint{
			Check: h.Check, CheckNameDe: assistant.CheckNameDe[h.Check], URL: h.PageURL, Selector: h.Selector, Text: h.Text,
			Verdict: h.Verdict, VerdictDe: assistant.VerdictDe[h.Verdict], Quote: h.Quote, ReasonDe: h.ReasonDe,
			SuggestionDe: h.SuggestionDe, MissingDe: assistant.MissingDe(h.Missing), Model: h.Model, PromptVersion: h.PromptVersion,
		})
	}
	for _, c := range a.Checks {
		out.Checks = append(out.Checks, AICheck{
			Check: c.Check, CheckNameDe: assistant.CheckNameDe[c.Check], Checked: c.Checked, Beyond: c.Beyond,
			NotChecked: c.NotChecked, Unquoted: c.Unquoted, SkippedDe: c.SkippedDe, Error: c.Error,
		})
	}
	return out
}

// Page is a captured page. The screenshot is only used for the HTML/PDF report, not written to JSON (RP-1, RP-2).
type Page struct {
	URL           string `json:"url"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	ViewportWidth int    `json:"viewportWidth"`
	Truncated     bool   `json:"truncated"`
	Image         []byte `json:"-"` // JPEG
	AfterImage    []byte `json:"-"` // JPEG with the fix previews applied (FX-1c); nil = none
}

// Box is an element rectangle in CSS px of the page screenshot (RP-3).
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type ScanInfo struct {
	ID           string     `json:"id"`
	StartURL     string     `json:"startUrl"`
	Host         string     `json:"host"`
	Areas        []string   `json:"areas"`
	Status       string     `json:"status"`
	Score        *int       `json:"score"`
	PagesScanned int        `json:"pagesScanned"`
	CreatedAt    time.Time  `json:"createdAt"`
	FinishedAt   *time.Time `json:"finishedAt"`
	// A5 keyboard probe: mode, Tab limit and probed pages (RP-6)
	KeyboardAllPages   bool     `json:"keyboardAllPages"`
	KeyboardMaxPresses int      `json:"keyboardMaxPresses"`
	KeyboardPages      []string `json:"keyboardPages"`
	// C-6: shop system, shop signals, host after a same-site redirect, German hints about the crawl
	ShopSystem  string   `json:"shopSystem,omitempty"`
	IsShop      bool     `json:"isShop"`
	ScannedHost string   `json:"scannedHost,omitempty"`
	NotesDe     []string `json:"notesDe"`
}

type RuleResult struct {
	RuleID        string `json:"ruleId"`
	NameDe        string `json:"nameDe"`
	Severity      string `json:"severity"`
	State         string `json:"state"`
	DecidedBy     string `json:"decidedBy"`
	PagesAffected int    `json:"pagesAffected"`
	NoteDe        string `json:"noteDe,omitempty"` // A5-7
	Info          *Info  `json:"info,omitempty"`   // information checks (S-5, I1)
}

// Info is the table and the copyable examples of an information check (S-5).
type Info struct {
	Rows  []InfoRow  `json:"rows"`
	Codes []InfoCode `json:"codes"`
}

type InfoRow struct {
	LabelDe string `json:"labelDe"`
	ValueDe string `json:"valueDe"`
	QuoteDe string `json:"quoteDe,omitempty"`
}

type InfoCode struct {
	TitleDe string `json:"titleDe"`
	Code    string `json:"code"`
	NoteDe  string `json:"noteDe,omitempty"`
}

// ToInfo converts a rule's information report for JSON (report and API); nil stays nil.
func ToInfo(in *rules.InfoReport) *Info {
	if in == nil {
		return nil
	}
	out := &Info{Rows: []InfoRow{}, Codes: []InfoCode{}}
	for _, r := range in.Rows {
		out.Rows = append(out.Rows, InfoRow{LabelDe: r.LabelDe, ValueDe: r.ValueDe, QuoteDe: r.QuoteDe})
	}
	for _, c := range in.Codes {
		out.Codes = append(out.Codes, InfoCode{TitleDe: c.TitleDe, Code: c.Code, NoteDe: c.NoteDe})
	}
	return out
}

type Finding struct {
	ID        string `json:"id"`
	RuleID    string `json:"ruleId"`
	Severity  string `json:"severity"`
	URL       string `json:"url"`
	Selector  string `json:"selector"`
	Snippet   string `json:"snippet"`
	Sub       string `json:"sub,omitempty"`
	SummaryDe string `json:"summaryDe"`
	Position  string `json:"position,omitempty"` // RP-3: element, page, hidden, outside, not_found
	AfterBox  *Box   `json:"afterBox,omitempty"` // FX-1c: element on the "after" screenshot
	Box       *Box   `json:"box,omitempty"`
	// ExplanationDe and Fix come from the rule (F8, RP-13).
	ExplanationDe string `json:"explanationDe,omitempty"`
	Fix           *Fix   `json:"fix,omitempty"`
	Group         string `json:"group,omitempty"` // RP-14: ID of the group leader, same element on several pages
}

// Fix is a suggested fix; Origin is "template" until AI suggestions exist (D-3).
type Fix struct {
	Origin  string `json:"origin"`
	TextDe  string `json:"textDe"`
	Code    string `json:"code,omitempty"`
	NoteDe  string `json:"noteDe,omitempty"`
	After   string `json:"after,omitempty"`   // the snippet with the fix applied (FX-1b)
	WhereDe string `json:"whereDe,omitempty"` // FX-3
}

// Build turns a finished scan into a report. metas supplies German names and severities per rule id.
func Build(sc scan.Scan, metas map[string]rules.Meta, now time.Time) (Report, error) {
	if sc.Status != scan.Done && sc.Status != scan.Incomplete {
		return Report{}, ErrNotFinished
	}
	r := Report{
		Format: Format, Version: Version, GeneratedAt: now.UTC(), DisclaimerDe: scan.DisclaimerDe,
		Scan: ScanInfo{
			ID: sc.ID, StartURL: sc.StartURL, Host: sc.Host, Areas: append([]string{}, sc.Areas...),
			Status: string(sc.Status), Score: sc.Score, PagesScanned: sc.PagesDone, CreatedAt: sc.CreatedAt.UTC(),
			KeyboardAllPages: sc.KeyboardAllPages, KeyboardMaxPresses: sc.KeyboardMaxPresses,
			KeyboardPages: append([]string{}, sc.KeyboardPages...),
			ShopSystem:    sc.ShopSystem, IsShop: sc.IsShop, ScannedHost: sc.ScannedHost,
			NotesDe: append([]string{}, sc.NotesDe...),
		},
		RuleResults: []RuleResult{},
		Findings:    []Finding{},
		AI:          ToAI(sc.AI),
	}
	if !sc.FinishedAt.IsZero() {
		f := sc.FinishedAt.UTC()
		r.Scan.FinishedAt = &f
	}
	for _, rr := range sc.RuleResults {
		m := metas[rr.RuleID]
		name := m.NameDe
		if name == "" {
			name = rr.RuleID
		}
		r.RuleResults = append(r.RuleResults, RuleResult{
			RuleID: rr.RuleID, NameDe: name, Severity: string(m.Severity), State: string(rr.State),
			DecidedBy: string(rr.DecidedBy), PagesAffected: rr.PagesAffected, NoteDe: rr.NoteDe, Info: ToInfo(rr.Info),
		})
	}
	for _, f := range sc.Findings {
		rf := Finding{
			ID: f.ID, RuleID: f.RuleID, Severity: string(f.Severity), URL: f.URL, Selector: f.Selector,
			Snippet: f.Snippet, Sub: f.Sub, SummaryDe: f.SummaryDe, Position: f.Position,
			ExplanationDe: f.ExplanationDe, Group: f.Group,
		}
		if f.Fix != nil {
			rf.Fix = &Fix{Origin: "template", TextDe: f.Fix.TextDe, Code: f.Fix.Code, NoteDe: f.Fix.NoteDe, After: f.Fix.After, WhereDe: f.Fix.WhereDe}
		}
		if f.Box != nil {
			rf.Box = &Box{X: f.Box.X, Y: f.Box.Y, Width: f.Box.Width, Height: f.Box.Height}
		}
		if f.AfterBox != nil {
			rf.AfterBox = &Box{X: f.AfterBox.X, Y: f.AfterBox.Y, Width: f.AfterBox.Width, Height: f.AfterBox.Height}
		}
		r.Findings = append(r.Findings, rf)
	}
	for _, sh := range sc.Shots {
		r.Pages = append(r.Pages, Page{
			URL: sh.URL, Width: sh.Width, Height: sh.Height, ViewportWidth: sh.ViewportWidth,
			Truncated: sh.Truncated, Image: sh.Image, AfterImage: sh.AfterImage,
		})
	}
	return r, nil
}

// JSON returns the indented JSON document (F13).
func (r Report) JSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

var unsafeChars = regexp.MustCompile(`[^a-z0-9.-]+`)

// FileName returns e.g. "webshop-check_shop.example_2026-11-08.pdf" for the given extension.
func (r Report) FileName(ext string) string {
	host := unsafeChars.ReplaceAllString(strings.ToLower(r.Scan.Host), "-")
	if host == "" {
		host = "shop"
	}
	return "webshop-check_" + host + "_" + r.Scan.CreatedAt.In(vienna).Format("2006-01-02") + "." + ext
}

// KeyboardLineDe is the A5 mode line of the report header (RP-6); empty when the accessibility area did not run.
func (r Report) KeyboardLineDe() string {
	if !slices.Contains(r.Scan.Areas, "accessibility") {
		return ""
	}
	mode := "Stichprobe"
	if r.Scan.KeyboardAllPages {
		mode = "alle Seiten"
	}
	presses := r.Scan.KeyboardMaxPresses
	if presses <= 0 {
		presses = 200
	}
	return fmt.Sprintf("Tastaturprüfung: %s (%d Seiten), bis zu %d Tab-Drücke pro Seite", mode, len(r.Scan.KeyboardPages), presses)
}
