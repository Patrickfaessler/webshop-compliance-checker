package worker

import (
	"context"
	"testing"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/scan"
)

// Spec: RP-1, RP-4 — pages with findings in crawl order, at most max pages.
func TestShotPlan(t *testing.T) {
	fs := []scan.Finding{{URL: "/b"}, {URL: "/a"}, {URL: "/b"}, {URL: "/c"}, {URL: "/x"}}
	plan := shotPlan(fs, []string{"/a", "/b", "/c", "/empty"}, 2)
	if len(plan) != 2 || plan[0].url != "/a" || plan[1].url != "/b" {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan[1].idx) != 2 || plan[1].idx[0] != 0 || plan[1].idx[1] != 2 {
		t.Fatalf("findings of /b = %v", plan[1].idx)
	}
	if got := shotPlan(fs, []string{"/a"}, 10); len(got) != 4 || got[3].url != "/x" {
		t.Fatalf("pages missing from the crawl order are appended: %+v", got)
	}
	if shotPlan(nil, []string{"/a"}, 10) != nil {
		t.Fatal("no findings, no shots")
	}
}

// Spec: RP-3 — placements are copied onto the findings.
func TestApplyPlacements(t *testing.T) {
	fs := []scan.Finding{{Selector: "#a"}, {Selector: "html"}, {Selector: "#b"}}
	applyPlacements(fs, []int{0, 2}, []crawler.Placement{
		{Position: crawler.PosElement, Box: &crawler.Box{X: 1, Y: 2, Width: 3, Height: 4}},
		{Position: crawler.PosNotFound},
	})
	if fs[0].Position != "element" || fs[0].Box == nil || fs[0].Box.Height != 4 {
		t.Errorf("finding 0 = %+v", fs[0])
	}
	if fs[1].Position != "" || fs[2].Position != "not_found" || fs[2].Box != nil {
		t.Errorf("findings = %+v", fs)
	}
}

type fakeAnnotator struct{ calls int }

func (f *fakeAnnotator) Annotate(_ context.Context, fs []scan.Finding, order []string) ([]scan.Shot, []scan.Finding) {
	f.calls++
	out := append([]scan.Finding(nil), fs...)
	for i := range out {
		out[i].Position = "page"
	}
	return []scan.Shot{{URL: order[0], Image: []byte{0xFF, 0xD8}, Width: 1280, Height: 900}}, out
}

// Spec: RP-1 — the runner annotates after the rules and stores shots and positions with the scan.
func TestRunAnnotates(t *testing.T) {
	var released []string
	r, st := newRunner(fakeSource{pages: []rules.Page{page("<html><body></body></html>")}}, &released)
	ann := &fakeAnnotator{}
	r.Annotator = ann
	seed(t, st, "accessibility")
	r.Run(context.Background(), Job{ScanID: "s1", ClientKey: "k"})
	s, _ := st.Get("s1")
	if ann.calls != 1 || len(s.Shots) != 1 || s.Shots[0].URL != "https://shop.example/" {
		t.Fatalf("calls=%d shots=%+v", ann.calls, s.Shots)
	}
	if len(s.Findings) != 1 || s.Findings[0].Position != "page" {
		t.Fatalf("findings = %+v", s.Findings)
	}

	// no findings: no capture at all
	r2, st2 := newRunner(fakeSource{pages: []rules.Page{page(`<html lang="de"></html>`)}}, &released)
	ann2 := &fakeAnnotator{}
	r2.Annotator = ann2
	seed(t, st2, "accessibility")
	r2.Run(context.Background(), Job{ScanID: "s1", ClientKey: "k"})
	if ann2.calls != 0 {
		t.Fatal("annotator called without findings")
	}
}

// Spec: RP-4 — captures stop once the screenshot budget of the scan is reached; those pages get no marks.
func TestCapturePagesBudget(t *testing.T) {
	fs := []scan.Finding{{URL: "/a", Selector: "#x", Snippet: "<p id=\"x\">"}, {URL: "/b", Selector: "#y"}, {URL: "/c", Selector: "#z"}}
	plan := shotPlan(fs, []string{"/a", "/b", "/c"}, MaxShotPages)
	var got []crawler.Target
	shots, out := capturePages(context.Background(), fs, plan, 25, func(url string, ts []crawler.Target) (crawler.Capture, error) {
		if url == "/a" {
			got = ts
		}
		return crawler.Capture{Image: make([]byte, 10), Placements: []crawler.Placement{{Position: crawler.PosElement, Box: &crawler.Box{}}}}, nil
	})
	if len(shots) != 2 || shots[1].URL != "/b" {
		t.Fatalf("shots = %d, want /a and /b within 25 bytes", len(shots))
	}
	if out[1].Position != "element" || out[2].Position != "" {
		t.Errorf("positions = %q, %q; the page over budget must stay without marks", out[1].Position, out[2].Position)
	}
	if fs[0].Position != "" {
		t.Error("input findings were modified")
	}
	// Spec: RP-3a — the snippet travels with the selector to the capture
	if len(got) != 1 || got[0].Snippet != "<p id=\"x\">" {
		t.Errorf("targets = %+v", got)
	}
}

// Spec: FX-1c — previews are passed for at most MaxPreviews findings; the after box is kept for those only.
func TestCapturePagesPreviews(t *testing.T) {
	var fs []scan.Finding
	for i := 0; i < MaxPreviews+3; i++ {
		fs = append(fs, scan.Finding{URL: "u", Selector: "#x", Fix: &rules.Fix{Preview: &rules.FixPreview{Kind: "style", Prop: "color", Value: "#000"}}})
	}
	fs = append(fs, scan.Finding{URL: "u", Selector: "#y"}) // no fix
	plan := shotPlan(fs, []string{"u"}, MaxShotPages)
	var got int
	shots, out := capturePages(context.Background(), fs, plan, 1<<20, func(_ string, ts []crawler.Target) (crawler.Capture, error) {
		c := crawler.Capture{Image: []byte{1}, AfterImage: []byte{2}, Width: 10, Height: 10}
		for _, tg := range ts {
			if tg.Preview != nil {
				got++
			}
			pl := crawler.Placement{Position: crawler.PosElement, Box: &crawler.Box{Width: 1, Height: 1}}
			c.Placements, c.AfterPlacements = append(c.Placements, pl), append(c.AfterPlacements, pl)
		}
		return c, nil
	})
	if got != MaxPreviews {
		t.Errorf("previews = %d, want %d", got, MaxPreviews)
	}
	if len(shots) != 1 || len(shots[0].AfterImage) == 0 {
		t.Fatalf("shots = %+v", shots)
	}
	withAfter := 0
	for _, f := range out {
		if f.AfterBox != nil {
			withAfter++
		}
	}
	if withAfter != MaxPreviews {
		t.Errorf("after boxes = %d, want %d", withAfter, MaxPreviews)
	}
}
