package report

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"image"
	"image/jpeg"
	"math"
	"strings"

	"compliancechecker/internal/scan"
)

// The visual report (specs/11-report.md RP-5 … RP-9): one self-contained HTML file, no script, images as data URIs.
//
//go:embed report.html.tmpl
var reportTemplate string

var tmpl = template.Must(template.New("report").Parse(reportTemplate))

// maxCrops limits the cropped details per report to keep the file small (RP-7).
const maxCrops = 60

type htmlView struct {
	Host, StartURL, CreatedDe, GeneratedDe, StatusDe, AreasDe string
	PagesScanned                                              int
	KeyboardDe                                                string   // A5 mode line (RP-6)
	KeyboardPages                                             []string // probed pages
	ShopSystem                                                string   // C-6f
	NotesDe                                                   []string // C-6 hints about the crawl
	ScoreText                                                 string
	Counts                                                    []countView
	Disclaimer                                                string
	Rules                                                     []ruleView
	Infos                                                     []infoView // S-5
	Sections                                                  []sectionView
	FindingCount                                              int
	ElementCount                                              int // RP-14: findings with groups counted once
	CropsOmitted                                              bool
	AI                                                        *aiView // AI-3b; nil = no assistant
}

// aiView is the block "KI-Hinweise" (specs/13-ai-assistant.md AI-3b, AI-3c).
type aiView struct {
	NoteDe, Disclaimer string
	Groups             []aiGroupView
}

type aiGroupView struct {
	NameDe  string
	LinesDe []string // what was checked, what not (AI-1c, AI-2b, AI-4c)
	OK      int      // items judged "passt", not listed one by one
	Hints   []aiHintView
}

type aiHintView struct {
	VerdictDe, VerdictClass, URL, Text, Quote, ReasonDe, SuggestionDe, MissingDe string
}

type countView struct {
	LabelDe string
	N       int
}

// infoView is an information check in the block "Hinweise (keine Pflicht)" (S-5).
type infoView struct {
	ID, NameDe, NoteDe string
	Rows               []InfoRow
	Codes              []InfoCode
}

type ruleView struct {
	ID, NameDe, SeverityDe, SevClass, StateDe, StateClass string
	Pages                                                 string
	NoteDe                                                string // A5-7
}

type sectionView struct {
	N         int
	URL       string
	HasShot   bool
	ShotSrc   template.URL
	ShotAlt   string
	Truncated bool
	Marks     []markView
	Cards     []cardView
}

type markView struct {
	N        int
	Style    template.CSS // left/top/width/height in percent of the image
	Badge    string       // badge position (RP-7): "" left of the frame, "in" inside its corner, "below" under it
	Label    string
	SevClass string
}

type cardView struct {
	N                                        int
	HasMark                                  bool
	RuleID, NameDe, SeverityDe, SevClass     string
	Summary, URL, Selector, Snippet, PosNote string
	HasCrop                                  bool
	CropSrc                                  template.URL
	CropMark                                 markView
	CropAlt                                  string
	Fix                                      *Fix
	// FX-1c: the same area with the fix applied
	HasAfterCrop bool
	AfterSrc     template.URL
	AfterMark    markView
	// RP-14: the same element on several pages; GroupPages lists all of them (this page first)
	GroupPages []string
	GroupFirst []string // shown directly
	GroupRest  []string // collapsed
}

// HTML renders the visual report (F14). The result contains no script and no external resources (RP-5).
func (r Report) HTML() ([]byte, error) {
	v := htmlView{
		Host: r.Scan.Host, StartURL: r.Scan.StartURL,
		CreatedDe: dateTimeDe(r.Scan.CreatedAt), GeneratedDe: dateTimeDe(r.GeneratedAt),
		PagesScanned: r.Scan.PagesScanned, Disclaimer: r.DisclaimerDe, FindingCount: len(r.Findings),
		ElementCount: ElementCount(r.Findings),
		KeyboardDe:   r.KeyboardLineDe(), KeyboardPages: r.Scan.KeyboardPages,
		ShopSystem: r.Scan.ShopSystem, NotesDe: r.Scan.NotesDe,
	}
	v.StatusDe = "abgeschlossen"
	if r.Scan.Status == "incomplete" {
		v.StatusDe = "unvollständig (Zeitlimit erreicht)"
	}
	var areas []string
	for _, a := range r.Scan.Areas {
		areas = append(areas, areaDe(a))
	}
	v.AreasDe = strings.Join(areas, ", ")
	v.ScoreText = "nicht berechenbar"
	if r.Scan.Score != nil {
		v.ScoreText = fmt.Sprintf("%d %%", *r.Scan.Score)
	}

	counts := map[string]int{}
	names := map[string]string{}
	for _, rr := range r.RuleResults {
		names[rr.RuleID] = rr.NameDe
		if rr.State == "info" { // S-5: own block, not in the table or the counts
			if rr.Info != nil {
				v.Infos = append(v.Infos, infoView{ID: rr.RuleID, NameDe: rr.NameDe, NoteDe: rr.NoteDe, Rows: rr.Info.Rows, Codes: rr.Info.Codes})
			}
			continue
		}
		counts[rr.State]++
		pages := ""
		if rr.State == "failed" {
			pages = fmt.Sprint(rr.PagesAffected)
		}
		v.Rules = append(v.Rules, ruleView{
			ID: rr.RuleID, NameDe: rr.NameDe, SeverityDe: severityDe(rr.Severity), SevClass: sevClass(rr.Severity),
			StateDe: stateDe(rr.State), StateClass: "st-" + strings.ReplaceAll(rr.State, "_", "-"), Pages: pages,
			NoteDe: rr.NoteDe,
		})
	}
	for _, s := range []string{"passed", "failed", "not_applicable", "not_assessable"} {
		v.Counts = append(v.Counts, countView{LabelDe: stateDe(s), N: counts[s]})
	}

	v.Sections, v.CropsOmitted = r.sections(names)
	v.AI = r.aiView()

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, v); err != nil {
		return nil, fmt.Errorf("report: rendering HTML: %w", err)
	}
	return buf.Bytes(), nil
}

// sections groups the findings by page: captured pages first (crawl order), then pages without a screenshot.
// Findings are numbered 1…n across the report (RP-7).
func (r Report) sections(names map[string]string) ([]sectionView, bool) {
	shots := map[string]Page{}
	var order []string
	for _, p := range r.Pages {
		if _, dup := shots[p.URL]; !dup {
			shots[p.URL] = p
			order = append(order, p.URL)
		}
	}
	groupPages := map[string][]string{} // RP-14: leader id → pages of all members, leader's page first
	for _, f := range r.Findings {
		if f.Group == "" {
			continue
		}
		if f.ID == f.Group {
			groupPages[f.Group] = append([]string{f.URL}, groupPages[f.Group]...)
		} else {
			groupPages[f.Group] = append(groupPages[f.Group], f.URL)
		}
	}
	byURL := map[string][]Finding{}
	for _, f := range r.Findings {
		if f.Group != "" && f.ID != f.Group {
			continue // shown on the leader's card (RP-14)
		}
		if len(byURL[f.URL]) == 0 {
			if _, ok := shots[f.URL]; !ok {
				order = append(order, f.URL)
			}
		}
		byURL[f.URL] = append(byURL[f.URL], f)
	}

	var (
		out     []sectionView
		n       int
		crops   int
		omitted bool
	)
	for _, u := range order {
		fs := byURL[u]
		if len(fs) == 0 {
			continue
		}
		sec := sectionView{N: len(out) + 1, URL: u}
		p, hasShot := shots[u]
		var img image.Image
		if hasShot && len(p.Image) > 0 && p.Width > 0 && p.Height > 0 {
			sec.HasShot = true
			sec.Truncated = p.Truncated
			sec.ShotSrc = dataURI(p.Image)
			if decoded, err := jpeg.Decode(bytes.NewReader(p.Image)); err == nil {
				img = decoded
			}
		}
		var afterImg image.Image // FX-1c
		if hasShot && len(p.AfterImage) > 0 {
			if decoded, err := jpeg.Decode(bytes.NewReader(p.AfterImage)); err == nil {
				afterImg = decoded
			}
		}
		marks := 0
		for _, f := range fs {
			n++
			c := cardView{
				N: n, RuleID: f.RuleID, NameDe: names[f.RuleID], SeverityDe: severityDe(f.Severity), SevClass: sevClass(f.Severity),
				Summary: f.SummaryDe, URL: f.URL, Selector: f.Selector, Snippet: truncate(f.Snippet, 400), Fix: f.Fix,
				PosNote: positionNoteDe(f.Position, sec.HasShot),
			}
			if ps := groupPages[f.Group]; len(ps) > 1 {
				c.GroupPages = ps
				c.GroupFirst, c.GroupRest = ps, nil
				if len(ps) > 5 {
					c.GroupFirst, c.GroupRest = ps[:5], ps[5:]
				}
			}
			if sec.HasShot && f.Position == "element" && f.Box != nil {
				c.HasMark = true
				marks++
				m := markIn(*f.Box, float64(p.Width), float64(p.Height))
				m.N, m.SevClass = n, c.SevClass
				m.Label = fmt.Sprintf("Fundstelle %d: %s %s (%s)", n, f.RuleID, names[f.RuleID], c.SeverityDe)
				sec.Marks = append(sec.Marks, m)
				if img != nil {
					if crops < maxCrops {
						if src, cm, ok := crop(img, *f.Box, float64(p.Width)); ok {
							c.HasCrop, c.CropSrc, c.CropMark = true, src, cm
							c.CropMark.N, c.CropMark.SevClass = n, c.SevClass
							c.CropAlt = fmt.Sprintf("Ausschnitt um Fundstelle %d", n)
							crops++
							if afterImg != nil && f.AfterBox != nil && crops < maxCrops {
								if src, am, ok := crop(afterImg, *f.AfterBox, float64(p.Width)); ok {
									c.HasAfterCrop, c.AfterSrc, c.AfterMark = true, src, am
									c.AfterMark.N, c.AfterMark.SevClass = n, c.SevClass
									crops++
								}
							}
						}
					} else {
						omitted = true
					}
				}
			}
			sec.Cards = append(sec.Cards, c)
		}
		if sec.HasShot {
			sec.ShotAlt = fmt.Sprintf("Screenshot der Seite %s mit %d markierten Fundstellen", u, marks)
		}
		out = append(out, sec)
	}
	return out, omitted
}

func positionNoteDe(pos string, hasShot bool) string {
	switch pos {
	case "element":
		return ""
	case "page":
		return "Betrifft die ganze Seite, deshalb gibt es keine Markierung im Screenshot."
	case "hidden":
		return "Das Element ist auf der Seite nicht sichtbar, deshalb gibt es keine Markierung."
	case "outside":
		return "Das Element liegt außerhalb des Screenshot-Ausschnitts."
	case "not_found":
		return "Die Position des Elements konnte nicht ermittelt werden."
	}
	if hasShot {
		return "Die Position des Elements konnte nicht ermittelt werden."
	}
	return "Für diese Seite gibt es keinen Screenshot."
}

func sevClass(s string) string {
	switch s {
	case "critical", "warning", "notice":
		return "sev-" + s
	}
	return "sev-notice"
}

func dataURI(jpg []byte) template.URL {
	// safe: the content is our own base64-encoded JPEG
	return template.URL("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpg))
}

func pct(v, total float64) string {
	if total <= 0 {
		return "0%"
	}
	return fmt.Sprintf("%.3f%%", math.Max(0, math.Min(100, v/total*100)))
}

// markIn places a frame on the screenshot in percent of its size, so it scales with the image (RP-7).
func markIn(b Box, w, h float64) markView {
	// safe: only numbers formatted by pct
	return markView{Style: template.CSS(fmt.Sprintf("left:%s;top:%s;width:%s;height:%s",
		pct(b.X, w), pct(b.Y, h), pct(b.Width, w), pct(b.Height, h))), Badge: badgeAt(b, w, h)}
}

// Badge placement (RP-7). The badge has a fixed size on screen while the image is shown scaled down, so every room
// is judged at the smallest display width we design for (badgeDisplayW): 12 % of a 300 px wide image is 36 px, enough
// for a 3-digit badge left of the frame. A frame that starts further left gets the badge inside its corner if the frame
// is at least badge-sized on screen, else below it, else above it (whichever fits inside the image), else inside.
const (
	badgeRoom      = 0.12
	badgeDisplayW  = 300.0      // px: smallest width a screenshot or crop is shown at
	badgeW, badgeH = 40.0, 24.0 // px on screen: badge incl. margin
)

func badgeAt(b Box, w, h float64) string {
	if w <= 0 || b.X >= badgeRoom*w {
		return ""
	}
	s := badgeDisplayW / w // screen px per CSS px at the smallest display width
	switch {
	case b.Width*s >= badgeW && b.Height*s >= badgeH:
		return "in"
	case (h-(b.Y+b.Height))*s >= badgeH:
		return "below"
	case b.Y*s >= badgeH:
		return "above"
	default:
		return "in" // no room outside: covering part of a tiny frame beats a cut-off number
	}
}

// crop cuts the area around a box out of the screenshot (with some margin) and returns it with the box position
// inside the crop. pageW is the screenshot width in CSS px; the image may have more pixels (device scale).
func crop(img image.Image, b Box, pageW float64) (template.URL, markView, bool) {
	return cropTo(img, b, pageW, nil)
}

// CropJPEG returns the same crop as the HTML report shows, as JPEG bytes (F8, app detail page).
func CropJPEG(img image.Image, b Box, pageW float64) ([]byte, bool) {
	var out []byte
	_, _, ok := cropTo(img, b, pageW, &out)
	return out, ok
}

// FindingCrops crops the element of every finding that has a box on a captured page, decoding each page
// screenshot once (F8). The map is keyed by finding id.
func FindingCrops(sc scan.Scan) map[string][]byte {
	out := map[string][]byte{}
	for _, sh := range sc.Shots {
		if len(sh.Image) == 0 || sh.Width <= 0 {
			continue
		}
		var img image.Image
		for _, f := range sc.Findings {
			if f.URL != sh.URL || f.Box == nil || f.Position != "element" {
				continue
			}
			if img == nil {
				decoded, err := jpeg.Decode(bytes.NewReader(sh.Image))
				if err != nil {
					break
				}
				img = decoded
			}
			if b, ok := CropJPEG(img, Box{X: f.Box.X, Y: f.Box.Y, Width: f.Box.Width, Height: f.Box.Height}, float64(sh.Width)); ok {
				out[f.ID] = b
			}
		}
		// FX-1c: crops of the "after" screenshot, keyed AfterKey(id)
		var after image.Image
		for _, f := range sc.Findings {
			if f.URL != sh.URL || f.AfterBox == nil || len(sh.AfterImage) == 0 {
				continue
			}
			if after == nil {
				decoded, err := jpeg.Decode(bytes.NewReader(sh.AfterImage))
				if err != nil {
					break
				}
				after = decoded
			}
			if b, ok := CropJPEG(after, Box{X: f.AfterBox.X, Y: f.AfterBox.Y, Width: f.AfterBox.Width, Height: f.AfterBox.Height}, float64(sh.Width)); ok {
				out[AfterKey(f.ID)] = b
			}
		}
	}
	return out
}

// AfterKey is the FindingCrops key of a finding's "after" crop (FX-1c).
func AfterKey(findingID string) string { return findingID + "#after" }

// HasAfterCrop says whether FindingCrops has an "after" crop for f (FX-1c).
func HasAfterCrop(sc scan.Scan, f scan.Finding) bool {
	if f.AfterBox == nil {
		return false
	}
	for _, sh := range sc.Shots {
		if sh.URL == f.URL && len(sh.AfterImage) > 0 && sh.Width > 0 {
			return true
		}
	}
	return false
}

// HasCrop says whether FindingCrop can produce an image for f, without decoding.
func HasCrop(sc scan.Scan, f scan.Finding) bool {
	if f.Box == nil || f.Position != "element" {
		return false
	}
	for _, sh := range sc.Shots {
		if sh.URL == f.URL && len(sh.Image) > 0 && sh.Width > 0 {
			return true
		}
	}
	return false
}

func cropTo(img image.Image, b Box, pageW float64, cropOut *[]byte) (template.URL, markView, bool) {
	bounds := img.Bounds()
	if pageW <= 0 || bounds.Dx() == 0 {
		return "", markView{}, false
	}
	scale := float64(bounds.Dx()) / pageW
	const pad, minW, minH, maxW, maxH = 32.0, 360.0, 140.0, 1000.0, 420.0
	cx, cy := b.X+b.Width/2, b.Y+b.Height/2
	w := math.Min(math.Max(b.Width+2*pad, minW), maxW)
	h := math.Min(math.Max(b.Height+2*pad, minH), maxH)
	x0, y0 := cx-w/2, cy-h/2
	if b.Width+2*pad > maxW {
		x0 = b.X - pad
	}
	if b.Height+2*pad > maxH {
		y0 = b.Y - pad
	}
	r := image.Rect(int(x0*scale), int(y0*scale), int((x0+w)*scale), int((y0+h)*scale)).Intersect(bounds)
	if r.Dx() < 8 || r.Dy() < 8 {
		return "", markView{}, false
	}
	sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return "", markView{}, false
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, sub.SubImage(r), &jpeg.Options{Quality: 80}); err != nil {
		return "", markView{}, false
	}
	if cropOut != nil {
		*cropOut = buf.Bytes()
	}
	// box relative to the crop, in CSS px
	cx0, cy0 := float64(r.Min.X)/scale, float64(r.Min.Y)/scale
	cw, ch := float64(r.Dx())/scale, float64(r.Dy())/scale
	inner := Box{X: b.X - cx0, Y: b.Y - cy0, Width: b.Width, Height: b.Height}
	return dataURI(buf.Bytes()), markIn(inner, cw, ch), true
}

// ElementCount counts findings with every RP-14 group counted once.
func ElementCount(fs []Finding) int {
	n := 0
	for _, f := range fs {
		if f.Group == "" || f.ID == f.Group {
			n++
		}
	}
	return n
}

// aiView groups the AI hints by check; "passt" is only counted (AI-3b).
func (r Report) aiView() *aiView {
	if r.AI == nil {
		return nil
	}
	v := &aiView{NoteDe: r.AI.NoteDe, Disclaimer: r.AI.DisclaimerDe}
	if r.AI.Status == "error" && v.NoteDe == "" {
		v.NoteDe = "Die KI-Auswertung ist fehlgeschlagen. Die Prüfergebnisse oben sind davon nicht betroffen."
	}
	for _, c := range r.AI.Checks {
		g := aiGroupView{NameDe: c.CheckNameDe}
		if c.Checked > 0 {
			g.LinesDe = append(g.LinesDe, fmt.Sprintf("%d geprüft", c.Checked))
		}
		if c.Beyond > 0 {
			g.LinesDe = append(g.LinesDe, fmt.Sprintf("%d weitere nicht geprüft", c.Beyond))
		}
		if c.NotChecked > 0 {
			g.LinesDe = append(g.LinesDe, fmt.Sprintf("%d ohne Bild oder aus Zeitgründen nicht geprüft", c.NotChecked))
		}
		if c.Unquoted > 0 {
			g.LinesDe = append(g.LinesDe, fmt.Sprintf("%d Antworten ohne passendes Zitat verworfen", c.Unquoted))
		}
		if c.Error {
			g.LinesDe = append(g.LinesDe, "Auswertung fehlgeschlagen")
		}
		if c.SkippedDe != "" {
			g.LinesDe = append(g.LinesDe, c.SkippedDe)
		}
		for _, h := range r.AI.Hints {
			if h.Check != c.Check {
				continue
			}
			if h.Verdict == "ok" {
				g.OK++
				continue
			}
			g.Hints = append(g.Hints, aiHintView{
				VerdictDe: h.VerdictDe, VerdictClass: "ai-" + h.Verdict, URL: h.URL, Text: h.Text, Quote: h.Quote,
				ReasonDe: h.ReasonDe, SuggestionDe: h.SuggestionDe, MissingDe: strings.Join(h.MissingDe, ", "),
			})
		}
		if len(g.LinesDe) == 0 && g.OK == 0 && len(g.Hints) == 0 {
			continue
		}
		v.Groups = append(v.Groups, g)
	}
	return v
}
