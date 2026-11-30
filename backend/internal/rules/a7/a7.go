// Package a7 implements rule A7 "Link and button names". Spec: specs/rules/A7-control-names.md
package a7

import (
	"context"
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/fixes"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/axecheck"
)

var axeIDs = []string{"link-name", "button-name"}

const noteIncomplete = "Einige Links ließen sich nicht automatisch prüfen – bitte selbst prüfen."

type Rule struct{}

func New() Rule { return Rule{} }

func (Rule) Meta() rules.Meta {
	return rules.Meta{
		ID: "A7", Name: "Link and button names", NameDe: "Link- und Buttonnamen", Area: "accessibility", Severity: rules.Warning,
		SummaryDe:     "Ein Link oder eine Schaltfläche hat keinen Namen, den Screenreader vorlesen können.",
		ExplanationDe: "Links und Schaltflächen brauchen einen Namen, den Screenreader vorlesen. Ein Symbol allein (z. B. ein Logo oder ein Pfeil) reicht nicht.",
	}
}

// Check combines axe-core link-name/button-name (Logic 1, 3) with the empty-alt-only-content DOM check (Logic 2).
func (Rule) Check(_ context.Context, in rules.Input) (rules.Result, error) {
	var own []rules.Finding
	flagged := map[string]map[string]bool{} // page URL → opening tags of controls with an empty-alt finding
	for _, p := range in.Pages {
		fs, controls := emptyAltOnlyFindings(p)
		own = append(own, fs...)
		flagged[p.URL] = controls
	}
	res := axecheck.Check(axeIDs, in, func(p rules.Page, n rules.AxeNode) *rules.Fix { return fixFor(n.HTML) })
	kept := res.Findings[:0]
	for _, f := range res.Findings {
		if t := fixes.Tag(f.Snippet); t != nil && flagged[f.PageURL][domutil.OpeningTag(t)] {
			continue // the same control: the empty-alt finding has the better fix
		}
		kept = append(kept, f)
	}
	res.Findings = append(kept, own...)
	switch {
	case len(res.Findings) > 0:
		res.State = rules.Failed
	case res.State == rules.NotAssessable && hasAxe(in):
		res.NoteDe = noteIncomplete
	}
	return res, nil
}

func hasAxe(in rules.Input) bool {
	for _, p := range in.Pages {
		if p.Axe != nil {
			return true
		}
	}
	return false
}

// socialNames maps the registrable host of a social network to the name a screen reader should read (A7 fix).
var socialNames = map[string]string{
	"instagram.com": "Instagram", "facebook.com": "Facebook", "fb.com": "Facebook", "x.com": "X", "twitter.com": "X",
	"youtube.com": "YouTube", "youtu.be": "YouTube", "tiktok.com": "TikTok", "pinterest.com": "Pinterest",
	"pinterest.de": "Pinterest", "linkedin.com": "LinkedIn", "xing.com": "XING", "whatsapp.com": "WhatsApp",
	"wa.me": "WhatsApp", "threads.net": "Threads", "vimeo.com": "Vimeo", "t.me": "Telegram",
}

// fixFor is the fix for an axe link-name/button-name node (spec A7 "Fix templates"): an aria-label on the control.
func fixFor(snippet string) *rules.Fix {
	t := fixes.Tag(snippet)
	if t == nil {
		return nil
	}
	label, labelDe := "Funktion der Schaltfläche", "Name der Schaltfläche"
	if domutil.IsElement(t, "a") || attr(t, "role") == "link" {
		label, labelDe = "Ziel des Links", "Name des Links"
		if name := socialName(attr(t, "href")); name != "" {
			label = name
		}
	}
	note := "Beschriftung bitte anpassen."
	if iconFont(t) {
		note += ` Das Symbol selbst mit aria-hidden="true" ausblenden.`
	}
	return fixes.FromTemplate(rules.FixTemplate{
		TextDe: "Gib dem Element einen Namen, den Screenreader vorlesen.", Code: `aria-label="{{label}}"`,
		After:  fixes.SetAttr(snippet, "aria-label", "{{label}}"),
		Params: []rules.FixParam{{Name: "label", Kind: "text", LabelDe: labelDe, Value: label, Check: "alt"}},
	}, note, nil)
}

func attr(n *html.Node, key string) string {
	v, _ := domutil.Attr(n, key)
	return v
}

func socialName(href string) string {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	for h, name := range socialNames {
		if host == h || strings.HasSuffix(host, "."+h) {
			return name
		}
	}
	return ""
}

// iconFont: the control's content is an icon-font glyph (<i>/<span> with an icon class), not an inline SVG.
func iconFont(n *html.Node) bool {
	found, svg := false, false
	domutil.Walk(n, func(c *html.Node) bool {
		switch {
		case domutil.IsElement(c, "svg"):
			svg = true
		case c != n && domutil.IsElement(c, "i", "span"):
			cls := " " + strings.ToLower(attr(c, "class")) + " "
			if strings.Contains(cls, "icon") || strings.Contains(cls, " fa ") || strings.Contains(cls, " fa-") || strings.Contains(cls, "glyph") || domutil.IsElement(c, "i") {
				found = true
			}
		}
		return true
	})
	return found && !svg
}
