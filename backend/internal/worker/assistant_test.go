package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"reflect"
	"strings"
	"testing"
	"time"

	"compliancechecker/internal/assistant"
	"compliancechecker/internal/crawler"
	"compliancechecker/internal/llm"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/a2"
	"compliancechecker/internal/rules/a6"
	"compliancechecker/internal/scan"
)

const aiShop = `<html><body><img src="/m.jpg" alt="Bild"><a href="/x">Hier klicken</a></body></html>`

// mismatchAll answers every item with "mismatch", quoting its text.
func mismatchAll(req llm.Request) (string, error) {
	var d struct {
		Items []struct{ ID, Text string } `json:"items"`
	}
	json.Unmarshal([]byte(req.Data), &d)
	var hs []map[string]string
	for _, it := range d.Items {
		hs = append(hs, map[string]string{"item": it.ID, "verdict": "mismatch", "quote": it.Text, "reason_de": "passt nicht"})
	}
	b, _ := json.Marshal(map[string]any{"hints": hs})
	return string(b), nil
}

type fakeCropper struct {
	pages   []string
	targets map[string][]crawler.Target
	hang    bool // block until the crop budget ends (AI-4c)
}

func (f *fakeCropper) Crops(ctx context.Context, pages []string, targets map[string][]crawler.Target) map[string][]byte {
	f.pages, f.targets = pages, targets
	if f.hang {
		<-ctx.Done()
		return nil
	}
	out := map[string][]byte{}
	for _, p := range pages {
		for _, tg := range targets[p] {
			out[CropKey(p, tg.Selector)] = []byte{0xff, 0xd8}
		}
	}
	return out
}

// clearFiles: robots.txt and ai.txt fetched, no reservation (I1 "kein Vorbehalt"), so content may be sent (AI-4e).
var clearFiles = rules.SiteFiles{Fetched: true, RobotsStatus: 200, RobotsTxt: "User-agent: *\nAllow: /\n", TDMRepStatus: 404}

func runAI(t *testing.T, on bool, c llm.Client, cr Cropper, files *rules.SiteFiles) scan.Scan {
	t.Helper()
	r, st := aiRunner(t, on, c, cr, files)
	r.Run(context.Background(), Job{ScanID: "s1"})
	s, _ := st.Get("s1")
	return s
}

func aiRunner(t *testing.T, on bool, c llm.Client, cr Cropper, files *rules.SiteFiles) (*Runner, scan.Store) {
	t.Helper()
	var released []string
	src := fakeSource{pages: []rules.Page{page(aiShop)}}
	r, st := newRunner(src, &released)
	r.Rules = []rules.Rule{a6.New(), a2.New()}
	r.LLM, r.Cropper = c, cr
	if err := st.Create(scan.Scan{ID: "s1", Host: "shop.example", StartURL: "https://shop.example/",
		Areas: []string{"accessibility"}, Status: scan.Queued, AIAssistant: on}); err != nil {
		t.Fatal(err)
	}
	if files == nil {
		files = &clearFiles
	}
	r.Source = filesSource{src, *files}
	return r, st
}

type filesSource struct {
	fakeSource
	files rules.SiteFiles
}

func (f filesSource) Pages(ctx context.Context, u string, kb crawler.KeyboardOptions, p func(int, int)) (Crawled, error) {
	c, err := f.fakeSource.Pages(ctx, u, kb, p)
	c.Files = f.files
	return c, err
}

// Spec: AI-3a, AI-T2 — score, rule results and findings are the same with and without the assistant.
func TestAssistantDoesNotChangeResults(t *testing.T) {
	without := runAI(t, false, nil, nil, nil)
	f := &llm.Fake{Reply: mismatchAll}
	with := runAI(t, true, f, &fakeCropper{}, nil)

	if without.AI != nil {
		t.Errorf("AI report without the switch: %+v", without.AI)
	}
	if with.AI == nil || len(with.AI.Hints) == 0 {
		t.Fatalf("no hints with the assistant: %+v", with.AI)
	}
	if *with.Score != *without.Score || !reflect.DeepEqual(with.RuleResults, without.RuleResults) ||
		!reflect.DeepEqual(with.Findings, without.Findings) {
		t.Errorf("results changed:\nwith    %v %+v %+v\nwithout %v %+v %+v",
			*with.Score, with.RuleResults, with.Findings, *without.Score, without.RuleResults, without.Findings)
	}
}

// Spec: AI-4a, AI-4b — switch off or no client: no call, no report.
func TestAssistantOffOrNoKey(t *testing.T) {
	f := &llm.Fake{Reply: mismatchAll}
	if s := runAI(t, false, f, nil, nil); s.AI != nil || len(f.Calls) != 0 {
		t.Errorf("switch off: AI = %+v, calls = %d", s.AI, len(f.Calls))
	}
	if s := runAI(t, true, nil, nil, nil); s.AI != nil {
		t.Errorf("no key: AI = %+v", s.AI)
	}
}

// Spec: AI-5c — A2 pictures come from the cropper, per page.
func TestAssistantUsesCrops(t *testing.T) {
	cr := &fakeCropper{}
	f := &llm.Fake{Reply: mismatchAll}
	runAI(t, true, f, cr, nil)
	if !reflect.DeepEqual(cr.pages, []string{"https://shop.example/"}) {
		t.Errorf("cropped pages = %v", cr.pages)
	}
	var a2call bool
	for _, c := range f.Calls {
		if strings.HasPrefix(c.PromptVersion, "ai-a2/") && len(c.Images) == 1 {
			a2call = true
		}
	}
	if !a2call {
		t.Error("no AI-A2 call with the picture")
	}
}

// Spec: AI-4e — a TDM reservation in robots.txt: nothing is sent.
func TestAssistantReservedSite(t *testing.T) {
	f := &llm.Fake{Reply: mismatchAll}
	files := rules.SiteFiles{Fetched: true, RobotsStatus: 200, RobotsTxt: "User-agent: GPTBot\nDisallow: /\nUser-agent: CCBot\nDisallow: /\nUser-agent: ClaudeBot\nDisallow: /\nUser-agent: Google-Extended\nDisallow: /\n"}
	s := runAI(t, true, f, &fakeCropper{}, &files)
	if s.AI == nil || s.AI.NoteDe != assistant.NoteReserved || len(f.Calls) != 0 {
		t.Errorf("AI = %+v, calls = %d, want %q and no call", s.AI, len(f.Calls), assistant.NoteReserved)
	}
}

// Spec: AI-5c — crops are cut from the screenshot in device pixels and scaled to the max side.
func TestCropAll(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2000, 1000)) // device scale 2 for a 1000 CSS px page
	for y := 0; y < 1000; y++ {
		for x := 0; x < 2000; x++ {
			src.Set(x, y, color.White)
		}
	}
	for y := 200; y < 600; y++ { // element at CSS 100,100 size 600x200 is red
		for x := 200; x < 1400; x++ {
			src.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, src, nil)
	c := crawler.Capture{Image: buf.Bytes(), Width: 1000, Height: 500, Placements: []crawler.Placement{
		{Position: crawler.PosElement, Box: &crawler.Box{X: 100, Y: 100, Width: 600, Height: 200}},
		{Position: crawler.PosElement, Box: &crawler.Box{X: 0, Y: 0, Width: 1, Height: 1}}, // tracking pixel
		{Position: crawler.PosNotFound},
	}}
	got := cropAll(c, []string{"#big", "#pixel", "#gone"}, 512)
	if len(got) != 1 || got["#big"] == nil {
		t.Fatalf("crops = %d, want only #big", len(got))
	}
	img, err := jpeg.Decode(bytes.NewReader(got["#big"]))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 170 {
		t.Errorf("size = %v, want 512x170", b)
	}
	if r, g, _, _ := img.At(256, 85).RGBA(); r>>8 < 200 || g>>8 > 60 {
		t.Errorf("centre not red: %v", img.At(256, 85))
	}
}

// Spec: AI-5c — crop targets carry the image's opening tag, so the RP-3a element match runs.
func TestCropTargetsCarrySnippet(t *testing.T) {
	cr := &fakeCropper{}
	runAI(t, true, &llm.Fake{Reply: mismatchAll}, cr, nil)
	tg := cr.targets["https://shop.example/"]
	if len(tg) != 1 || !strings.HasPrefix(tg[0].Snippet, "<img ") || !strings.Contains(tg[0].Snippet, `alt="Bild"`) || tg[0].Match["alt"] != "Bild" {
		t.Errorf("crop targets = %+v, want the img opening tag as snippet", tg)
	}
}

// Spec: AI-4c — the crops have their own budget; they cannot use up the model time.
func TestCropsOwnBudget(t *testing.T) {
	f := &llm.Fake{Reply: mismatchAll}
	r, st := aiRunner(t, true, f, &fakeCropper{hang: true}, nil)
	r.AICropTimeout, r.AITimeout = 50*time.Millisecond, 5*time.Second
	r.Run(context.Background(), Job{ScanID: "s1"})
	s, _ := st.Get("s1")
	if s.AI == nil {
		t.Fatal("no AI report")
	}
	var a7, a2 *assistant.CheckStatus
	for i := range s.AI.Checks {
		switch s.AI.Checks[i].Check {
		case assistant.CheckA7:
			a7 = &s.AI.Checks[i]
		case assistant.CheckA2:
			a2 = &s.AI.Checks[i]
		}
	}
	if a7 == nil || a7.Checked == 0 {
		t.Errorf("AI-A7 = %+v, want checked after the crop budget ran out", a7)
	}
	if a2 == nil || a2.NotChecked != 1 {
		t.Errorf("AI-A2 = %+v, want the image not checked (no picture)", a2)
	}
}

// Spec: AI-4c — the finished result is stored before the assistant runs ("running").
func TestResultNotHeldBack(t *testing.T) {
	var seen scan.Scan
	var st scan.Store
	f := &llm.Fake{Reply: func(req llm.Request) (string, error) {
		if seen.ID == "" {
			seen, _ = st.Get("s1")
		}
		return mismatchAll(req)
	}}
	r, store := aiRunner(t, true, f, &fakeCropper{}, nil)
	st = store
	r.Run(context.Background(), Job{ScanID: "s1"})
	if seen.Status != scan.Done || seen.Score == nil || len(seen.RuleResults) == 0 {
		t.Errorf("during the AI call: status %q, score %v, %d results — want the finished result", seen.Status, seen.Score, len(seen.RuleResults))
	}
	if seen.AI == nil || seen.AI.Status != assistant.StatusRunning {
		t.Errorf("during the AI call: AI = %+v, want status running", seen.AI)
	}
	after, _ := st.Get("s1")
	if after.AI == nil || after.AI.Status != assistant.StatusDone || after.Status != scan.Done {
		t.Errorf("after: status %q, AI %+v", after.Status, after.AI)
	}
}

// Spec: AI-4e — reservation unknown (site files not fetched): nothing is sent.
func TestAssistantReservationUnknown(t *testing.T) {
	f := &llm.Fake{Reply: mismatchAll}
	s := runAI(t, true, f, &fakeCropper{}, &rules.SiteFiles{Fetched: false})
	if s.AI == nil || s.AI.NoteDe != assistant.NoteReservationUnknown || len(f.Calls) != 0 {
		t.Errorf("AI = %+v, calls = %d, want %q and no call", s.AI, len(f.Calls), assistant.NoteReservationUnknown)
	}
}

// Spec: AI-1d — the worker passes the scan's areas: an accessibility-only scan sends no legal text.
func TestAssistantFollowsAreas(t *testing.T) {
	f := &llm.Fake{Reply: mismatchAll}
	s := runAI(t, true, f, &fakeCropper{}, nil)
	for _, c := range f.Calls {
		if strings.HasPrefix(c.PromptVersion, "ai-r") {
			t.Errorf("accessibility-only scan sent %s", c.PromptVersion)
		}
	}
	for _, c := range s.AI.Checks {
		if strings.HasPrefix(c.Check, "AI-R") {
			t.Errorf("accessibility-only scan lists %s", c.Check)
		}
	}
}
