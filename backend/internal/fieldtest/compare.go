package fieldtest

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Manual is the reviewer's own blind verdict for one shop (T-4c phase 1, file <slug>.manual.json, format
// "fieldtest-manual"). Only the parts the replay needs are read.
type Manual struct {
	Format string                `json:"format"`
	Slug   string                `json:"slug"`
	Status string                `json:"status"` // "done" or "blocked"
	Rules  map[string]ManualRule `json:"rules"`
}

type ManualRule struct {
	State string `json:"state"`
}

// LoadManual reads every <slug>.manual.json in dir; a missing dir gives an empty map.
func LoadManual(dir string) (map[string]Manual, error) {
	out := map[string]Manual{}
	paths, err := filepath.Glob(filepath.Join(dir, "*.manual.json"))
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		var m Manual
		if err := readJSON(p, &m); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		if m.Format == "fieldtest-manual" && m.Status == "done" && m.Slug != "" {
			out[m.Slug] = m
		}
	}
	return out, nil
}

// RuleCompare is one rule in the replay (T-4f): how the findings of a new run relate to the reviewed baseline.
type RuleCompare struct {
	Rule string
	// FPGone: false alarms of the baseline that the new run no longer reports; FPStill: still reported.
	FPGone, FPStill int
	// TPKept: real defects still reported; TPLost: real defects the new run lost.
	TPKept, TPLost int
	// New: findings of the new run that the baseline did not have (not reviewed yet).
	New int
	// Agreement of the rule state with the reviewer's own verdict, before (baseline) and after (new run), over the
	// shops that have a manual verdict for the rule.
	Compared, AgreeBefore, AgreeAfter int
}

// Comparison is the whole replay.
type Comparison struct {
	Shops   int // reviewed shops found in both runs
	Missing int // reviewed shops without a new result
	Rules   []RuleCompare
}

// Compare matches a new run against the reviewed baseline (T-4f). Findings are matched by rule, page URL and
// selector; a shop is matched by its slug, the newest new result wins. manual may be nil.
func Compare(base []Pair, current []Result, manual map[string]Manual) Comparison {
	latest := map[string]Result{}
	for _, r := range current {
		s := Slug(r.Shop.URL)
		if old, ok := latest[s]; !ok || r.Date > old.Date || (r.Date == old.Date && r.StartedAt.After(old.StartedAt)) {
			latest[s] = r
		}
	}
	byRule := map[string]*RuleCompare{}
	get := func(id string) *RuleCompare {
		if byRule[id] == nil {
			byRule[id] = &RuleCompare{Rule: id}
		}
		return byRule[id]
	}
	var c Comparison
	for _, p := range base {
		if p.Review == nil {
			continue
		}
		slug := Slug(p.Result.Shop.URL)
		cur, ok := latest[slug]
		if !ok {
			c.Missing++
			continue
		}
		c.Shops++
		now := map[string]bool{}
		for _, f := range cur.Findings {
			now[findingKey(f.Rule, f.URL, f.Selector)] = true
		}
		before := map[string]bool{}
		for _, f := range p.Result.Findings {
			before[findingKey(f.Rule, f.URL, f.Selector)] = true
		}
		for _, f := range p.Review.Findings {
			k := findingKey(f.Rule, f.URL, f.Selector)
			m := get(f.Rule)
			switch {
			case f.Verdict == "fp" && now[k]:
				m.FPStill++
			case f.Verdict == "fp":
				m.FPGone++
			case f.Verdict == "tp" && now[k]:
				m.TPKept++
			case f.Verdict == "tp":
				m.TPLost++
			}
		}
		for _, f := range cur.Findings {
			if !before[findingKey(f.Rule, f.URL, f.Selector)] {
				get(f.Rule).New++
			}
		}
		man, hasManual := manual[slug]
		if !hasManual {
			continue
		}
		states := func(r Result) map[string]string {
			s := map[string]string{}
			for _, o := range r.Rules {
				s[o.ID] = o.State
			}
			return s
		}
		was, is := states(p.Result), states(cur)
		for id, mr := range man.Rules {
			if mr.State == "" || was[id] == "" || is[id] == "" {
				continue
			}
			m := get(id)
			m.Compared++
			if was[id] == mr.State {
				m.AgreeBefore++
			}
			if is[id] == mr.State {
				m.AgreeAfter++
			}
		}
	}
	for _, m := range byRule {
		c.Rules = append(c.Rules, *m)
	}
	sort.Slice(c.Rules, func(i, j int) bool { return c.Rules[i].Rule < c.Rules[j].Rule })
	return c
}

// findingKey identifies a finding across runs: rule, page URL without fragment and trailing slash, selector.
func findingKey(rule, raw, selector string) string {
	u := raw
	if p, err := url.Parse(raw); err == nil {
		p.Fragment = ""
		p.Host = strings.ToLower(p.Host)
		if len(p.Path) > 1 {
			p.Path = strings.TrimSuffix(p.Path, "/")
		}
		u = p.String()
	}
	return rule + "|" + u + "|" + strings.TrimSpace(selector)
}

// CompareMarkdown renders the replay. It contains no shop URL or name, so it may be shared (T-4a).
func CompareMarkdown(c Comparison) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Field test replay (T-4f)\n\n%d reviewed shops compared", c.Shops)
	if c.Missing > 0 {
		fmt.Fprintf(&b, ", %d without a new result", c.Missing)
	}
	b.WriteString(".\n\n| Rule | false alarms gone | false alarms still | real defects kept | real defects lost | new findings | state agrees with reviewer (before → after) |\n|---|---|---|---|---|---|---|\n")
	for _, m := range c.Rules {
		agree := "–"
		if m.Compared > 0 {
			agree = fmt.Sprintf("%d/%d → %d/%d", m.AgreeBefore, m.Compared, m.AgreeAfter, m.Compared)
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %s |\n", m.Rule, m.FPGone, m.FPStill, m.TPKept, m.TPLost, m.New, agree)
	}
	return b.String()
}

// ReviewedSlugs lists the shops that have a review with at least one answer under dir (for re-scanning exactly
// the reviewed shops).
func ReviewedSlugs(dir string) (map[string]bool, error) {
	pairs, err := Load(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, p := range pairs {
		if p.Review != nil {
			out[Slug(p.Result.Shop.URL)] = true
		}
	}
	return out, nil
}

// LoadResults reads every result under dir (reviews are ignored).
func LoadResults(dir string) ([]Result, error) {
	if _, err := os.Stat(dir); err != nil {
		return nil, err
	}
	pairs, err := Load(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, p.Result)
	}
	return out, nil
}
