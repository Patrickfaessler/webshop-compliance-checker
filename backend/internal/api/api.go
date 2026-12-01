// Package api implements the REST contract in specs/08-api.yaml. No authentication (ADR-1).
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/ratelimit"
	"compliancechecker/internal/report"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/scan"
	"compliancechecker/internal/ssrf"
	"compliancechecker/internal/worker"
)

type Server struct {
	Store   scan.Store
	Limiter *ratelimit.Limiter
	Jobs    chan<- worker.Job
	Lookup  ssrf.LookupFunc // nil = system resolver
	SSRF    ssrf.Policy     // zero = strict; AllowLoopback only for local testing (C-SSRF-DEV)
	Salt    []byte          // rotating salt for hashing client IPs (N4)
	Now     func() time.Time
	// TargetCooldown: a scan of the same start address (scan.TargetKey) within this time returns the existing result (C-RL).
	TargetCooldown time.Duration
	// AllowOrigin enables CORS for the Flutter web dev server (e.g. http://localhost:5000). Empty = off.
	AllowOrigin string
	// RuleMeta gives German names and severities for the downloadable report (F10, F13).
	RuleMeta map[string]rules.Meta
	// TrustedProxies are reverse-proxy addresses whose X-Forwarded-For is believed (C-RL-PROXY). Empty = none.
	TrustedProxies []netip.Prefix
	// PDF prints the HTML report to PDF (ADR-7, RP-10). nil or an error = text PDF (RP-11).
	PDF PDFPrinter
	// AIAvailable: the server has an API key, so the AI assistant switch is offered (AI-4b).
	AIAvailable bool

	renders   renderCache   // RP-12: HTML/PDF rendered once per scan
	prints    chan struct{} // RP-12: running PDF prints, at most maxPrints
	printOnce sync.Once
	printWait time.Duration // RP-12: how long a request waits for a print slot; 0 = defaultPrintWait
}

// PDFPrinter turns an HTML document into a PDF; *crawler.Crawler implements it.
type PDFPrinter interface {
	PrintPDF(ctx context.Context, htmlDoc []byte, timeout time.Duration) ([]byte, error)
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Handler returns the routed handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/config", s.getConfig) // AI-4b: which options the start form offers
	mux.HandleFunc("POST /api/scans", s.createScan)
	mux.HandleFunc("GET /api/scans/{id}", s.getScan)
	mux.HandleFunc("GET /api/scans/{id}/findings", s.getFindings)
	mux.HandleFunc("GET /api/scans/{id}/findings/{findingId}/crop.jpg", s.findingCrop)
	mux.HandleFunc("GET /api/scans/{id}/findings/{findingId}/after.jpg", s.findingAfterCrop) // FX-1c
	mux.HandleFunc("GET /api/scans/{id}/report.json", s.reportJSON)
	mux.HandleFunc("GET /api/scans/{id}/report.pdf", s.reportPDF)
	mux.HandleFunc("GET /api/scans/{id}/report.html", s.reportHTML)
	return s.cors(mux)
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.AllowOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", s.AllowOrigin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Vary", "Origin")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---- JSON shapes (specs/08-api.yaml) ----

type scanRequest struct {
	URL            string   `json:"url"`
	Areas          []string `json:"areas"`
	PreviousScanID string   `json:"previousScanId"`
	// A5 (specs/rules/A5-keyboard.md): probe every page, Tab limit per page (nil = 200)
	KeyboardAllPages   bool `json:"keyboardAllPages"`
	KeyboardMaxPresses *int `json:"keyboardMaxPresses"`
	// AI assistant switch (AI-4a); ignored when the server has no key (AI-4b)
	AIAssistant bool `json:"aiAssistant"`
}

type scanStatus struct {
	ID           string    `json:"id"`
	Status       string    `json:"status"`
	PagesDone    int       `json:"pagesDone"`
	PagesTotal   int       `json:"pagesTotal"`
	Score        *int      `json:"score"`
	ErrorDe      string    `json:"errorDe,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt"`
	DisclaimerDe string    `json:"disclaimerDe"`
	// A5 mode, Tab limit and pages with a keyboard result
	KeyboardAllPages    bool `json:"keyboardAllPages"`
	KeyboardMaxPresses  int  `json:"keyboardMaxPresses"`
	KeyboardPagesProbed int  `json:"keyboardPagesProbed"`
	// what the crawl found out about the site (C-6)
	ShopSystem  string   `json:"shopSystem,omitempty"`
	IsShop      bool     `json:"isShop"`
	ScannedHost string   `json:"scannedHost,omitempty"`
	NotesDe     []string `json:"notesDe,omitempty"`
	// AI assistant (AI-3b): requested for this scan, and its hints once the scan is finished
	AIAssistant bool             `json:"aiAssistant"`
	AI          *report.AIReport `json:"ai,omitempty"`
}

type ruleResultJSON struct {
	RuleID        string       `json:"ruleId"`
	State         string       `json:"state"`
	DecidedBy     string       `json:"decidedBy"`
	PagesAffected int          `json:"pagesAffected"`
	NoteDe        string       `json:"noteDe,omitempty"` // A5-7
	Info          *report.Info `json:"info,omitempty"`   // information checks (S-5, I1)
}

type findingJSON struct {
	ID        string `json:"id"`
	RuleID    string `json:"ruleId"`
	Severity  string `json:"severity"`
	URL       string `json:"url"`
	SummaryDe string `json:"summaryDe"`
	// detail fields (F8)
	Selector      string   `json:"selector"`
	Snippet       string   `json:"snippet"`
	Sub           string   `json:"sub,omitempty"`
	ExplanationDe string   `json:"explanationDe"`
	HasCrop       bool     `json:"hasCrop"`
	HasAfterCrop  bool     `json:"hasAfterCrop"` // FX-1c
	Fix           *fixJSON `json:"fix,omitempty"`
	Group         string   `json:"group,omitempty"` // RP-14
}

// fixJSON is a suggested fix (08-api Suggestion). Origin is "template" until AI suggestions exist (D-3).
type fixJSON struct {
	Origin   string        `json:"origin"`
	TextDe   string        `json:"textDe"`
	Code     string        `json:"code,omitempty"`
	NoteDe   string        `json:"noteDe,omitempty"`
	After    string        `json:"after,omitempty"`    // FX-1b
	WhereDe  string        `json:"whereDe,omitempty"`  // FX-3
	Template *templateJSON `json:"template,omitempty"` // FX-2a
}

// templateJSON is the adjustable fix: unfilled strings and parameters; the app fills them like fixes.Fill (FX-2b).
type templateJSON struct {
	TextDe string      `json:"textDe"`
	Code   string      `json:"code"`
	After  string      `json:"after,omitempty"`
	Params []paramJSON `json:"params"`
}

type paramJSON struct {
	Name    string            `json:"name"`
	Kind    string            `json:"kind"`
	LabelDe string            `json:"labelDe"`
	Value   string            `json:"value"`
	Options []string          `json:"options,omitempty"`
	Check   string            `json:"check,omitempty"`
	Context map[string]string `json:"context,omitempty"`
}

func toFixJSON(f *rules.Fix) *fixJSON {
	if f == nil {
		return nil
	}
	out := &fixJSON{Origin: "template", TextDe: f.TextDe, Code: f.Code, NoteDe: f.NoteDe, After: f.After, WhereDe: f.WhereDe}
	if t := f.Template; t != nil {
		tj := &templateJSON{TextDe: t.TextDe, Code: t.Code, After: t.After, Params: []paramJSON{}}
		for _, p := range t.Params {
			tj.Params = append(tj.Params, paramJSON{Name: p.Name, Kind: p.Kind, LabelDe: p.LabelDe, Value: p.Value,
				Options: p.Options, Check: p.Check, Context: p.Context})
		}
		out.Template = tj
	}
	return out
}

func toStatus(sc scan.Scan) scanStatus {
	return scanStatus{
		ID: sc.ID, Status: string(sc.Status), PagesDone: sc.PagesDone, PagesTotal: sc.PagesTotal,
		Score: sc.Score, ErrorDe: sc.ErrorDe, ExpiresAt: sc.ExpiresAt, DisclaimerDe: scan.DisclaimerDe,
		KeyboardAllPages: sc.KeyboardAllPages, KeyboardMaxPresses: sc.KeyboardMaxPresses, KeyboardPagesProbed: len(sc.KeyboardPages),
		ShopSystem: sc.ShopSystem, IsShop: sc.IsShop, ScannedHost: sc.ScannedHost, NotesDe: sc.NotesDe,
		AIAssistant: sc.AIAssistant, AI: report.ToAI(sc.AI),
	}
}

// ---- handlers ----

func (s *Server) getConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"aiAssistant": s.AIAvailable})
}

func (s *Server) createScan(w http.ResponseWriter, r *http.Request) {
	var req scanRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, "Die Anfrage war nicht lesbar.", 0)
		return
	}
	areas, ok := normalizeAreas(req.Areas)
	if !ok {
		problem(w, http.StatusBadRequest, "Unbekannter Prüfbereich. Erlaubt: accessibility, legal.", 0)
		return
	}
	presses := crawler.DefaultKeyboardPresses // A5-8
	if req.KeyboardMaxPresses != nil {
		presses = *req.KeyboardMaxPresses
	}
	if presses < crawler.MinKeyboardPresses || presses > crawler.MaxKeyboardPresses {
		problem(w, http.StatusBadRequest, "Tab-Drücke pro Seite: erlaubt sind 50 bis 1000.", 0)
		return
	}
	u, _, err := s.SSRF.Validate(r.Context(), req.URL, s.Lookup)
	if err != nil {
		msg := "Diese Adresse konnte nicht geprüft werden. Bitte eine öffentliche http- oder https-Adresse eingeben."
		if !errors.Is(err, ssrf.ErrBlocked) {
			msg = "Die Adresse konnte nicht aufgelöst werden."
		}
		problem(w, http.StatusBadRequest, msg, 0)
		return
	}
	host := strings.ToLower(u.Hostname())
	ai := req.AIAssistant && s.AIAvailable // AI-4b

	// Same start address recently scanned: return that result instead of scanning again (C-RL).
	// Per address, not per host: several shops can share one host.
	target := scan.TargetKey(u)
	if s.TargetCooldown > 0 {
		prev, found := s.Store.LatestForTarget(target, s.now().Add(-s.TargetCooldown))
		// another A5 mode or Tab limit is another scan, not the cooldown result
		if found && prev.KeyboardAllPages == req.KeyboardAllPages && prev.KeyboardMaxPresses == presses && prev.AIAssistant == ai {
			writeJSON(w, http.StatusOK, toStatus(prev))
			return
		}
	}

	key := s.clientKey(r)
	if ok, retry, reason := s.Limiter.Acquire(key); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
		msg := "Zu viele Prüfungen in kurzer Zeit. Bitte später erneut versuchen."
		if reason == ratelimit.ReasonRunning {
			msg = "Es läuft bereits eine Prüfung von Ihrem Anschluss. Bitte warten Sie, bis sie fertig ist."
		}
		problem(w, http.StatusTooManyRequests, msg, int(retry.Seconds())+1)
		return
	}

	id, err := scan.NewID()
	if err != nil {
		s.Limiter.Release(key)
		problem(w, http.StatusInternalServerError, "Interner Fehler.", 0)
		return
	}
	now := s.now()
	sc := scan.Scan{
		ID: id, Host: host, TargetKey: target, StartURL: u.String(), Areas: areas, Status: scan.Queued,
		PreviousScanID: req.PreviousScanID, CreatedAt: now, ExpiresAt: now.Add(scan.Retention),
		KeyboardAllPages: req.KeyboardAllPages, KeyboardMaxPresses: presses, AIAssistant: ai,
	}
	if err := s.Store.Create(sc); err != nil {
		s.Limiter.Release(key)
		problem(w, http.StatusInternalServerError, "Interner Fehler.", 0)
		return
	}
	select {
	case s.Jobs <- worker.Job{ScanID: id, ClientKey: key}:
	default:
		s.Limiter.Release(key)
		s.Store.Update(id, func(x *scan.Scan) { x.Status = scan.Failed; x.ErrorDe = "Warteschlange voll." })
		problem(w, http.StatusServiceUnavailable, "Gerade sind zu viele Prüfungen in der Warteschlange. Bitte später erneut versuchen.", 30)
		return
	}
	writeJSON(w, http.StatusAccepted, toStatus(sc))
}

func (s *Server) getScan(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.Store.Get(r.PathValue("id"))
	if !ok {
		problem(w, http.StatusNotFound, notFoundDe, 0)
		return
	}
	writeJSON(w, http.StatusOK, toStatus(sc))
}

func (s *Server) getFindings(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.Store.Get(r.PathValue("id"))
	if !ok {
		problem(w, http.StatusNotFound, notFoundDe, 0)
		return
	}
	sev, rule := r.URL.Query().Get("severity"), r.URL.Query().Get("rule")
	if sev != "" && !slices.Contains([]string{"critical", "warning", "notice"}, sev) {
		problem(w, http.StatusBadRequest, "Unbekannter Schweregrad.", 0)
		return
	}

	out := struct {
		RuleResults []ruleResultJSON `json:"ruleResults"`
		Findings    []findingJSON    `json:"findings"`
	}{RuleResults: []ruleResultJSON{}, Findings: []findingJSON{}}
	for _, rr := range sc.RuleResults {
		out.RuleResults = append(out.RuleResults, ruleResultJSON{
			RuleID: rr.RuleID, State: string(rr.State), DecidedBy: string(rr.DecidedBy), PagesAffected: rr.PagesAffected,
			NoteDe: rr.NoteDe, Info: report.ToInfo(rr.Info),
		})
	}
	for _, f := range sc.Findings {
		if (sev != "" && string(f.Severity) != sev) || (rule != "" && f.RuleID != rule) {
			continue
		}
		out.Findings = append(out.Findings, findingJSON{
			ID: f.ID, RuleID: f.RuleID, Severity: string(f.Severity), URL: f.URL, SummaryDe: f.SummaryDe,
			Selector: f.Selector, Snippet: f.Snippet, Sub: f.Sub, ExplanationDe: f.ExplanationDe,
			HasCrop: report.HasCrop(sc, f), HasAfterCrop: report.HasAfterCrop(sc, f), Fix: toFixJSON(f.Fix), Group: f.Group,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// findingCrop serves the screenshot crop around a finding's element (F8).
func (s *Server) findingCrop(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.Store.Get(r.PathValue("id"))
	if !ok {
		problem(w, http.StatusNotFound, notFoundDe, 0)
		return
	}
	s.serveCrop(w, r, sc, r.PathValue("findingId"))
}

// findingAfterCrop serves the same area with the fix preview applied (FX-1c).
func (s *Server) findingAfterCrop(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.Store.Get(r.PathValue("id"))
	if !ok {
		problem(w, http.StatusNotFound, notFoundDe, 0)
		return
	}
	s.serveCrop(w, r, sc, report.AfterKey(r.PathValue("findingId")))
}

func (s *Server) serveCrop(w http.ResponseWriter, r *http.Request, sc scan.Scan, key string) {
	img, ok := s.cachedCrop(r.Context(), sc, key)
	if !ok {
		problem(w, http.StatusNotFound, "Für diese Fundstelle gibt es keinen Ausschnitt.", 0)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(img)
}

// ---- helpers ----

func normalizeAreas(in []string) ([]string, bool) {
	if len(in) == 0 {
		return []string{"accessibility", "legal"}, true
	}
	var out []string
	for _, a := range in {
		if a != "accessibility" && a != "legal" {
			return nil, false
		}
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out, true
}

// clientKey hashes the client IP with the rotating salt. The IP itself is never stored (N4).
// Behind a trusted proxy the last X-Forwarded-For entry is the client (C-RL-PROXY); otherwise the header is ignored.
func (s *Server) clientKey(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 && s.trustedProxy(ip) {
		parts := strings.Split(xff[len(xff)-1], ",")
		if last, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err == nil {
			ip = last.Unmap().String()
		}
	}
	sum := sha256.Sum256(append(append([]byte{}, s.Salt...), ip...))
	return hex.EncodeToString(sum[:8])
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// problem writes RFC 9457 problem details; title is a German user message.
func problem(w http.ResponseWriter, code int, titleDe string, retryAfter int) {
	body := map[string]any{"type": "about:blank", "title": titleDe, "status": code}
	if retryAfter > 0 {
		body["retryAfterSeconds"] = retryAfter
	}
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

// notFoundDe explains why a link stops working: results are kept for one hour only (ADR-6).
const notFoundDe = "Diese Prüfung gibt es nicht (mehr). Ergebnisse werden nicht gespeichert und nach einer Stunde gelöscht."

// finishedReport loads a scan and builds its report, or writes the error response.
func (s *Server) finishedReport(w http.ResponseWriter, r *http.Request) (scan.Scan, report.Report, bool) {
	sc, ok := s.Store.Get(r.PathValue("id"))
	if !ok {
		problem(w, http.StatusNotFound, notFoundDe, 0)
		return scan.Scan{}, report.Report{}, false
	}
	rep, err := report.Build(sc, s.RuleMeta, s.now())
	if errors.Is(err, report.ErrNotFinished) {
		problem(w, http.StatusConflict, "Der Bericht ist erst verfügbar, wenn die Prüfung abgeschlossen ist.", 0)
		return scan.Scan{}, report.Report{}, false
	}
	if err != nil {
		problem(w, http.StatusInternalServerError, "Der Bericht konnte nicht erstellt werden.", 0)
		return scan.Scan{}, report.Report{}, false
	}
	return sc, rep, true
}

func download(w http.ResponseWriter, contentType, fileName string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+fileName+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body)
}

// reportJSON serves the report as JSON (F13).
func (s *Server) reportJSON(w http.ResponseWriter, r *http.Request) {
	_, rep, ok := s.finishedReport(w, r)
	if !ok {
		return
	}
	b, err := rep.JSON()
	if err != nil {
		problem(w, http.StatusInternalServerError, "Der Bericht konnte nicht erstellt werden.", 0)
		return
	}
	download(w, "application/json; charset=utf-8", rep.FileName("json"), b)
}

// reportPDF serves the report as PDF (F10).
func (s *Server) reportPDF(w http.ResponseWriter, r *http.Request) {
	sc, rep, ok := s.finishedReport(w, r)
	if !ok {
		return
	}
	if s.PDF != nil { // RP-10: print the visual report, once per scan and at most maxPrints at a time (RP-12)
		if b := s.printedPDF(r.Context(), sc, rep); b != nil {
			download(w, "application/pdf", rep.FileName("pdf"), b)
			return
		}
	}
	b, err := rep.PDF(report.PDFOptions{}) // RP-11: text PDF without a browser
	if err != nil {
		problem(w, http.StatusInternalServerError, "Der Bericht konnte nicht erstellt werden.", 0)
		return
	}
	download(w, "application/pdf", rep.FileName("pdf"), b)
}

// reportHTML shows the visual report (F14, RP-5); ?download=1 sends it as a file.
func (s *Server) reportHTML(w http.ResponseWriter, r *http.Request) {
	sc, rep, ok := s.finishedReport(w, r)
	if !ok {
		return
	}
	b, err := s.cachedHTML(r.Context(), sc, rep) // RP-12
	if err != nil {
		problem(w, http.StatusInternalServerError, "Der Bericht konnte nicht erstellt werden.", 0)
		return
	}
	if r.URL.Query().Get("download") == "1" {
		download(w, "text/html; charset=utf-8", rep.FileName("html"), b)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// RP-5: the report needs no script and no external resources
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
	_, _ = w.Write(b)
}

func (s *Server) trustedProxy(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range s.TrustedProxies {
		if p.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}
