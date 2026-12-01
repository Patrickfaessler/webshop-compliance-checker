package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"regexp"
	"strings"
	"testing"
	"time"

	"compliancechecker/internal/assistant"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/scan"
)

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 200, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// visualScan has findings on two captured pages and one page without screenshot.
func visualScan(t *testing.T) scan.Scan {
	sc := finished()
	sc.Areas = []string{"accessibility"}
	sc.RuleResults = append(sc.RuleResults, scan.RuleResult{RuleID: "A1", State: rules.Failed, PagesAffected: 2})
	shot := testJPEG(t, 1280, 1600)
	sc.Shots = []scan.Shot{
		{URL: "https://shop.example/", Image: shot, Width: 1280, Height: 1600, ViewportWidth: 1280},
		{URL: "https://shop.example/produkt", Image: shot, Width: 1280, Height: 1600, ViewportWidth: 1280, Truncated: true},
	}
	box := func(x, y float64) *scan.Box { return &scan.Box{X: x, Y: y, Width: 200, Height: 30} }
	sc.Findings = []scan.Finding{
		{ID: "1", RuleID: "A1", Severity: rules.Warning, URL: "https://shop.example/", Selector: "p.price", Snippet: `<p class="price">`, SummaryDe: "Zu wenig Kontrast.", Position: "element", Box: box(100, 400)},
		{ID: "2", RuleID: "A6", Severity: rules.Notice, URL: "https://shop.example/", Selector: "html", Snippet: "<html>", Position: "page"},
		{ID: "3", RuleID: "A1", Severity: rules.Warning, URL: "https://shop.example/produkt", Selector: "#x", Snippet: `<script>alert("x")</script>`, Position: "element", Box: box(0, 0)},
		{ID: "4", RuleID: "A4", Severity: rules.Warning, URL: "https://shop.example/produkt", Selector: "#gone", Position: "hidden", Box: box(0, 0)},
		{ID: "5", RuleID: "A4", Severity: rules.Warning, URL: "https://shop.example/agb", Selector: "h3", Snippet: "<h3>"},
	}
	return sc
}

// Spec: RP-A2 — one section per page, one frame per visible element, numbers 1…n, links both ways, disclaimer twice.
func TestHTMLReportStructure(t *testing.T) {
	r, err := Build(visualScan(t), metas, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.HTML()
	if err != nil {
		t.Fatal(err)
	}
	h := string(b)
	if n := strings.Count(h, `class="page" id="p-`); n != 3 {
		t.Errorf("page sections = %d, want 3", n)
	}
	if n := strings.Count(h, `class="mark" id="m-`); n != 2 {
		t.Errorf("frames = %d, want 2", n)
	}
	for i := 1; i <= 5; i++ {
		if !strings.Contains(h, fmt.Sprintf(`id="f-%d"`, i)) {
			t.Errorf("card %d missing", i)
		}
	}
	if strings.Contains(h, `id="f-6"`) {
		t.Error("numbering has more cards than findings")
	}
	for _, n := range []int{1, 3} {
		if !strings.Contains(h, fmt.Sprintf(`id="m-%d" href="#f-%d"`, n, n)) || !strings.Contains(h, fmt.Sprintf(`href="#m-%d"`, n)) {
			t.Errorf("finding %d is not linked both ways", n)
		}
	}
	if strings.Count(h, scan.DisclaimerDe) != 2 {
		t.Error("disclaimer must appear at the top and at the end (N3)")
	}
	for _, want := range []string{"Betrifft die ganze Seite", "nicht sichtbar", "keinen Screenshot", "nur den oberen Teil",
		"Anteil bestandener automatischer Prüfungen", `lang="de"`, "Ausschnitt um Fundstelle 1"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(strings.ToLower(h), "konform ") && !strings.Contains(h, "keine Aussage über vollständige Konformität") {
		t.Error("score must not be called compliant (S-3)")
	}
}

// Spec: RP-A3, RP-5 — no script, no external resources, user text escaped.
func TestHTMLReportIsSafe(t *testing.T) {
	r, _ := Build(visualScan(t), metas, t0)
	b, err := r.HTML()
	if err != nil {
		t.Fatal(err)
	}
	h := string(b)
	if strings.Contains(strings.ToLower(h), "<script") {
		t.Fatal("report contains a script element (the snippet must be escaped)")
	}
	if !strings.Contains(h, "&lt;script&gt;") {
		t.Fatal("snippet not shown escaped")
	}
	if regexp.MustCompile(`(?i)(src|href)="(https?:)?//`).MatchString(h) {
		t.Fatal("report loads or links an external resource")
	}
	if regexp.MustCompile(`(?i)\son[a-z]+=`).MatchString(h) {
		t.Fatal("report contains an event handler attribute")
	}
	if !strings.Contains(h, `src="data:image/jpeg;base64,`) {
		t.Fatal("screenshot is not embedded")
	}
}

// Spec: RP-7 — frames are placed in percent of the screenshot.
func TestMarkPosition(t *testing.T) {
	m := markIn(Box{X: 128, Y: 400, Width: 256, Height: 80}, 1280, 1600)
	if want := "left:10.000%;top:25.000%;width:20.000%;height:5.000%"; string(m.Style) != want {
		t.Errorf("style = %s, want %s", m.Style, want)
	}
}

// Spec: RP-7 — the number badge is never cut off and judged on screen (300 px display width): inside a frame near
// the left edge that is badge-sized on screen, else below it, else above it, else inside.
func TestMarkBadgePlacement(t *testing.T) {
	cases := []struct {
		name string
		b    Box
		w, h float64
		want string
	}{
		{"away from the edge", Box{X: 200, Y: 50, Width: 100, Height: 30}, 1280, 800, ""},
		{"large frame at the edge", Box{X: 0, Y: 50, Width: 400, Height: 120}, 1280, 800, "in"},
		{"wide but flat on screen", Box{X: 32, Y: 0, Width: 1000, Height: 30}, 1064, 800, "below"},
		{"9 % from the edge, small on screen", Box{X: 115, Y: 50, Width: 300, Height: 30}, 1280, 800, "below"},
		// review #10: a 60x28 button passes a CSS-px check but is ~14x7 px on a 300 px wide display
		{"button at the edge", Box{X: 10, Y: 50, Width: 60, Height: 28}, 1280, 800, "below"},
		{"small frame at the edge", Box{X: 20, Y: 50, Width: 13, Height: 13}, 1280, 800, "below"},
		// review #10: no room below inside the image
		{"small frame at the bottom", Box{X: 20, Y: 780, Width: 13, Height: 13}, 1280, 800, "above"},
		{"no room below or above", Box{X: 0, Y: 2, Width: 20, Height: 20}, 300, 40, "in"},
		{"unknown image width", Box{X: 0, Y: 0, Width: 100, Height: 30}, 0, 800, ""},
	}
	for _, c := range cases {
		if got := markIn(c.b, c.w, c.h).Badge; got != c.want {
			t.Errorf("%s: badge = %q, want %q", c.name, got, c.want)
		}
	}
}

// Spec: RP-7 — the same placement holds inside a detail crop, where the frame usually has only 32 px of margin.
func TestCropBadgePlacement(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	cases := []struct {
		name string
		b    Box
		want string
	}{
		{"medium-wide element (crop margin 32 px of 364)", Box{X: 400, Y: 300, Width: 300, Height: 30}, "in"},
		{"wide element", Box{X: 100, Y: 300, Width: 1100, Height: 40}, "in"},
		{"small element in the middle", Box{X: 600, Y: 300, Width: 13, Height: 13}, ""},
		{"small element at the page edge", Box{X: 20, Y: 300, Width: 13, Height: 13}, "below"},
		// review #10: the crop is clamped to the screenshot, so there is no room below a frame at the page bottom
		{"small element at the page bottom", Box{X: 20, Y: 780, Width: 13, Height: 13}, "above"},
	}
	for _, c := range cases {
		_, m, ok := crop(img, c.b, 1280)
		if !ok {
			t.Fatalf("%s: no crop", c.name)
		}
		if m.Badge != c.want {
			t.Errorf("%s: badge = %q, want %q", c.name, m.Badge, c.want)
		}
	}
}

// Spec: RP-7 — the badge position reaches the HTML for both the screenshot frame and the crop frame.
func TestHTMLBadgeAttribute(t *testing.T) {
	r, err := Build(visualScan(t), metas, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.HTML()
	if err != nil {
		t.Fatal(err)
	}
	h := string(b)
	// finding 3 sits at the top-left corner (0,0, 200x30): on the 1280 px screenshot it is small on screen (badge below),
	// in its crop it is large enough (badge inside)
	if !strings.Contains(h, `id="m-3" href="#f-3" data-badge="below"`) {
		t.Error(`frame of finding 3: want data-badge="below"`)
	}
	card := h[strings.Index(h, `id="f-3"`):]
	card = card[:strings.Index(card, "</li>")]
	if !strings.Contains(card, `class="cropmark" data-badge="in"`) {
		t.Error(`crop of finding 3: want data-badge="in"`)
	}
}

// Spec: F13, RP-1 — JSON has positions and page sizes but no screenshot data.
func TestJSONHasPositionsNotImages(t *testing.T) {
	r, _ := Build(visualScan(t), metas, t0)
	b, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Version  int
		Findings []struct {
			Position string
			Box      *Box
		}
		Pages []map[string]any
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || got.Findings[0].Position != "element" || got.Findings[0].Box == nil || got.Findings[0].Box.Y != 400 {
		t.Fatalf("findings: %+v", got.Findings)
	}
	if len(got.Pages) != 2 || got.Pages[1]["truncated"] != true {
		t.Fatalf("pages: %v", got.Pages)
	}
	if _, has := got.Pages[0]["image"]; has || bytes.Contains(b, []byte("base64")) || len(b) > 10000 {
		t.Fatal("screenshots must not be in the JSON")
	}
}

// Spec: F14 — a report without findings still renders.
func TestHTMLReportWithoutFindings(t *testing.T) {
	sc := finished()
	sc.Findings = nil
	r, _ := Build(sc, metas, t0)
	b, err := r.HTML()
	if err != nil || !bytes.Contains(b, []byte("Es wurden keine Probleme gefunden.")) {
		t.Fatalf("err=%v", err)
	}
}

// Spec: RP-3 — "outside" covers below, left and right of the screenshot, so the note must not say "unterhalb".
func TestPositionNoteOutside(t *testing.T) {
	if got := positionNoteDe("outside", true); !strings.Contains(got, "außerhalb des Screenshot-Ausschnitts") {
		t.Errorf("outside note = %q", got)
	}
}

// Spec: A5-7, RP-6 — a rule note appears under the rule name in HTML, text PDF and JSON; it is escaped.
func TestReportShowsRuleNote(t *testing.T) {
	sc := finished()
	sc.RuleResults[0].NoteDe = "Limit <erreicht>"
	r, err := Build(sc, nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := r.HTML()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `<p class="note">Limit &lt;erreicht&gt;</p>`) {
		t.Error("note missing in HTML")
	}
	pdf, err := r.PDF(PDFOptions{Uncompressed: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdf, []byte("Limit <erreicht>")) {
		t.Error("note missing in PDF")
	}
	js, _ := r.JSON()
	if !bytes.Contains(js, []byte(`"noteDe": "Limit \u003cerreicht\u003e"`)) {
		t.Errorf("note missing in JSON: %s", js)
	}
}

// Spec: RP-6, A5 — the report says which A5 mode ran, with Tab limit and probed pages; JSON carries the fields.
func TestReportKeyboardModeLine(t *testing.T) {
	cases := []struct {
		areas []string
		all   bool
		pages []string
		max   int
		want  string
	}{
		{[]string{"accessibility"}, false, []string{"https://shop.example/", "https://shop.example/p"}, 200, "Tastaturprüfung: Stichprobe (2 Seiten), bis zu 200 Tab-Drücke pro Seite"},
		{[]string{"accessibility", "legal"}, true, []string{"1", "2", "3", "4", "5", "6", "7"}, 500, "Tastaturprüfung: alle Seiten (7 Seiten), bis zu 500 Tab-Drücke pro Seite"},
		{[]string{"legal"}, false, nil, 200, ""},
	}
	for _, c := range cases {
		sc := finished()
		sc.Areas, sc.KeyboardAllPages, sc.KeyboardPages, sc.KeyboardMaxPresses = c.areas, c.all, c.pages, c.max
		r, err := Build(sc, nil, t0)
		if err != nil {
			t.Fatal(err)
		}
		doc, _ := r.HTML()
		pdf, _ := r.PDF(PDFOptions{Uncompressed: true})
		if c.want == "" {
			if strings.Contains(string(doc), "Tastaturprüfung") {
				t.Errorf("legal only: HTML has a keyboard line")
			}
			continue
		}
		if !strings.Contains(string(doc), c.want) {
			t.Errorf("HTML misses %q", c.want)
		}
		if !strings.Contains(string(doc), c.pages[len(c.pages)-1]) {
			t.Errorf("HTML misses probed page %q", c.pages[len(c.pages)-1])
		}
		// fpdf writes cp1252 and escapes parentheses
		pdfText := strings.NewReplacer(`\(`, "(", `\)`, ")").Replace(string(pdf))
		if !strings.Contains(pdfText, strings.ReplaceAll(c.want, "ü", "\xfc")) {
			t.Errorf("PDF misses %q", c.want)
		}
		js, _ := r.JSON()
		var got struct {
			Scan struct {
				KeyboardAllPages   bool     `json:"keyboardAllPages"`
				KeyboardMaxPresses int      `json:"keyboardMaxPresses"`
				KeyboardPages      []string `json:"keyboardPages"`
			} `json:"scan"`
		}
		if err := json.Unmarshal(js, &got); err != nil || got.Scan.KeyboardAllPages != c.all || got.Scan.KeyboardMaxPresses != c.max || len(got.Scan.KeyboardPages) != len(c.pages) {
			t.Errorf("JSON scan = %+v (%v)", got.Scan, err)
		}
	}
}

// Spec: C-6, C-6f — shop system and crawl hints are in the HTML and JSON report.
func TestReportSiteNotes(t *testing.T) {
	sc := visualScan(t)
	sc.ShopSystem, sc.IsShop = "Shopware", true
	sc.NotesDe = []string{"Ein Cookie-Banner überdeckte die Seite (1 Seite)."}
	r, err := Build(sc, metas, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	h, err := r.HTML()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Shopware (automatisch erkannt)", "Hinweise zur Prüfung", "Cookie-Banner überdeckte"} {
		if !strings.Contains(string(h), want) {
			t.Errorf("HTML misses %q", want)
		}
	}
	j, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Scan struct {
			ShopSystem string
			IsShop     bool
			NotesDe    []string
		}
	}
	if err := json.Unmarshal(j, &got); err != nil {
		t.Fatal(err)
	}
	if got.Scan.ShopSystem != "Shopware" || !got.Scan.IsShop || len(got.Scan.NotesDe) != 1 {
		t.Errorf("JSON scan = %+v", got.Scan)
	}
}

// Spec: S-5, I1 — information checks get their own block, are not in the rule table or counts, and keep the score.
func TestReportInfoBlock(t *testing.T) {
	sc := visualScan(t)
	sc.RuleResults = append(sc.RuleResults, scan.RuleResult{RuleID: "I1", State: rules.Info, NoteDe: "Kein Vorbehalt.",
		Info: &rules.InfoReport{
			Rows:  []rules.InfoRow{{LabelDe: "KI-Training", ValueDe: "gesperrt: GPTBot", QuoteDe: "User-agent: GPTBot → Disallow: /"}},
			Codes: []rules.InfoCode{{TitleDe: "robots.txt-Beispiel", Code: "User-agent: <GPTBot>\nDisallow: /"}},
		}})
	meta := map[string]rules.Meta{}
	for k, v := range metas {
		meta[k] = v
	}
	meta["I1"] = rules.Meta{ID: "I1", NameDe: "KI-Bots und Nutzungsvorbehalt (Hinweis)", Severity: rules.Notice}
	r, err := Build(sc, meta, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.HTML()
	if err != nil {
		t.Fatal(err)
	}
	h := string(b)
	for _, want := range []string{"Hinweise (keine Pflicht)", "I1 KI-Bots und Nutzungsvorbehalt", "gesperrt: GPTBot", "User-agent: &lt;GPTBot&gt;"} {
		if !strings.Contains(h, want) {
			t.Errorf("HTML misses %q", want)
		}
	}
	if strings.Contains(h, "<td>I1</td>") {
		t.Error("I1 must not be a row of the rule table")
	}
	if r.RuleResults[len(r.RuleResults)-1].Info == nil {
		t.Error("JSON report lost the info table")
	}
	if _, err := r.PDF(PDFOptions{}); err != nil {
		t.Errorf("text PDF with info block: %v", err)
	}
}

func aiScan(t *testing.T) scan.Scan {
	sc := visualScan(t)
	sc.AI = &assistant.Report{Status: assistant.StatusDone, Hints: []assistant.Hint{
		{Check: assistant.CheckA2, PageURL: "https://shop.example/", Selector: "img", Text: "Bild", Verdict: assistant.VerdictMismatch,
			Quote: "Bild", ReasonDe: "Sagt nicht, was zu sehen ist.", SuggestionDe: "Kaffeemühle aus Holz", Model: "m", PromptVersion: "ai-a2/v1"},
		{Check: assistant.CheckA2, PageURL: "https://shop.example/", Text: "Rote Mühle", Verdict: assistant.VerdictOK, Quote: "Rote Mühle"},
		{Check: assistant.CheckR1, PageURL: "https://shop.example/impressum", Verdict: assistant.VerdictDoubtful, Quote: "Muster GmbH",
			ReasonDe: "Registernummer fehlt.", Missing: []string{"register", "erfunden"}},
	}, Checks: []assistant.CheckStatus{
		{Check: assistant.CheckA2, Checked: 20, Beyond: 10, Unquoted: 1},
		{Check: assistant.CheckA3},
		{Check: assistant.CheckR1, Checked: 1},
		{Check: assistant.CheckR2, SkippedDe: "Keine Datenschutzerklärung gefunden."},
	}}
	return sc
}

// Spec: AI-3b, AI-3c, AI-2a, AI-1c — own block "KI-Hinweise" with disclaimer; "passt" only counted.
func TestReportAIBlock(t *testing.T) {
	r, err := Build(aiScan(t), metas, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := r.HTML()
	h := string(b)
	for _, want := range []string{`<h2 id="ki">KI-Hinweise</h2>`, assistant.DisclaimerDe, "Bildtexte (zu A2)", "20 geprüft · 10 weitere nicht geprüft · 1 Antworten ohne passendes Zitat verworfen · 1 passen",
		"passt nicht", "„Bild“", "Vorschlag: „Kaffeemühle aus Holz“", "Fehlt: Firmenbuch-/Registernummer</p>", "Keine Datenschutzerklärung gefunden."} {
		if !strings.Contains(h, want) {
			t.Errorf("HTML misses %q", want)
		}
	}
	if strings.Contains(h, "„Rote Mühle“") || strings.Contains(h, "Beschriftungen von Formularfeldern") || strings.Contains(h, "erfunden") {
		t.Error("ok hint listed, empty check shown or unknown missing key shown")
	}
	if ki := h[strings.Index(h, `<h2 id="ki">`):]; strings.Contains(strings.ToLower(ki), "konform") {
		t.Error("AI block says konform")
	}

	j, _ := r.JSON()
	var got struct {
		AI *AIReport `json:"aiAssistant"`
	}
	json.Unmarshal(j, &got)
	if got.AI == nil || len(got.AI.Hints) != 3 || got.AI.Hints[0].VerdictDe != "passt nicht" || got.AI.Hints[0].PromptVersion != "ai-a2/v1" ||
		got.AI.DisclaimerDe != assistant.DisclaimerDe {
		t.Errorf("JSON AI = %+v", got.AI)
	}
	if _, err := r.PDF(PDFOptions{}); err != nil {
		t.Errorf("text PDF with AI block: %v", err)
	}

	r2, _ := Build(visualScan(t), metas, t0)
	b2, _ := r2.HTML()
	j2, _ := r2.JSON()
	if strings.Contains(string(b2), "KI-Hinweise") || strings.Contains(string(j2), "aiAssistant") {
		t.Error("AI block without assistant")
	}
}
