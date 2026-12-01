// Package a4 implements rule A4 "Heading structure". Spec: specs/rules/A4-heading-structure.md
package a4

import (
	"context"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/fixes"
	"compliancechecker/internal/rules"
)

type Rule struct{}

func New() Rule { return Rule{} }

func (Rule) Meta() rules.Meta {
	return rules.Meta{
		ID: "A4", Name: "Heading structure", NameDe: "Überschriftenstruktur", Area: "accessibility", Severity: rules.Warning,
		SummaryDe:     "Die Überschriften der Seite sind nicht sauber gegliedert.",
		ExplanationDe: "Überschriften gliedern die Seite wie ein Inhaltsverzeichnis. Screenreader-Nutzer springen damit durch die Seite; fehlende oder übersprungene Ebenen machen das schwer.",
	}
}

type heading struct {
	node  *html.Node
	level int
}

// Check is fully deterministic (decided_by: structural). Sub-rules: no-h1, multi-h1, skipped-level, empty.
// Limitation: hiding is detected from markup only (hidden, aria-hidden, inline style), not from stylesheets.
func (Rule) Check(_ context.Context, in rules.Input) (rules.Result, error) {
	res := rules.Result{DecidedBy: rules.DecidedStructural}
	checked := 0
	for _, p := range in.Pages {
		doc := domutil.Parse(p.HTML)
		if doc == nil || !hasHTMLElement(doc) {
			continue
		}
		checked++
		res.Findings = append(res.Findings, checkPage(p, doc)...)
	}
	switch {
	case checked == 0:
		res.State = rules.NotAssessable
	case len(res.Findings) > 0:
		res.State = rules.Failed
	default:
		res.State = rules.Passed
	}
	return res, nil
}

func hasHTMLElement(doc *html.Node) bool {
	found := false
	domutil.Walk(doc, func(n *html.Node) bool {
		if domutil.IsElement(n, "html") {
			found = true
		}
		return !found
	})
	return found
}

func checkPage(p rules.Page, doc *html.Node) []rules.Finding {
	var hs []heading
	domutil.Walk(doc, func(n *html.Node) bool {
		if n.Type == html.ElementNode && domutil.NotRendered(n) { // W1: hidden headings are not in the outline
			return false
		}
		if lvl, ok := level(n); ok {
			hs = append(hs, heading{n, lvl})
		}
		return true
	})

	var out []rules.Finding
	add := func(n *html.Node, sub string, fix *rules.Fix) {
		out = append(out, rules.Finding{PageURL: p.URL, Selector: domutil.Selector(n), Snippet: domutil.OpeningTag(n), Sub: sub, Fix: fix})
	}

	h1s := 0
	for i, h := range hs {
		if h.level == 1 {
			h1s++
			if h1s > 1 {
				add(h.node, "multi-h1", &rules.Fix{TextDe: "Behalte nur eine <h1> und mache die anderen zu <h2>.",
					After: fixes.RenameHeading(domutil.OpeningTag(h.node), 2)}) // FX-1b
			}
		}
		if i > 0 && h.level > hs[i-1].level+1 {
			add(h.node, "skipped-level", &rules.Fix{TextDe: "Ändere <h" + strconv.Itoa(h.level) + "> zu <h" + strconv.Itoa(hs[i-1].level+1) + ">.",
				After: fixes.RenameHeading(domutil.OpeningTag(h.node), hs[i-1].level+1)}) // FX-1b
		}
		if isEmpty(h.node) {
			add(h.node, "empty", &rules.Fix{TextDe: "Gib der Überschrift einen Text oder entferne das leere Element."})
		}
	}
	if h1s == 0 {
		// W5: a visible h1 hidden from screen readers is the real defect; "no h1" would send the owner looking for
		// a heading they can see
		if h := ariaHiddenH1(doc); h != nil {
			tag := domutil.OpeningTag(h)
			return append(out, rules.Finding{
				PageURL: p.URL, Selector: domutil.Selector(h), Snippet: tag, Sub: "h1-aria-hidden",
				Fix: &rules.Fix{
					TextDe: "Die Hauptüberschrift ist sichtbar, aber mit aria-hidden für Screenreader ausgeblendet. Entferne aria-hidden=\"true\" von der Überschrift (und ihren übergeordneten Elementen).",
					Code:   tag, After: fixes.RemoveAttr(tag, "aria-hidden"),
				},
			})
		}
		out = append(out, rules.Finding{
			PageURL: p.URL, Selector: "html", Snippet: "Keine h1-Überschrift gefunden", Sub: "no-h1",
			Fix: &rules.Fix{TextDe: "Füge genau eine <h1> mit dem Seitentitel hinzu."},
		})
	}
	return out
}

// level returns the heading level of n, from h1-h6 or role=heading with aria-level (default 2).
func level(n *html.Node) (int, bool) {
	if n.Type != html.ElementNode {
		return 0, false
	}
	if len(n.Data) == 2 && n.Data[0] == 'h' && n.Data[1] >= '1' && n.Data[1] <= '6' {
		return int(n.Data[1] - '0'), true
	}
	if role, _ := domutil.Attr(n, "role"); strings.EqualFold(strings.TrimSpace(role), "heading") {
		if v, ok := domutil.Attr(n, "aria-level"); ok {
			if l, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && l >= 1 && l <= 6 {
				return l, true
			}
		}
		return 2, true
	}
	return 0, false
}

// isEmpty: no text, no image with alt text and no aria-label.
func isEmpty(n *html.Node) bool {
	if strings.TrimSpace(domutil.Text(n)) != "" {
		return false
	}
	if v, _ := domutil.Attr(n, "aria-label"); strings.TrimSpace(v) != "" {
		return false
	}
	hasAlt := false
	domutil.Walk(n, func(c *html.Node) bool {
		if domutil.IsElement(c, "img") {
			if alt, _ := domutil.Attr(c, "alt"); strings.TrimSpace(alt) != "" {
				hasAlt = true
			}
		}
		return true
	})
	return !hasAlt
}

// ariaHiddenH1 is the first h1 (or role=heading aria-level=1) that is shown on screen but aria-hidden.
func ariaHiddenH1(doc *html.Node) *html.Node {
	var found *html.Node
	domutil.Walk(doc, func(n *html.Node) bool {
		if found != nil {
			return false
		}
		if lvl, ok := level(n); ok && lvl == 1 && domutil.ShownButAriaHidden(n) {
			found = n
			return false
		}
		return true
	})
	return found
}
