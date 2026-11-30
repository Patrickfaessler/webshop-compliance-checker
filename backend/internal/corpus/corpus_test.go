// Package corpus runs every case in testcorpus/cases against the rules and compares the
// result with expected.json. Spec: specs/09-testing.md (T-1, T-2), testcorpus/README.md.
//
// Pages are rendered in a real headless browser (so axe-core runs) when one is installed;
// cases whose rules need axe are skipped otherwise.
package corpus

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/a1"
	"compliancechecker/internal/rules/a2"
	"compliancechecker/internal/rules/a3"
	"compliancechecker/internal/rules/a4"
	"compliancechecker/internal/rules/a5"
	"compliancechecker/internal/rules/a6"
	"compliancechecker/internal/rules/a7"
	"compliancechecker/internal/rules/r1"
	"compliancechecker/internal/rules/r2"
	"compliancechecker/internal/rules/r5"
)

const casesDir = "../../../testcorpus/cases"

type expected struct {
	Spec   []string          `json:"spec"`
	Kind   string            `json:"kind"` // "defect" or "clean"
	Expect map[string]string `json:"expect"`
	// NoteNotContains: rule ID → text the rule's NoteDe must not contain (a wrong note is a false alarm too).
	NoteNotContains map[string]string `json:"noteNotContains"`
	// NoteContains: rule ID → text the rule's NoteDe must contain (e.g. why a rule is not assessable).
	NoteContains map[string]string `json:"noteContains"`
	// Pending marks a case written before its fix (T-4e, red first): a mismatch is logged, not failed, and a
	// pending case that already matches fails so the marker gets removed together with the fix.
	Pending string `json:"pending"`
}

// allRules lists the rules the corpus can run. Add each new rule here.
func allRules() map[string]rules.Rule {
	list := []rules.Rule{a1.New(), a2.New(), a3.New(), a4.New(), a5.New(), a6.New(), a7.New(), r1.New(), r2.New(), r5.New()}
	m := make(map[string]rules.Rule, len(list))
	for _, r := range list {
		m[r.Meta().ID] = r
	}
	return m
}

// needsBrowser lists rules that cannot be judged without a browser (axe-core run or keyboard probe, A5).
var needsBrowser = map[string]bool{"A1": true, "A2": true, "A3": true, "A5": true, "A7": true}

type stats struct{ planted, found, clean, falseAlarms int }

func TestCorpus(t *testing.T) {
	entries, err := os.ReadDir(casesDir)
	if err != nil {
		t.Fatalf("cannot read corpus: %v", err)
	}
	rs := allRules()
	perRule := map[string]*stats{}

	var sess *crawler.Session
	if _, err := crawler.FindBrowser(""); err == nil {
		// One session serves every corpus case (~1.7 s each), so the budget must cover all of them,
		// with headroom for parallel browser-test packages in `go test ./...`.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if s, err := (&crawler.Crawler{}).Open(ctx); err == nil {
			sess = s
			defer s.Close()
		} else {
			t.Logf("browser cannot start, axe-based cases are skipped: %v", err)
		}
	} else {
		t.Log("no browser installed, axe-based cases are skipped")
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(casesDir, e.Name())
		t.Run(e.Name(), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, "expected.json"))
			if err != nil {
				t.Fatalf("missing expected.json: %v", err)
			}
			var exp expected
			if err := json.Unmarshal(raw, &exp); err != nil {
				t.Fatalf("bad expected.json: %v", err)
			}
			for id := range exp.Expect {
				if needsBrowser[id] && sess == nil {
					t.Skip("needs a browser for axe-core")
				}
			}
			in := loadPages(t, dir, sess)

			for id, want := range exp.Expect {
				r, ok := rs[id]
				if !ok {
					t.Errorf("rule %s is expected by the case but not registered in the corpus runner", id)
					continue
				}
				res, err := r.Check(context.Background(), in)
				if err != nil {
					t.Errorf("%s: %v", id, err)
					continue
				}
				// Spec: A1-F…A6-F — every finding carries a fix with a German text.
				for _, f := range res.Findings {
					if f.Fix == nil || f.Fix.TextDe == "" {
						t.Errorf("%s: finding %s (%s) has no fix", id, f.Selector, f.Sub)
					}
				}
				st := perRule[id]
				if st == nil {
					st = &stats{}
					perRule[id] = st
				}
				switch exp.Kind {
				case "defect":
					st.planted++
					if res.State == rules.Failed {
						st.found++
					}
				case "clean":
					st.clean++
					if res.State == rules.Failed {
						st.falseAlarms++
					}
				}
				var bad []string
				if string(res.State) != want {
					bad = append(bad, fmt.Sprintf("%s: state = %s, want %s (spec %v, findings %+v)", id, res.State, want, exp.Spec, res.Findings))
				}
				if want := exp.NoteContains[id]; want != "" && !strings.Contains(res.NoteDe, want) {
					bad = append(bad, fmt.Sprintf("%s: note %q lacks %q", id, res.NoteDe, want))
				}
				if no := exp.NoteNotContains[id]; no != "" && strings.Contains(res.NoteDe, no) {
					bad = append(bad, fmt.Sprintf("%s: note %q contains %q", id, res.NoteDe, no))
				}
				switch {
				case exp.Pending != "" && len(bad) > 0:
					t.Logf("pending (%s): %s", exp.Pending, strings.Join(bad, "; "))
				case exp.Pending != "":
					t.Errorf("%s: case passes now, remove \"pending\": %q from expected.json", id, exp.Pending)
				default:
					for _, b := range bad {
						t.Error(b)
					}
				}
			}
		})
	}

	ids := make([]string, 0, len(perRule))
	for id := range perRule {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		s := perRule[id]
		t.Logf("%s: recall %d/%d, false alarms %d/%d", id, s.found, s.planted, s.falseAlarms, s.clean)
	}
}

func loadPages(t *testing.T, dir string, sess *crawler.Session) rules.Input {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.html"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	var in rules.Input
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		url := "file:///corpus/" + filepath.Base(f) // a real path, so relative links between case pages resolve
		if sess == nil {
			in.Pages = append(in.Pages, rules.Page{URL: url, HTML: string(b)})
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		page, err := sess.AnalyzeHTML(ctx, url, string(b), 20*time.Second)
		cancel()
		if err != nil {
			t.Fatalf("rendering %s: %v", f, err)
		}
		in.Pages = append(in.Pages, page)
	}
	return in
}

// Spec: F8 — every rule has a German explanation for the finding detail.
func TestMetaHasExplanation(t *testing.T) {
	for id, r := range allRules() {
		if r.Meta().ExplanationDe == "" {
			t.Errorf("%s: no ExplanationDe", id)
		}
	}
}
