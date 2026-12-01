package worker

import (
	"context"
	"log"
	"time"

	"compliancechecker/internal/assistant"
	"compliancechecker/internal/crawler"
	"compliancechecker/internal/scan"
)

// MaxShotPages is the number of pages captured per scan (specs/11-report.md RP-4).
const MaxShotPages = 15

// MaxShotBytes is the total size of all screenshots of one scan (RP-4), "after" screenshots included.
const MaxShotBytes = 24 << 20

// MaxPreviews is the number of findings per scan that get a visual "after" preview (FX-1c).
const MaxPreviews = 15

// CrawlAnnotator renders each page with findings once more in the browser and takes a screenshot (RP-1 … RP-4).
type CrawlAnnotator struct {
	Crawler     *crawler.Crawler
	PageTimeout time.Duration // per page; 0 = 20 s
}

func (a CrawlAnnotator) Annotate(ctx context.Context, findings []scan.Finding, pageOrder []string) ([]scan.Shot, []scan.Finding) {
	plan := shotPlan(findings, pageOrder, MaxShotPages)
	if len(plan) == 0 {
		return nil, findings
	}
	sess, err := a.Crawler.Open(ctx)
	if err != nil {
		log.Printf("annotate: browser: %v", err)
		return nil, findings
	}
	defer sess.Close()

	timeout := a.PageTimeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return capturePages(ctx, findings, plan, MaxShotBytes, func(url string, targets []crawler.Target) (crawler.Capture, error) {
		return sess.Capture(ctx, url, targets, timeout)
	})
}

// capturePages takes one capture per planned page until the plan or the byte budget is used up (RP-4).
func capturePages(ctx context.Context, findings []scan.Finding, plan []pagePlan, budget int,
	capture func(url string, targets []crawler.Target) (crawler.Capture, error)) ([]scan.Shot, []scan.Finding) {
	out := append([]scan.Finding(nil), findings...)
	var shots []scan.Shot
	used, previews := 0, 0
	for _, p := range plan {
		if ctx.Err() != nil {
			break
		}
		targets := make([]crawler.Target, len(p.idx))
		for i, fi := range p.idx {
			targets[i] = crawler.Target{Selector: out[fi].Selector, Snippet: out[fi].Snippet}
			if f := out[fi].Fix; f != nil && f.Preview != nil && previews < MaxPreviews { // FX-1c
				targets[i].Preview = f.Preview
				previews++
			}
		}
		c, err := capture(p.url, targets)
		if err != nil {
			log.Printf("annotate: %v", err) // RP-4: the report is shown without marks for this page
			continue
		}
		if used+len(c.Image) > budget {
			log.Printf("annotate: screenshot budget of %d bytes reached, %s and later pages without marks", budget, p.url)
			break
		}
		used += len(c.Image)
		shot := scan.Shot{
			URL: p.url, Image: c.Image, Width: c.Width, Height: c.Height,
			ViewportWidth: c.ViewportWidth, Truncated: c.Truncated,
		}
		applyPlacements(out, p.idx, c.Placements)
		if len(c.AfterImage) > 0 && used+len(c.AfterImage) <= budget { // FX-1c, within RP-4
			used += len(c.AfterImage)
			shot.AfterImage = c.AfterImage
			applyAfter(out, p.idx, targets, c.AfterPlacements)
		}
		shots = append(shots, shot)
	}
	return shots, out
}

type pagePlan struct {
	url string
	idx []int // indexes into findings
}

// shotPlan groups findings by page in crawl order and keeps at most max pages (RP-1, RP-4).
func shotPlan(findings []scan.Finding, pageOrder []string, max int) []pagePlan {
	byURL := map[string][]int{}
	for i, f := range findings {
		byURL[f.URL] = append(byURL[f.URL], i)
	}
	var plan []pagePlan
	seen := map[string]bool{}
	add := func(u string) {
		if seen[u] || len(byURL[u]) == 0 || len(plan) >= max {
			return
		}
		seen[u] = true
		plan = append(plan, pagePlan{url: u, idx: byURL[u]})
	}
	for _, u := range pageOrder {
		add(u)
	}
	for _, f := range findings { // pages not in the crawl order (should not happen)
		add(f.URL)
	}
	return plan
}

// applyPlacements copies the capture result into the findings (RP-3).
func applyPlacements(findings []scan.Finding, idx []int, pl []crawler.Placement) {
	for i, fi := range idx {
		if i >= len(pl) {
			break
		}
		findings[fi].Position = string(pl[i].Position)
		if b := pl[i].Box; b != nil {
			findings[fi].Box = &scan.Box{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
		} else {
			findings[fi].Box = nil
		}
	}
}

// applyAfter sets the "after" box of each finding that had a preview and was found again (FX-1c).
func applyAfter(findings []scan.Finding, idx []int, targets []crawler.Target, pl []crawler.Placement) {
	for i, fi := range idx {
		if i >= len(pl) || targets[i].Preview == nil {
			continue
		}
		if b := pl[i].Box; b != nil && pl[i].Position == crawler.PosElement {
			findings[fi].AfterBox = &scan.Box{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
		}
	}
}

// Crops implements Cropper: one capture per page in one browser session, then each element cut out of the
// screenshot and scaled down (AI-5c). Pages or elements that fail are left out.
func (a CrawlAnnotator) Crops(ctx context.Context, pages []string, targets map[string][]crawler.Target) map[string][]byte {
	out := map[string][]byte{}
	if len(pages) == 0 {
		return out
	}
	sess, err := a.Crawler.Open(ctx)
	if err != nil {
		log.Printf("crops: browser: %v", err)
		return out
	}
	defer sess.Close()
	timeout := a.PageTimeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	for _, u := range pages {
		if ctx.Err() != nil {
			break
		}
		tg := targets[u]
		sels := make([]string, len(tg))
		for i, t := range tg {
			sels[i] = t.Selector
		}
		c, err := sess.Capture(ctx, u, tg, timeout) // RP-3a: a mismatch is not placed as PosElement
		if err != nil {
			log.Printf("crops: %v", err)
			continue
		}
		for sel, img := range cropAll(c, sels, assistant.MaxImageSide) {
			out[CropKey(u, sel)] = img
		}
	}
	return out
}
