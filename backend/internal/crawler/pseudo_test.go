package crawler

import (
	"context"
	"strings"
	"testing"
	"time"

	"compliancechecker/internal/rules"
)

func contrastNodes(a *rules.AxeReport, incomplete bool) []rules.AxeNode {
	list := a.Violations
	if incomplete {
		list = a.Incomplete
	}
	var out []rules.AxeNode
	for _, r := range list {
		if r.ID == "color-contrast" {
			out = append(out, r.Nodes...)
		}
	}
	return out
}

func hasNode(ns []rules.AxeNode, sub string) bool {
	for _, n := range ns {
		if strings.Contains(n.HTML, sub) {
			return true
		}
	}
	return false
}

// Spec: A1 Logic 6, A1-6 (W7 D4) — an ancestor's ::before that does not lie behind the text no longer makes axe give
// up: the text is judged with ignorePseudo. A ::before that does lie behind the text keeps the node incomplete.
func TestPseudoOverlap(t *testing.T) {
	s := openOrSkip(t, &Crawler{})
	const page = `<!DOCTYPE html><html lang="de"><head><style>
.page-wrapper { position: relative }
.page-wrapper::before { content: ""; position: absolute; top: 0; left: 0; right: 0; height: 26px; background: #000 }
.crumb { color: #a9b1b5 }
.ok { color: #222 }
.btn { position: relative; color: #fff; background: transparent; border: 0; padding: 8px 16px }
.btn::before { content: ""; position: absolute; inset: 0; background: #1a1a1a; z-index: -1 }
</style></head><body><div class="page-wrapper"><header style="padding-top:30px"><a href="/" class="ok">Start</a></header>
<main><nav class="crumb">Start / Damen / Jacken</nav><h1 class="ok">Jacken</h1>
<div style="position:relative;z-index:0"><button class="btn">In den Warenkorb</button></div></main></div></body></html>`
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := s.AnalyzeHTML(ctx, "file:///corpus/pseudo.html", page, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !hasNode(contrastNodes(p.Axe, false), `class="crumb"`) {
		t.Errorf("grey breadcrumb (2.18:1) not judged: violations %+v, incomplete %+v", contrastNodes(p.Axe, false), contrastNodes(p.Axe, true))
	}
	if hasNode(contrastNodes(p.Axe, true), `class="crumb"`) {
		t.Error("breadcrumb still incomplete")
	}
	if hasNode(contrastNodes(p.Axe, false), `class="btn"`) {
		t.Error("button whose ::before is its background became a false alarm")
	}
	if !hasNode(contrastNodes(p.Axe, true), `class="btn"`) {
		t.Errorf("button with ::before background must stay incomplete: %+v", contrastNodes(p.Axe, true))
	}
}
