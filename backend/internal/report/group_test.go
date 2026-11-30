package report

import (
	"strings"
	"testing"

	"compliancechecker/internal/scan"
)

// Spec: RP-14 — the same element on several pages is one card listing the pages; counts show elements and findings;
// JSON keeps every finding with its group.
func TestHTMLGroupsRepeatedElements(t *testing.T) {
	sc := finished()
	base := sc.Findings[0]
	sc.Findings = nil
	for i := 0; i < 7; i++ {
		f := base
		f.ID = "g" + string(rune('0'+i))
		f.URL = "https://shop.example/seite-" + string(rune('a'+i))
		f.Selector, f.Snippet, f.RuleID, f.Sub = "#search", `<input id="search">`, "A3", "placeholder-only"
		sc.Findings = append(sc.Findings, f)
	}
	single := base
	single.ID, single.Selector = "s1", "#other"
	sc.Findings = append(sc.Findings, single)
	scan.AssignGroups(sc.Findings, nil)
	r, err := Build(sc, nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := r.HTML()
	s := string(doc)
	if n := strings.Count(s, `class="card"`); n != 2 {
		t.Errorf("cards = %d, want 2", n)
	}
	for _, want := range []string{"Gefundene Probleme (2 Elemente, 8 Fundstellen)", "Gleiches Element auf 7 Seiten", "2 weitere Seiten", "seite-g"} {
		if !strings.Contains(s, want) {
			t.Errorf("HTML lacks %q", want)
		}
	}
	js, _ := r.JSON()
	if strings.Count(string(js), `"group": "g0"`) != 7 {
		t.Errorf("JSON must keep all 7 group members")
	}
	if _, err := r.PDF(PDFOptions{}); err != nil {
		t.Errorf("pdf: %v", err)
	}
}
