package fieldtest

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Review is the manual review of one result (T-4c). Verdict per finding: "tp" (real defect), "fp" (false alarm),
// "" (not reviewed). Missed per rule: "" (not checked), "none" (checked, nothing missed) or a short description of a
// missed defect.
type Review struct {
	Reviewer string          `json:"reviewer"`
	Date     string          `json:"date"`
	Findings []FindingReview `json:"findings"`
	Rules    []RuleReview    `json:"rules"`
	Notes    string          `json:"notes"`
}

type FindingReview struct {
	ID       string `json:"id"`
	Rule     string `json:"rule"`
	Sub      string `json:"sub,omitempty"`
	URL      string `json:"url"`
	Selector string `json:"selector,omitempty"`
	Verdict  string `json:"verdict"`
}

type RuleReview struct {
	Rule   string `json:"rule"`
	State  string `json:"state"`
	Missed string `json:"missed"`
}

// NewReview is the empty review file written next to a result.
func NewReview(r Result) Review {
	rv := Review{Findings: []FindingReview{}, Rules: []RuleReview{}}
	for _, f := range r.Findings {
		rv.Findings = append(rv.Findings, FindingReview{ID: f.ID, Rule: f.Rule, Sub: f.Sub, URL: f.URL, Selector: f.Selector})
	}
	for _, o := range r.Rules {
		rv.Rules = append(rv.Rules, RuleReview{Rule: o.ID, State: o.State})
	}
	return rv
}

// Validate reports review entries that are not one of the allowed values.
func (rv Review) Validate() error {
	var bad []string
	for _, f := range rv.Findings {
		if f.Verdict != "" && f.Verdict != "tp" && f.Verdict != "fp" {
			bad = append(bad, fmt.Sprintf("finding %s: verdict %q (tp, fp or empty)", f.ID, f.Verdict))
		}
	}
	reviewed := false
	for _, f := range rv.Findings {
		reviewed = reviewed || f.Verdict != ""
	}
	for _, r := range rv.Rules {
		reviewed = reviewed || r.Missed != ""
	}
	if reviewed && (strings.TrimSpace(rv.Reviewer) == "" || strings.TrimSpace(rv.Date) == "") {
		bad = append(bad, "reviewer and date are required once something is reviewed (T-4c)")
	}
	if len(bad) > 0 {
		return fmt.Errorf("%s", strings.Join(bad, "; "))
	}
	return nil
}

// Pair is one result with its review (nil = not reviewed yet).
type Pair struct {
	Result Result
	Review *Review
}

// RuleMetric is one rule on real shops (T-4d).
type RuleMetric struct {
	Rule          string
	Scans         int // scans in which the rule ran
	NotAssessable int
	Deterministic int // decided without the AI (D-7)
	Decided       int // passed or failed
	Findings      int
	TP, FP        int
	Checked       int // rule reviews with a "missed" answer
	Missed        int // of those, reports of a missed defect
}

// Precision is TP/(TP+FP); ok is false when no finding was reviewed.
func (m RuleMetric) Precision() (float64, bool) {
	if m.TP+m.FP == 0 {
		return 0, false
	}
	return float64(m.TP) / float64(m.TP+m.FP), true
}

// ScanMetric covers all scans (T-4d).
type ScanMetric struct {
	Scans, Done, Incomplete, Blocked, Failed, Crashed int
	MedianRuntimeSec                                  float64
	MeanPages                                         float64
	// C-5: keyboard probes
	ProbedPages  int
	MeanProbeSec float64
	MaxProbeSec  float64
	ProbeShare   float64 // probe time / total runtime over all scans
	// C-7a: mean seconds per crawled page and phase; Other = runtime not spent in a page phase (waits, rules, robots)
	PhasePages int
	Phase      Phases
	OtherShare float64
}

// Metrics aggregates results and reviews.
func Metrics(pairs []Pair) ([]RuleMetric, ScanMetric) {
	byRule := map[string]*RuleMetric{}
	get := func(id string) *RuleMetric {
		if byRule[id] == nil {
			byRule[id] = &RuleMetric{Rule: id}
		}
		return byRule[id]
	}
	var sm ScanMetric
	var runtimes []float64
	pages := 0
	var probeSum, totalRun float64
	for _, p := range pairs {
		r := p.Result
		sm.Scans++
		switch {
		case r.Crashed:
			sm.Crashed++
		case r.Status == "done":
			sm.Done++
		case r.Status == "incomplete":
			sm.Incomplete++
		case r.Status == "blocked":
			sm.Blocked++
		default:
			sm.Failed++
		}
		runtimes = append(runtimes, r.RuntimeSec)
		pages += r.PagesScanned
		totalRun += r.RuntimeSec
		for _, ph := range r.Phases {
			sm.PhasePages++
			sm.Phase.Load += ph.Load
			sm.Phase.Settle += ph.Settle
			sm.Phase.DOM += ph.DOM
			sm.Phase.Axe += ph.Axe
			sm.Phase.Probe += ph.Probe
		}
		for _, d := range r.ProbeSec {
			sm.ProbedPages++
			probeSum += d
			sm.MaxProbeSec = math.Max(sm.MaxProbeSec, d)
		}
		for _, o := range r.Rules {
			m := get(o.ID)
			m.Scans++
			switch o.State {
			case "not_assessable":
				m.NotAssessable++
			case "passed", "failed":
				m.Decided++
				if o.DecidedBy != "ai" {
					m.Deterministic++
				}
			}
		}
		for _, f := range r.Findings {
			get(f.Rule).Findings++
		}
		if p.Review == nil {
			continue
		}
		for _, f := range p.Review.Findings {
			switch f.Verdict {
			case "tp":
				get(f.Rule).TP++
			case "fp":
				get(f.Rule).FP++
			}
		}
		for _, rr := range p.Review.Rules {
			if rr.Missed == "" {
				continue
			}
			m := get(rr.Rule)
			m.Checked++
			if !strings.EqualFold(strings.TrimSpace(rr.Missed), "none") {
				m.Missed++
			}
		}
	}
	if sm.Scans > 0 {
		sort.Float64s(runtimes)
		mid := len(runtimes) / 2
		sm.MedianRuntimeSec = runtimes[mid]
		if len(runtimes)%2 == 0 {
			sm.MedianRuntimeSec = (runtimes[mid-1] + runtimes[mid]) / 2
		}
		sm.MeanPages = float64(pages) / float64(sm.Scans)
	}
	if sm.ProbedPages > 0 {
		sm.MeanProbeSec = probeSum / float64(sm.ProbedPages)
	}
	if totalRun > 0 {
		sm.ProbeShare = probeSum / totalRun
		p := sm.Phase
		sm.OtherShare = math.Max(0, 1-(p.Load+p.Settle+p.DOM+p.Axe+p.Probe)/totalRun)
	}
	if n := float64(sm.PhasePages); n > 0 {
		sm.Phase = Phases{Load: sm.Phase.Load / n, Settle: sm.Phase.Settle / n, DOM: sm.Phase.DOM / n, Axe: sm.Phase.Axe / n, Probe: sm.Phase.Probe / n}
	}
	var out []RuleMetric
	for _, m := range byRule {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rule < out[j].Rule })
	return out, sm
}

func pct(n, d int) string {
	if d == 0 {
		return "–"
	}
	return fmt.Sprintf("%d %%", int(math.Round(100*float64(n)/float64(d))))
}

// Markdown renders the metrics as tables. It contains no shop URL or name, so it may be shared (T-4a).
func Markdown(rules []RuleMetric, sm ScanMetric) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Field test: scans\n\n| Scans | done | incomplete | blocked | failed | crashed | median runtime | mean pages |\n|---|---|---|---|---|---|---|---|\n")
	fmt.Fprintf(&b, "| %d | %d | %d (%s) | %d (%s) | %d | %d | %.0f s | %.1f |\n\n", sm.Scans, sm.Done, sm.Incomplete,
		pct(sm.Incomplete, sm.Scans), sm.Blocked, pct(sm.Blocked, sm.Scans), sm.Failed, sm.Crashed, sm.MedianRuntimeSec, sm.MeanPages)
	fmt.Fprintf(&b, "Keyboard probes (C-5): %d pages, mean %.1f s, max %.1f s, %d %% of the total runtime.\n\n",
		sm.ProbedPages, sm.MeanProbeSec, sm.MaxProbeSec, int(math.Round(100*sm.ProbeShare)))
	if sm.PhasePages > 0 {
		p := sm.Phase
		fmt.Fprintf(&b, "Crawl phases (C-7a), mean per page over %d pages: load %.1f s, settle %.1f s, DOM %.1f s, axe %.1f s, probe %.1f s; %d %% of the runtime outside page phases.\n\n",
			sm.PhasePages, p.Load, p.Settle, p.DOM, p.Axe, p.Probe, int(math.Round(100*sm.OtherShare)))
	}
	b.WriteString("## Field test: rules\n\n| Rule | scans | not assessable | decided without AI | findings | reviewed | precision | missed (checked) |\n|---|---|---|---|---|---|---|---|\n")
	for _, m := range rules {
		prec := "–"
		if p, ok := m.Precision(); ok {
			prec = fmt.Sprintf("%d %%", int(math.Round(100*p)))
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %d | %d | %s | %d (%d) |\n", m.Rule, m.Scans, pct(m.NotAssessable, m.Scans),
			pct(m.Deterministic, m.Decided), m.Findings, m.TP+m.FP, prec, m.Missed, m.Checked)
	}
	return b.String()
}
