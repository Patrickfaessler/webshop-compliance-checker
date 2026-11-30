// Package a6 implements rule A6 "Page language declared".
// Spec: specs/rules/A6-html-lang.md
package a6

import (
	"context"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/fixes"
	"compliancechecker/internal/rules"
)

// langTag accepts a well-formed BCP 47 shape: primary subtag of 2-3 letters,
// followed by subtags of 1-8 alphanumerics (A6-1, A6-4). It does not check the IANA registry.
var langTag = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{1,8})*$`)

// Rule is the A6 check.
type Rule struct{}

// New returns the rule.
func New() Rule { return Rule{} }

// Meta implements rules.Rule.
func (Rule) Meta() rules.Meta {
	return rules.Meta{
		ID:            "A6",
		Name:          "Page language declared",
		NameDe:        "Seitensprache angegeben",
		Area:          "accessibility",
		Severity:      rules.Notice,
		AIFallback:    false,
		SummaryDe:     "Die Seite gibt ihre Sprache nicht an (lang-Attribut fehlt oder ist ungültig).",
		ExplanationDe: "Die Seite sagt nicht, in welcher Sprache sie geschrieben ist. Screenreader wissen dann nicht, wie sie den Text aussprechen sollen.",
	}
}

// Check implements rules.Rule. Fully deterministic (decided_by: structural).
func (Rule) Check(_ context.Context, in rules.Input) (rules.Result, error) {
	res := rules.Result{DecidedBy: rules.DecidedStructural}
	helpers := helperDocuments(in.Pages)
	checked := 0
	for _, p := range in.Pages {
		htmlEl, ok := findHTMLElement(p.HTML)
		if !ok {
			continue // not an HTML document; ignored
		}
		checked++
		lang, _ := attr(htmlEl, "lang")
		if !valid(lang) {
			f := rules.Finding{
				PageURL:  p.URL,
				Selector: "html",
				Snippet:  openingTag(htmlEl),
				Fix:      langFix(htmlEl, openingTag(htmlEl)),
			}
			if helpers[pageKey(p.URL)] { // W7 D9: the owner must find the popup file
				f.Sub = "helper-document"
				f.Fix.NoteDe = strings.TrimSpace(noteHelper + " " + f.Fix.NoteDe)
			}
			res.Findings = append(res.Findings, f)
		}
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

func valid(lang string) bool {
	return langTag.MatchString(strings.TrimSpace(lang))
}

func findHTMLElement(src string) (*html.Node, bool) {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return nil, false
	}
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "html" {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return found, found != nil
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

// openingTag rebuilds the opening tag of n as shown in the finding snippet.
func openingTag(n *html.Node) string {
	var b strings.Builder
	b.WriteString("<")
	b.WriteString(n.Data)
	for _, a := range n.Attr {
		b.WriteString(" ")
		b.WriteString(a.Key)
		b.WriteString(`="`)
		b.WriteString(a.Val)
		b.WriteString(`"`)
	}
	b.WriteString(">")
	return b.String()
}

// langOptions are the languages offered in the app (FX-2a): the EU languages most shops use first.
var langOptions = []string{"de", "en", "fr", "it", "es", "nl", "pl", "cs", "da", "sv", "pt", "hu", "ro", "sl", "hr", "sk"}

// langFix suggests the lang attribute from the page text (spec A6 "Fix templates"); the language is a select
// parameter (FX-2), snippet the opening html tag ("Vorher", FX-1b).
func langFix(htmlEl *html.Node, snippet string) *rules.Fix {
	lang, sure := fixes.DetectLang(domutil.VisibleText(htmlEl))
	note := ""
	if !sure {
		lang, note = "de", "Sprache bitte anpassen."
	}
	return fixes.FromTemplate(rules.FixTemplate{
		TextDe: "Setze das Attribut lang im html-Element.", Code: `<html lang="{{lang}}">`,
		After:  fixes.SetAttr(snippet, "lang", "{{lang}}"),
		Params: []rules.FixParam{{Name: "lang", Kind: "select", LabelDe: "Sprache der Seite", Value: lang, Options: langOptions, Check: "lang"}},
	}, note, nil)
}
