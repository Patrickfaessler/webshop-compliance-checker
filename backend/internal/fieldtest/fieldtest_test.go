package fieldtest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/a6"
	"compliancechecker/internal/scan"
	"compliancechecker/internal/worker"
)

// Spec: T-4a — the CSV list: header and comments skipped, http(s) only, no duplicates.
func TestParseList(t *testing.T) {
	shops, err := ParseList(strings.NewReader("url,system,lang,added\n# comment\nhttps://shop-a.example/,WooCommerce,de,2026-11-28\nhttps://b.example/de/\n"))
	if err != nil || len(shops) != 2 || shops[0].System != "WooCommerce" || shops[1].Lang != "" {
		t.Fatalf("shops = %+v, err %v", shops, err)
	}
	for _, bad := range []string{"ftp://x.example/\n", "https://a.example/\nhttps://www.a.example/\n", "nur text\n"} {
		if _, err := ParseList(strings.NewReader(bad)); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

// Spec: T-4b — file names from host and path.
func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.Shop-A.example/":   "shop-a-example",
		"https://b.example/de/shop?x=1": "b-example-de-shop",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%s) = %q, want %q", in, got, want)
		}
	}
}

type source struct {
	pages []rules.Page
	err   error
	panic bool
}

func (s source) Pages(context.Context, string, crawler.KeyboardOptions, func(int, int)) (worker.Crawled, error) {
	if s.panic {
		panic("boom")
	}
	return worker.Crawled{Pages: s.pages}, s.err
}

func runner(src worker.PageSource) *worker.Runner {
	return &worker.Runner{Store: scan.NewMemoryStore(), Source: src, Rules: []rules.Rule{a6.New()}, Timeout: time.Minute}
}

func allow(context.Context, string) error { return nil }

// Spec: T-4b, T-4d — a scan runs through the worker; outcome, findings and runtime land in the result.
func TestScan(t *testing.T) {
	src := source{pages: []rules.Page{{URL: "https://s.example/", HTML: `<html><body><p>Hallo</p></body></html>`}}}
	res, sc := Scan(context.Background(), runner(src), Shop{URL: "https://s.example/"}, allow, time.Now)
	if res.Status != "done" || sc.ID == "" || len(res.Rules) != 1 || res.Rules[0].State != "failed" || len(res.Findings) != 1 ||
		res.Findings[0].Rule != "A6" || res.Crashed {
		t.Fatalf("result = %+v", res)
	}
}

// Spec: T-4d, C-SSRF — a crash is recorded instead of ending the run; a forbidden URL is never scanned.
func TestScanCrashAndSSRF(t *testing.T) {
	res, _ := Scan(context.Background(), runner(source{panic: true}), Shop{URL: "https://s.example/"}, allow, time.Now)
	if !res.Crashed || res.Panic != "boom" || res.Status != "failed" {
		t.Errorf("crash: %+v", res)
	}
	called := false
	deny := func(context.Context, string) error { return errors.New("private address") }
	r := runner(source{err: errors.New("must not run")})
	r.Source = sourceFunc(func() { called = true })
	res, _ = Scan(context.Background(), r, Shop{URL: "http://10.0.0.1/"}, deny, time.Now)
	if called || res.Status != "failed" || !strings.Contains(res.ErrorDe, "private address") {
		t.Errorf("ssrf: called=%v %+v", called, res)
	}
}

type sourceFunc func()

func (f sourceFunc) Pages(context.Context, string, crawler.KeyboardOptions, func(int, int)) (worker.Crawled, error) {
	f()
	return worker.Crawled{}, nil
}

// Spec: T-4b, T-4c — one result per shop and day; the review file is created once and never overwritten.
func TestWriteAndLoad(t *testing.T) {
	out := t.TempDir()
	r := Result{Format: "fieldtest-result", Version: 1, Shop: Shop{URL: "https://s.example/"}, Date: "2026-11-28", Status: "done",
		Rules: []RuleOutcome{{ID: "A6", State: "failed", DecidedBy: "structural"}}, Findings: []FindingRef{{ID: "f1", Rule: "A6"}}}
	if ScannedOn(out, "2026-11-28", r.Shop.URL) {
		t.Fatal("nothing scanned yet")
	}
	if err := Write(out, r, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if !ScannedOn(out, "2026-11-28", r.Shop.URL) || ScannedOn(out, "2026-11-29", r.Shop.URL) {
		t.Error("ScannedOn per day")
	}
	rvPath := filepath.Join(out, "2026-11-28", "s-example.review.json")
	review := `{"reviewer":"PF","date":"2026-11-29","findings":[{"id":"f1","rule":"A6","verdict":"tp"}],"rules":[{"rule":"A6","missed":"none"}]}`
	if err := os.WriteFile(rvPath, []byte(review), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(out, r, nil); err != nil { // rescan the same day: review stays
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(rvPath); string(b) != review {
		t.Error("review was overwritten")
	}
	pairs, err := Load(out)
	if err != nil || len(pairs) != 1 || pairs[0].Review == nil || pairs[0].Review.Findings[0].Verdict != "tp" {
		t.Fatalf("pairs = %+v, err %v", pairs, err)
	}
	_ = os.WriteFile(rvPath, []byte(`{"reviewer":"PF","date":"x","findings":[{"id":"f1","verdict":"yes"}]}`), 0o644)
	if _, err := Load(out); err == nil {
		t.Error("invalid verdict must be an error")
	}
}

// Spec: T-4c — reviewer and date are required once anything is reviewed.
func TestReviewValidate(t *testing.T) {
	if err := (Review{Findings: []FindingReview{{Verdict: "fp"}}}).Validate(); err == nil {
		t.Error("missing reviewer must be an error")
	}
	if err := NewReview(Result{Findings: []FindingRef{{ID: "x"}}}).Validate(); err != nil {
		t.Errorf("empty review: %v", err)
	}
}

// Spec: T-4d — precision, not_assessable share, decided without AI, scan shares; the Markdown names no shop.
func TestMetrics(t *testing.T) {
	pairs := []Pair{
		{Result: Result{Shop: Shop{URL: "https://geheim-shop.example/"}, Status: "done", RuntimeSec: 30, PagesScanned: 10,
			Rules:    []RuleOutcome{{ID: "A1", State: "failed", DecidedBy: "structural"}, {ID: "R1", State: "not_assessable"}},
			Findings: []FindingRef{{ID: "1", Rule: "A1"}, {ID: "2", Rule: "A1"}, {ID: "3", Rule: "A1"}}},
			Review: &Review{Reviewer: "PF", Date: "d", Findings: []FindingReview{{Rule: "A1", Verdict: "tp"}, {Rule: "A1", Verdict: "tp"}, {Rule: "A1", Verdict: "fp"}},
				Rules: []RuleReview{{Rule: "A1", Missed: "none"}, {Rule: "R1", Missed: "Impressum im Footer übersehen"}}}},
		{Result: Result{Shop: Shop{URL: "https://zwei.example/"}, Status: "blocked", RuntimeSec: 2}},
		{Result: Result{Status: "failed", Crashed: true, RuntimeSec: 10, Rules: []RuleOutcome{{ID: "A1", State: "passed", DecidedBy: "ai"}}}},
	}
	rm, sm := Metrics(pairs)
	if sm.Scans != 3 || sm.Done != 1 || sm.Blocked != 1 || sm.Crashed != 1 || sm.MedianRuntimeSec != 10 {
		t.Errorf("scan metrics = %+v", sm)
	}
	a1 := rm[0]
	if p, ok := a1.Precision(); a1.Rule != "A1" || !ok || p < 0.66 || p > 0.67 || a1.Findings != 3 || a1.Deterministic != 1 || a1.Decided != 2 || a1.Checked != 1 || a1.Missed != 0 {
		t.Errorf("A1 = %+v", a1)
	}
	if r1 := rm[1]; r1.NotAssessable != 1 || r1.Missed != 1 {
		t.Errorf("R1 = %+v", r1)
	}
	md := Markdown(rm, sm)
	if strings.Contains(md, "geheim") || strings.Contains(md, "zwei.example") || !strings.Contains(md, "| A1 | 2 | 0 % | 50 % | 3 | 3 | 67 % | 0 (1) |") {
		t.Errorf("markdown:\n%s", md)
	}
}

// Spec: C-5 "measure first", T-4d — probe times of the crawled pages land in the result and the metrics.
func TestProbeTimes(t *testing.T) {
	src := source{pages: []rules.Page{
		{URL: "https://s.example/", HTML: `<html lang="de"></html>`, Keyboard: &rules.KeyboardReport{Duration: 2 * time.Second}},
		{URL: "https://s.example/b", HTML: `<html lang="de"></html>`},
		{URL: "https://s.example/c", HTML: `<html lang="de"></html>`, Keyboard: &rules.KeyboardReport{Duration: 4 * time.Second}},
	}}
	res, _ := Scan(context.Background(), runner(src), Shop{URL: "https://s.example/"}, allow, time.Now)
	if len(res.ProbeSec) != 2 || res.ProbeSec[0] != 2 || res.ProbeSec[1] != 4 {
		t.Fatalf("probeSec = %v", res.ProbeSec)
	}
	res.RuntimeSec = 12
	_, sm := Metrics([]Pair{{Result: res}})
	if sm.ProbedPages != 2 || sm.MeanProbeSec != 3 || sm.MaxProbeSec != 4 || sm.ProbeShare != 0.5 {
		t.Errorf("scan metrics = %+v", sm)
	}
	if md := Markdown(nil, sm); !strings.Contains(md, "Keyboard probes (C-5): 2 pages, mean 3.0 s, max 4.0 s, 50 %") {
		t.Errorf("markdown: %s", md)
	}
}

// Spec: C-7a — phase timing per page lands in the result and as means in the metrics.
func TestPhaseTiming(t *testing.T) {
	src := source{pages: []rules.Page{
		{URL: "https://s.example/", HTML: `<html lang="de"></html>`, Timing: rules.PageTiming{Load: time.Second, Axe: 3 * time.Second}},
		{URL: "https://s.example/b", HTML: `<html lang="de"></html>`, Timing: rules.PageTiming{Load: 3 * time.Second, Axe: time.Second}},
	}}
	res, _ := Scan(context.Background(), runner(src), Shop{URL: "https://s.example/"}, allow, time.Now)
	if len(res.Phases) != 2 || res.Phases[0].Axe != 3 {
		t.Fatalf("phases = %+v", res.Phases)
	}
	res.RuntimeSec = 10
	_, sm := Metrics([]Pair{{Result: res}})
	if sm.PhasePages != 2 || sm.Phase.Load != 2 || sm.Phase.Axe != 2 || sm.OtherShare < 0.199 || sm.OtherShare > 0.201 {
		t.Errorf("metrics = %+v", sm)
	}
	if md := Markdown(nil, sm); !strings.Contains(md, "load 2.0 s, settle 0.0 s, DOM 0.0 s, axe 2.0 s, probe 0.0 s; 20 %") {
		t.Errorf("markdown: %s", md)
	}
}

// Spec: T-4f — the replay matches findings by rule, URL and selector and counts false alarms gone, real defects
// kept or lost, new findings and the agreement with the reviewer's own verdict.
func TestCompare(t *testing.T) {
	shop := Shop{URL: "https://www.shop-a.example/"}
	base := Result{Shop: shop, Date: "2026-11-28",
		Rules: []RuleOutcome{{ID: "A4", State: "failed"}, {ID: "A5", State: "failed"}},
		Findings: []FindingRef{
			{Rule: "A4", URL: "https://www.shop-a.example/k/", Selector: "template h5"},
			{Rule: "A4", URL: "https://www.shop-a.example/", Selector: "html"},
			{Rule: "A5", URL: "https://www.shop-a.example/", Selector: "footer a"},
		}}
	rv := &Review{Reviewer: "r", Date: "2026-11-30", Findings: []FindingReview{
		{Rule: "A4", URL: "https://www.shop-a.example/k/", Selector: "template h5", Verdict: "fp"},
		{Rule: "A4", URL: "https://www.shop-a.example/", Selector: "html", Verdict: "tp"},
		{Rule: "A5", URL: "https://www.shop-a.example/", Selector: "footer a", Verdict: "fp"},
	}}
	other := Result{Shop: Shop{URL: "https://b.example/"}, Date: "2026-11-28"} // not reviewed: ignored
	older := Result{Shop: shop, Date: "2026-12-01", Findings: base.Findings}
	cur := Result{Shop: shop, Date: "2026-12-02",
		Rules: []RuleOutcome{{ID: "A4", State: "failed"}, {ID: "A5", State: "passed"}},
		Findings: []FindingRef{
			{Rule: "A4", URL: "https://www.shop-a.example/#top", Selector: "html"}, // same page, fragment ignored
			{Rule: "A4", URL: "https://www.shop-a.example/neu", Selector: "h3"},
		}}
	manual := map[string]Manual{"shop-a-example": {Rules: map[string]ManualRule{"A4": {State: "failed"}, "A5": {State: "passed"}}}}
	c := Compare([]Pair{{Result: base, Review: rv}, {Result: other}}, []Result{older, cur}, manual)
	if c.Shops != 1 || c.Missing != 0 || len(c.Rules) != 2 {
		t.Fatalf("comparison = %+v", c)
	}
	a4, a5 := c.Rules[0], c.Rules[1]
	if a4.FPGone != 1 || a4.TPKept != 1 || a4.TPLost != 0 || a4.New != 1 || a4.AgreeBefore != 1 || a4.AgreeAfter != 1 {
		t.Errorf("A4 = %+v", a4)
	}
	if a5.FPGone != 1 || a5.FPStill != 0 || a5.Compared != 1 || a5.AgreeBefore != 0 || a5.AgreeAfter != 1 {
		t.Errorf("A5 = %+v", a5)
	}
	md := CompareMarkdown(c)
	if strings.Contains(md, "shop-a") || !strings.Contains(md, "| A5 | 1 | 0 | 0 | 0 | 0 | 0/1 → 1/1 |") {
		t.Errorf("markdown:\n%s", md)
	}
	if c := Compare([]Pair{{Result: base, Review: rv}}, nil, nil); c.Missing != 1 || c.Shops != 0 {
		t.Errorf("missing shop: %+v", c)
	}
}

// Spec: T-4f — manual verdict files: only "done" files of the fieldtest-manual format count.
func TestLoadManual(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.manual.json", `{"format":"fieldtest-manual","slug":"a","status":"done","rules":{"A1":{"state":"failed","evidence":"x"}}}`)
	write("b.manual.json", `{"format":"fieldtest-manual","slug":"b","status":"blocked","rules":{}}`)
	m, err := LoadManual(dir)
	if err != nil || len(m) != 1 || m["a"].Rules["A1"].State != "failed" {
		t.Fatalf("manual = %+v, err %v", m, err)
	}
	if m, err := LoadManual(filepath.Join(dir, "none")); err != nil || len(m) != 0 {
		t.Errorf("missing dir: %+v, %v", m, err)
	}
}
