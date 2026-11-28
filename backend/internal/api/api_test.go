package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/ratelimit"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/a6"
	"compliancechecker/internal/scan"
	"compliancechecker/internal/worker"
)

type fakeSource struct{ html string }

func (f fakeSource) Pages(_ context.Context, u string, _ crawler.KeyboardOptions, _ func(done, total int)) (worker.Crawled, error) {
	return worker.Crawled{Pages: []rules.Page{{URL: u, HTML: f.html}}}, nil
}

func lookup(_ context.Context, host string) ([]netip.Addr, error) {
	switch {
	case strings.HasSuffix(host, ".example"):
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	case host == "internal.test":
		return []netip.Addr{netip.MustParseAddr("10.0.0.5")}, nil
	}
	return nil, context.DeadlineExceeded
}

type env struct {
	srv  *Server
	h    http.Handler
	jobs chan worker.Job
	st   *scan.MemoryStore
}

func newEnv(maxPerWindow, maxRunning int) env {
	st := scan.NewMemoryStore()
	jobs := make(chan worker.Job, 8)
	srv := &Server{
		Store: st, Limiter: ratelimit.New(maxPerWindow, time.Hour, maxRunning), Jobs: jobs,
		Lookup: lookup, Salt: []byte("test"), TargetCooldown: 10 * time.Minute,
	}
	return env{srv, srv.Handler(), jobs, st}
}

func (e env) do(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.RemoteAddr = "203.0.113.7:5555"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("bad JSON %q: %v", rec.Body.String(), err)
	}
}

// Spec: F1 / C-SSRF — invalid and internal URLs are rejected with a German problem message.
func TestCreateScanRejectsBadURLs(t *testing.T) {
	e := newEnv(3, 3)
	for _, u := range []string{
		"ftp://shop.example/", "http://shop.example:8080/", "http://127.0.0.1/", "http://169.254.169.254/",
		"https://internal.test/", "https://unknown.test/", "not a url", "",
	} {
		rec := e.do("POST", "/api/scans", `{"url":"`+u+`"}`)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status %d, want 400", u, rec.Code)
			continue
		}
		var p struct{ Title string }
		decode(t, rec, &p)
		if p.Title == "" || !strings.Contains(rec.Header().Get("Content-Type"), "problem+json") {
			t.Errorf("%q: missing German problem details", u)
		}
	}
	if rec := e.do("POST", "/api/scans", `{"url":"https://shop.example/","areas":["bogus"]}`); rec.Code != 400 {
		t.Errorf("bad area: status %d", rec.Code)
	}
	if rec := e.do("POST", "/api/scans", `not json`); rec.Code != 400 {
		t.Errorf("bad json: status %d", rec.Code)
	}
}

// Spec: F1, F11 — a valid request returns 202, a random scan id and queues a job; result is readable by id.
func TestCreateAndGetScan(t *testing.T) {
	e := newEnv(3, 3)
	rec := e.do("POST", "/api/scans", `{"url":"https://shop.example/"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var st scanStatus
	decode(t, rec, &st)
	if len(st.ID) < 22 || st.Status != "queued" || st.DisclaimerDe == "" {
		t.Fatalf("unexpected status: %+v", st)
	}
	if exp := time.Until(st.ExpiresAt); exp < 59*time.Minute || exp > 61*time.Minute { // ADR-6
		t.Fatalf("expiry not ~1 hour: %v", exp)
	}
	if len(e.jobs) != 1 {
		t.Fatal("job not queued")
	}

	get := e.do("GET", "/api/scans/"+st.ID, "")
	if get.Code != 200 {
		t.Fatalf("get: %d", get.Code)
	}
	if nf := e.do("GET", "/api/scans/doesnotexist", ""); nf.Code != 404 {
		t.Fatalf("unknown id: %d", nf.Code)
	}
}

// Spec: C-RL — the same start address within the cooldown returns the existing scan; no second job.
// Case, trailing slash, query and fragment do not make it a different address.
func TestTargetCooldownReturnsExisting(t *testing.T) {
	e := newEnv(3, 3)
	var a, b scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/teehaus/"}`), &a)
	rec := e.do("POST", "/api/scans", `{"url":"https://SHOP.example/teehaus?utm=1#top"}`)
	decode(t, rec, &b)
	if rec.Code != http.StatusOK || a.ID != b.ID || len(e.jobs) != 1 {
		t.Fatalf("code=%d ids %q/%q jobs=%d", rec.Code, a.ID, b.ID, len(e.jobs))
	}
}

// Spec: C-RL, T-3 — another shop on the same host (other path) is scanned, not served from the cooldown.
func TestTargetCooldownOtherPathOnSameHost(t *testing.T) {
	e := newEnv(3, 3)
	var a, b scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/teehaus/"}`), &a)
	rec := e.do("POST", "/api/scans", `{"url":"https://shop.example/radwerk/"}`)
	decode(t, rec, &b)
	if rec.Code != http.StatusAccepted || a.ID == b.ID || len(e.jobs) != 2 {
		t.Fatalf("code=%d ids %q/%q jobs=%d", rec.Code, a.ID, b.ID, len(e.jobs))
	}
}

// Spec: C-RL / F12 — 3 scans per hour per client, then 429 with Retry-After.
func TestRateLimit(t *testing.T) {
	e := newEnv(3, 10)
	for i, h := range []string{"a", "b", "c"} {
		if rec := e.do("POST", "/api/scans", `{"url":"https://`+h+`.example/"}`); rec.Code != 202 {
			t.Fatalf("scan %d: %d", i, rec.Code)
		}
	}
	rec := e.do("POST", "/api/scans", `{"url":"https://d.example/"}`)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("code=%d retry-after=%q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

// Spec: C-RL — only one running scan per client.
func TestOneRunningPerClient(t *testing.T) {
	e := newEnv(3, 1)
	if rec := e.do("POST", "/api/scans", `{"url":"https://a.example/"}`); rec.Code != 202 {
		t.Fatal(rec.Code)
	}
	if rec := e.do("POST", "/api/scans", `{"url":"https://b.example/"}`); rec.Code != 429 {
		t.Fatalf("second concurrent scan: %d", rec.Code)
	}
}

// Spec: F1 — full queue gives 503 and frees the limiter slot.
func TestQueueFull(t *testing.T) {
	e := newEnv(3, 3)
	e.srv.Jobs = make(chan worker.Job) // unbuffered, nobody reading
	rec := e.do("POST", "/api/scans", `{"url":"https://a.example/"}`)
	if rec.Code != 503 {
		t.Fatalf("code %d", rec.Code)
	}
}

// Spec: F7, A6-2, S-1 — end to end: create scan, run the worker, read score and findings.
func TestEndToEndA6(t *testing.T) {
	e := newEnv(3, 3)
	var st scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/","areas":["accessibility"]}`), &st)

	r := &worker.Runner{
		Store: e.st, Source: fakeSource{html: "<html><body></body></html>"},
		Rules: []rules.Rule{a6.New()}, Release: e.srv.Limiter.Release,
	}
	r.Run(context.Background(), <-e.jobs)

	var done scanStatus
	decode(t, e.do("GET", "/api/scans/"+st.ID, ""), &done)
	if done.Status != "done" || done.Score == nil || *done.Score != 0 {
		t.Fatalf("status: %+v", done)
	}

	var fr struct {
		RuleResults []ruleResultJSON `json:"ruleResults"`
		Findings    []findingJSON    `json:"findings"`
	}
	decode(t, e.do("GET", "/api/scans/"+st.ID+"/findings", ""), &fr)
	if len(fr.RuleResults) != 1 || fr.RuleResults[0].State != "failed" || len(fr.Findings) != 1 {
		t.Fatalf("findings: %+v", fr)
	}
	if fr.Findings[0].Severity != "notice" || fr.Findings[0].SummaryDe == "" {
		t.Fatalf("finding: %+v", fr.Findings[0])
	}

	// filters
	decode(t, e.do("GET", "/api/scans/"+st.ID+"/findings?severity=critical", ""), &fr)
	if len(fr.Findings) != 0 {
		t.Fatal("severity filter not applied")
	}
	if rec := e.do("GET", "/api/scans/"+st.ID+"/findings?severity=bogus", ""); rec.Code != 400 {
		t.Fatalf("bogus severity: %d", rec.Code)
	}

	// slot was released, so the same client may start another scan of a different host
	if rec := e.do("POST", "/api/scans", `{"url":"https://other.example/"}`); rec.Code != 202 {
		t.Fatalf("limiter slot not released: %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	e := newEnv(3, 3)
	e.srv.AllowOrigin = "http://localhost:5000"
	h := e.srv.Handler()
	req := httptest.NewRequest("OPTIONS", "/api/scans", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5000" {
		t.Fatalf("code=%d headers=%v", rec.Code, rec.Header())
	}
}

// Spec: N4 — the client key is a salted hash, never the IP.
func TestClientKeyIsHashed(t *testing.T) {
	e := newEnv(3, 3)
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "203.0.113.7:1234"
	k := e.srv.clientKey(req)
	if strings.Contains(k, "203") || len(k) != 16 {
		t.Fatalf("key = %q", k)
	}
	req.RemoteAddr = "203.0.113.7:9999" // same IP, other port
	if e.srv.clientKey(req) != k {
		t.Fatal("key must not depend on the port")
	}
}

// runScan creates a scan through the API and runs it with a page that fails A6.
func runScan(t *testing.T, e env) string {
	t.Helper()
	var st scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/","areas":["accessibility"]}`), &st)
	r := &worker.Runner{Store: e.st, Source: fakeSource{html: "<html><body></body></html>"}, Rules: []rules.Rule{a6.New()}, Release: e.srv.Limiter.Release}
	r.Run(context.Background(), <-e.jobs)
	return st.ID
}

// Spec: F10, F13, ADR-6 — finished scans download as JSON and PDF attachments.
func TestReportDownloads(t *testing.T) {
	e := newEnv(3, 3)
	e.srv.RuleMeta = map[string]rules.Meta{"A6": a6.New().Meta()}
	id := runScan(t, e)

	rec := e.do("GET", "/api/scans/"+id+"/report.json", "")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("json: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, `attachment; filename="webshop-check_shop.example_`) || !strings.HasSuffix(cd, `.json"`) {
		t.Fatalf("content-disposition: %q", cd)
	}
	var rep struct {
		Format      string
		RuleResults []struct{ RuleID, NameDe, State string }
		Findings    []struct{ Selector string }
	}
	decode(t, rec, &rep)
	if rep.Format != "webshop-check-report" || rep.RuleResults[0].NameDe != "Seitensprache angegeben" || rep.RuleResults[0].State != "failed" || rep.Findings[0].Selector != "html" {
		t.Fatalf("report: %+v", rep)
	}

	rec = e.do("GET", "/api/scans/"+id+"/report.pdf", "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("pdf: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("reports must not be cached")
	}
}

// Spec: F10, F13 — a running scan gives 409, an unknown or expired one 404 with the one-hour hint.
func TestReportNotReady(t *testing.T) {
	e := newEnv(3, 3)
	var st scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/"}`), &st)
	for _, ext := range []string{"json", "pdf"} {
		if rec := e.do("GET", "/api/scans/"+st.ID+"/report."+ext, ""); rec.Code != http.StatusConflict {
			t.Errorf("%s queued: %d", ext, rec.Code)
		}
		rec := e.do("GET", "/api/scans/nope/report."+ext, "")
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), "nach einer Stunde") {
			t.Errorf("%s unknown: %d %s", ext, rec.Code, rec.Body)
		}
	}
}

// Spec: C-RL-PROXY — X-Forwarded-For counts only from a trusted proxy, and only its last entry.
func TestClientKeyBehindProxy(t *testing.T) {
	e := newEnv(3, 3)
	e.srv.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("172.31.250.0/24")}
	key := func(remote, xff string) string {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = remote
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		return e.srv.clientKey(req)
	}
	a := key("172.31.250.2:5000", "198.51.100.1")
	b := key("172.31.250.2:5000", "198.51.100.2")
	if a == b {
		t.Fatal("two clients behind the proxy must get different keys")
	}
	if key("172.31.250.2:5000", "203.0.113.9, 198.51.100.1") != a {
		t.Fatal("a spoofed earlier X-Forwarded-For entry must not change the key")
	}
	if key("203.0.113.5:1", "198.51.100.1") != key("203.0.113.5:1", "198.51.100.2") {
		t.Fatal("X-Forwarded-For from an untrusted address must be ignored")
	}
	if key("172.31.250.2:5000", "") != key("172.31.250.2:6000", "") {
		t.Fatal("without the header the proxy address is the key")
	}
}

// Spec: A5-7, 08-api RuleResult.noteDe — the rule note is in the findings JSON, and absent when empty.
func TestFindingsCarryRuleNote(t *testing.T) {
	e := newEnv(3, 3)
	id := runScan(t, e)
	var out struct {
		RuleResults []map[string]any `json:"ruleResults"`
	}
	decode(t, e.do("GET", "/api/scans/"+id+"/findings", ""), &out)
	if _, has := out.RuleResults[0]["noteDe"]; has {
		t.Fatalf("empty rule note must be omitted: %v", out.RuleResults[0])
	}
	e.st.Update(id, func(s *scan.Scan) { s.RuleResults[0].NoteDe = "Hinweis X" })
	if body := e.do("GET", "/api/scans/"+id+"/findings", "").Body.String(); !strings.Contains(body, `"noteDe":"Hinweis X"`) {
		t.Fatalf("note missing: %s", body)
	}
}

// Spec: A5-8, 08-api ScanRequest — keyboard options are stored, echoed and validated (50–1000).
func TestCreateScanKeyboardOptions(t *testing.T) {
	e := newEnv(10, 10)
	var st scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/a/"}`), &st)
	sc, _ := e.st.Get(st.ID)
	if sc.KeyboardAllPages || sc.KeyboardMaxPresses != 200 || st.KeyboardMaxPresses != 200 || st.KeyboardAllPages {
		t.Errorf("defaults: stored %v/%d, echoed %v/%d", sc.KeyboardAllPages, sc.KeyboardMaxPresses, st.KeyboardAllPages, st.KeyboardMaxPresses)
	}
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/b/","keyboardAllPages":true,"keyboardMaxPresses":500}`), &st)
	sc, _ = e.st.Get(st.ID)
	if !sc.KeyboardAllPages || sc.KeyboardMaxPresses != 500 || !st.KeyboardAllPages || st.KeyboardMaxPresses != 500 {
		t.Errorf("custom: stored %v/%d, echoed %v/%d", sc.KeyboardAllPages, sc.KeyboardMaxPresses, st.KeyboardAllPages, st.KeyboardMaxPresses)
	}
	for _, n := range []string{"49", "1001"} {
		rec := e.do("POST", "/api/scans", `{"url":"https://shop.example/c/","keyboardMaxPresses":`+n+`}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Tab-Drücke pro Seite: erlaubt sind 50 bis 1000.") {
			t.Errorf("%s: %d %s", n, rec.Code, rec.Body.String())
		}
	}
}

// Spec: C-RL, Review Focus 1 — the cooldown only returns a scan with the same keyboard options.
func TestCooldownRespectsKeyboardOptions(t *testing.T) {
	e := newEnv(10, 10)
	var a, b, c scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/"}`), &a)
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/","keyboardAllPages":true}`), &b)
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/","keyboardAllPages":true}`), &c)
	if a.ID == b.ID {
		t.Error("all-pages request got the sample scan from the cooldown")
	}
	if b.ID != c.ID {
		t.Error("same options again must come from the cooldown")
	}
}

// Spec: 08-api ScanStatus — the status reports how many pages got a keyboard result.
func TestStatusKeyboardPagesProbed(t *testing.T) {
	e := newEnv(3, 3)
	id := runScan(t, e)
	e.st.Update(id, func(s *scan.Scan) { s.KeyboardPages = []string{"https://shop.example/", "https://shop.example/x"} })
	var st scanStatus
	decode(t, e.do("GET", "/api/scans/"+id, ""), &st)
	if st.KeyboardPagesProbed != 2 {
		t.Errorf("keyboardPagesProbed = %d", st.KeyboardPagesProbed)
	}
}

// Spec: F8, A3-F — the findings JSON carries the detail fields and the fix (origin template).
func TestFindingsDetailFields(t *testing.T) {
	e := newEnv(3, 3)
	id := runScan(t, e)
	e.st.Update(id, func(s *scan.Scan) {
		s.Findings = []scan.Finding{{ID: id + "-A3-1", RuleID: "A3", Severity: rules.Critical, URL: "https://shop.example/",
			Selector: "#plz", Snippet: `<input id="plz">`, Sub: "placeholder-only", SummaryDe: "s", ExplanationDe: "e",
			Fix: &rules.Fix{TextDe: "t", Code: "c"}}}
	})
	var out struct {
		Findings []map[string]any `json:"findings"`
	}
	decode(t, e.do("GET", "/api/scans/"+id+"/findings", ""), &out)
	if len(out.Findings) != 1 {
		t.Fatalf("findings = %v", out.Findings)
	}
	f := out.Findings[0]
	fix, _ := f["fix"].(map[string]any)
	if fix["origin"] != "template" || fix["textDe"] != "t" || fix["code"] != "c" || f["explanationDe"] != "e" ||
		f["selector"] != "#plz" || f["snippet"] != `<input id="plz">` || f["sub"] != "placeholder-only" || f["hasCrop"] != false {
		t.Errorf("finding JSON = %v", f)
	}
	if _, has := fix["noteDe"]; has {
		t.Errorf("empty note must be omitted: %v", fix)
	}
}

// Spec: F8 — the crop of a finding is served as JPEG; no box, unknown finding or scan → 404 (Review Focus 3).
func TestFindingCrop(t *testing.T) {
	e := newEnv(3, 3)
	id := runScan(t, e)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 200, 200)), nil); err != nil {
		t.Fatal(err)
	}
	e.st.Update(id, func(s *scan.Scan) {
		s.Shots = []scan.Shot{{URL: "https://shop.example/", Image: buf.Bytes(), Width: 200, Height: 200, ViewportWidth: 200}}
		s.Findings = []scan.Finding{
			{ID: "f1", RuleID: "A3", URL: "https://shop.example/", Position: "element", Box: &scan.Box{X: 10, Y: 10, Width: 50, Height: 20}},
			{ID: "f2", RuleID: "A3", URL: "https://shop.example/"},
		}
	})
	rec := e.do("GET", "/api/scans/"+id+"/findings/f1/crop.jpg", "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("crop: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if _, err := jpeg.Decode(rec.Body); err != nil {
		t.Errorf("crop is not a JPEG: %v", err)
	}
	var out struct {
		Findings []map[string]any `json:"findings"`
	}
	decode(t, e.do("GET", "/api/scans/"+id+"/findings", ""), &out)
	if out.Findings[0]["hasCrop"] != true || out.Findings[1]["hasCrop"] != false {
		t.Errorf("hasCrop = %v / %v", out.Findings[0]["hasCrop"], out.Findings[1]["hasCrop"])
	}
	for _, p := range []string{"/api/scans/" + id + "/findings/f2/crop.jpg", "/api/scans/" + id + "/findings/nope/crop.jpg", "/api/scans/nope/findings/f1/crop.jpg"} {
		if c := e.do("GET", p, "").Code; c != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", p, c)
		}
	}
}

// Spec: F8, RP-12 — crops of a finished scan are computed once and then served from the cache.
func TestFindingCropCached(t *testing.T) {
	e := newEnv(3, 3)
	id := runScan(t, e)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 200, 200)), nil); err != nil {
		t.Fatal(err)
	}
	e.st.Update(id, func(s *scan.Scan) {
		s.Shots = []scan.Shot{{URL: "https://shop.example/", Image: buf.Bytes(), Width: 200, Height: 200, ViewportWidth: 200}}
		s.Findings = []scan.Finding{{ID: "f1", RuleID: "A3", URL: "https://shop.example/", Position: "element", Box: &scan.Box{X: 10, Y: 10, Width: 50, Height: 20}}}
	})
	if c := e.do("GET", "/api/scans/"+id+"/findings/f1/crop.jpg", "").Code; c != 200 {
		t.Fatalf("first: %d", c)
	}
	e.st.Update(id, func(s *scan.Scan) { s.Shots[0].Image = []byte("broken") }) // a second decode would fail
	if c := e.do("GET", "/api/scans/"+id+"/findings/f1/crop.jpg", "").Code; c != 200 {
		t.Errorf("second request decoded again: %d", c)
	}
}

// Spec: FX-1b, FX-1c, FX-2a — findings JSON carries the template with params and "after"; after.jpg serves the
// preview crop; findings without preview have no after crop.
func TestFindingsFixTemplateAndAfter(t *testing.T) {
	e := newEnv(3, 3)
	id := runScan(t, e)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 200, 200)), nil); err != nil {
		t.Fatal(err)
	}
	tpl := &rules.FixTemplate{TextDe: "Text {{alt}}", Code: `alt="{{alt}}"`, After: `<img alt="{{alt}}">`,
		Params: []rules.FixParam{{Name: "alt", Kind: "text", LabelDe: "Alternativtext", Value: "Tee", Check: "alt"}}}
	box := &scan.Box{X: 10, Y: 10, Width: 50, Height: 20}
	e.st.Update(id, func(s *scan.Scan) {
		s.Shots = []scan.Shot{{URL: "https://shop.example/", Image: buf.Bytes(), AfterImage: buf.Bytes(), Width: 200, Height: 200, ViewportWidth: 200}}
		s.Findings = []scan.Finding{
			{ID: "f1", RuleID: "A2", URL: "https://shop.example/", Position: "element", Box: box, AfterBox: box,
				Fix: &rules.Fix{TextDe: "Text Tee", Code: `alt="Tee"`, After: `<img alt="Tee">`, Template: tpl}},
			{ID: "f2", RuleID: "A2", URL: "https://shop.example/", Position: "element", Box: box},
		}
	})
	var out struct {
		Findings []struct {
			HasAfterCrop bool `json:"hasAfterCrop"`
			Fix          *struct {
				After    string `json:"after"`
				Template *struct {
					Code   string `json:"code"`
					Params []struct {
						Name, Kind, Value, Check string
					} `json:"params"`
				} `json:"template"`
			} `json:"fix"`
		} `json:"findings"`
	}
	decode(t, e.do("GET", "/api/scans/"+id+"/findings", ""), &out)
	f := out.Findings[0]
	if !f.HasAfterCrop || out.Findings[1].HasAfterCrop || f.Fix == nil || f.Fix.After != `<img alt="Tee">` ||
		f.Fix.Template == nil || f.Fix.Template.Code != `alt="{{alt}}"` || len(f.Fix.Template.Params) != 1 ||
		f.Fix.Template.Params[0].Check != "alt" {
		t.Fatalf("findings = %+v", out.Findings)
	}
	if rec := e.do("GET", "/api/scans/"+id+"/findings/f1/after.jpg", ""); rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("after.jpg: %d", rec.Code)
	}
	if c := e.do("GET", "/api/scans/"+id+"/findings/f2/after.jpg", "").Code; c != http.StatusNotFound {
		t.Errorf("after.jpg without preview: %d", c)
	}
}
