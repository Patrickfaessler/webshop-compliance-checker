// Package a2 implements rule A2 "Alternative text for images". Spec: specs/rules/A2-alt-text.md
package a2

import (
	"context"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/fixes"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/axecheck"
)

var axeIDs = []string{"image-alt", "input-image-alt", "area-alt", "svg-img-alt"}

// A2-3: alt text that is just a file name or a camera-style name.
var (
	fileNameAlt = regexp.MustCompile(`(?i)^[\w\-. ()]*\.(jpe?g|png|gif|webp|svg|avif|bmp|tiff?)$`)
	cameraAlt   = regexp.MustCompile(`(?i)^(img|dsc|dscn|image|photo|pic|bild|foto)[_\- ]?\d+$`)
)

type Rule struct{}

func New() Rule { return Rule{} }

func (Rule) Meta() rules.Meta {
	return rules.Meta{
		ID: "A2", Name: "Alternative text for images", NameDe: "Alternativtexte für Bilder", Area: "accessibility", Severity: rules.Warning,
		SummaryDe:     "Ein Bild hat keinen brauchbaren Alternativtext.",
		ExplanationDe: "Bilder ohne Beschreibung sind für blinde Menschen unsichtbar. Jedes inhaltliche Bild braucht einen kurzen Alternativtext.",
	}
}

// Check combines axe-core (missing alt) with a DOM check for file-name alt texts (A2-3).
func (Rule) Check(_ context.Context, in rules.Input) (rules.Result, error) {
	docs := map[string]*html.Node{} // parsed once per page for the fixes
	res := axecheck.Check(axeIDs, in, func(p rules.Page, n rules.AxeNode) *rules.Fix {
		if docs[p.URL] == nil {
			docs[p.URL] = domutil.Parse(p.HTML)
		}
		if t := fixes.Tag(n.HTML); t != nil && domutil.IsElement(t, "svg") {
			return svgFix(n.HTML)
		}
		return fixFor(imgBySrc(docs[p.URL], n.HTML), n.HTML)
	})
	for _, p := range in.Pages {
		res.Findings = append(res.Findings, fileNameFindings(p)...)
		res.Findings = append(res.Findings, emptyAltOnlyFindings(p)...)
	}
	if len(res.Findings) > 0 {
		res.State = rules.Failed
	}
	return res, nil
}

func fileNameFindings(p rules.Page) []rules.Finding {
	doc := domutil.Parse(p.HTML)
	var out []rules.Finding
	domutil.Walk(doc, func(n *html.Node) bool {
		if !domutil.IsElement(n, "img") {
			return true
		}
		if domutil.NotRendered(n) { // W1
			return false
		}
		alt, ok := domutil.Attr(n, "alt")
		alt = strings.TrimSpace(alt)
		if ok && alt != "" && (fileNameAlt.MatchString(alt) || cameraAlt.MatchString(alt)) {
			out = append(out, rules.Finding{
				PageURL: p.URL, Selector: domutil.Selector(n), Snippet: domutil.OpeningTag(n), Sub: "filename-alt", Fix: fixFor(n, domutil.OpeningTag(n)),
			})
		}
		return true
	})
	return out
}

// emptyAltOnlyFindings implements A2 Logic 2 (fieldtest-1 W3): alt="" is fine for a decorative image, but not when
// the image is the only content of a link or button. Such a control has no accessible name; the finding points at
// the image, whose alt text is the fix. Controls with an image without any alt are left to axe (image-alt), and
// controls without images are not A2's business (link name, see open questions).
func emptyAltOnlyFindings(p rules.Page) []rules.Finding {
	doc := domutil.Parse(p.HTML)
	ids := map[string]*html.Node{}
	domutil.Walk(doc, func(n *html.Node) bool {
		if id, ok := domutil.Attr(n, "id"); ok && n.Type == html.ElementNode {
			ids[id] = n
		}
		return true
	})
	var out []rules.Finding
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
		}
		return false // nested controls are invalid HTML; the outer one decides
	})
	return out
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
