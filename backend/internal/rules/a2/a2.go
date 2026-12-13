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

// FileNameAlt reports whether a non-empty alt text is just a file or camera name (A2-3). The AI assistant skips
// such texts because A2 already reports them (AI-1a).
func FileNameAlt(alt string) bool {
	alt = strings.TrimSpace(alt)
	return alt != "" && (fileNameAlt.MatchString(alt) || cameraAlt.MatchString(alt))
}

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
		if ok && FileNameAlt(alt) {
			out = append(out, rules.Finding{
				PageURL: p.URL, Selector: domutil.Selector(n), Snippet: domutil.OpeningTag(n), Sub: "filename-alt", Fix: fixFor(n, domutil.OpeningTag(n)),
			})
		}
		return true
	})
	return out
}
