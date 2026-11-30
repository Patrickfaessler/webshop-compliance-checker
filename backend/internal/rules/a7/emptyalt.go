package a7

import (
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/fixes"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/a2"
)

// emptyAltOnlyFindings implements A7 Logic 2 (moved from A2, fieldtest-1 W3): alt="" is fine for a decorative image,
// but not when the image is the only content of a link or button. Such a control has no accessible name; the finding
// points at the image, whose alt text is the fix. Controls with an image without any alt are left to A2 (axe
// image-alt). It also returns the opening tags of the flagged controls, so axe's link-name/button-name finding on
// the same control is dropped.
func emptyAltOnlyFindings(p rules.Page) ([]rules.Finding, map[string]bool) {
	doc := domutil.Parse(p.HTML)
	ids := map[string]*html.Node{}
	domutil.Walk(doc, func(n *html.Node) bool {
		if id, ok := domutil.Attr(n, "id"); ok && n.Type == html.ElementNode {
			ids[id] = n
		}
		return true
	})
	var out []rules.Finding
	controls := map[string]bool{}
	domutil.Walk(doc, func(n *html.Node) bool {
		if !isControl(n) {
			return true
		}
		if domutil.NotRendered(n) {
			return false
		}
		var emptyAlt *html.Node
		missingAlt := false
		domutil.Walk(n, func(c *html.Node) bool {
			if domutil.IsElement(c, "img") && !domutil.NotRendered(c) {
				alt, ok := domutil.Attr(c, "alt")
				switch {
				case !ok:
					missingAlt = true
				case strings.TrimSpace(alt) == "" && emptyAlt == nil:
					emptyAlt = c
				}
			}
			return true
		})
		if emptyAlt != nil && !missingAlt && accessibleName(n, ids) == "" {
			tag := domutil.OpeningTag(emptyAlt)
			out = append(out, rules.Finding{
				PageURL: p.URL, Selector: domutil.Selector(emptyAlt), Snippet: tag, Sub: "empty-alt-only-content",
				Fix: onlyContentFix(n, emptyAlt, tag),
			})
			controls[domutil.OpeningTag(n)] = true
		}
		return false // nested controls are invalid HTML; the outer one decides
	})
	return out, controls
}

func isControl(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if _, ok := domutil.Attr(n, "href"); ok && domutil.IsElement(n, "a") {
		return true
	}
	role, _ := domutil.Attr(n, "role")
	return domutil.IsElement(n, "button") || role == "button" || role == "link"
}

// accessibleName is a simplified accessible name of a link or button: aria-labelledby, aria-label, then the content
// (rendered text, non-empty img alt, svg/role=img names, aria-label of descendants), then title.
func accessibleName(n *html.Node, ids map[string]*html.Node) string {
	if ref, ok := domutil.Attr(n, "aria-labelledby"); ok {
		var parts []string
		for _, id := range strings.Fields(ref) {
			if t := ids[id]; t != nil {
				parts = append(parts, strings.TrimSpace(domutil.VisibleText(t)))
			}
		}
		if s := strings.TrimSpace(strings.Join(parts, " ")); s != "" {
			return s
		}
	}
	if l, _ := domutil.Attr(n, "aria-label"); strings.TrimSpace(l) != "" {
		return strings.TrimSpace(l)
	}
	var b strings.Builder
	domutil.Walk(n, func(c *html.Node) bool {
		if c != n && c.Type == html.ElementNode {
			if domutil.NotRendered(c) || domutil.IsElement(c, "script", "style", "noscript", "template") {
				return false
			}
			if l, _ := domutil.Attr(c, "aria-label"); strings.TrimSpace(l) != "" {
				b.WriteString(l)
				return false
			}
			if domutil.IsElement(c, "img") {
				alt, _ := domutil.Attr(c, "alt")
				b.WriteString(alt)
				return false
			}
			if domutil.IsElement(c, "svg") {
				domutil.Walk(c, func(t *html.Node) bool {
					if domutil.IsElement(t, "title") {
						b.WriteString(domutil.Text(t))
					}
					return true
				})
				return false
			}
		}
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
		return true
	})
	if s := strings.TrimSpace(b.String()); s != "" {
		return s
	}
	t, _ := domutil.Attr(n, "title")
	return strings.TrimSpace(t)
}

// onlyContentFix is the fix for empty-alt-only-content: the image is the link's or button's only content, so its alt
// text has to say where the link goes or what the button does.
func onlyContentFix(control, img *html.Node, snippet string) *rules.Fix {
	text, alt := "Das Bild ist der einzige Inhalt des Links. Beschreibe im Alternativtext, wohin der Link führt.", "Ziel des Links"
	if !domutil.IsElement(control, "a") {
		text, alt = "Das Bild ist der einzige Inhalt der Schaltfläche. Beschreibe im Alternativtext, was sie tut.", "Funktion der Schaltfläche"
	}
	if name := a2.ProductName(img); name != "" {
		alt = name
	}
	return fixes.FromTemplate(rules.FixTemplate{
		TextDe: text, Code: `alt="{{alt}}"`, After: fixes.SetAttr(snippet, "alt", "{{alt}}"),
		Params: []rules.FixParam{{Name: "alt", Kind: "text", LabelDe: "Alternativtext", Value: alt, Check: "alt"}},
	}, "Beschreibung bitte anpassen.", nil)
}
