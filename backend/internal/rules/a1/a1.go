// Package a1 implements rule A1 "Text contrast". Spec: specs/rules/A1-contrast.md
package a1

import (
	"context"
	"strconv"
	"strings"

	"compliancechecker/internal/fixes"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/axecheck"
)

type Rule struct{}

func New() Rule { return Rule{} }

func (Rule) Meta() rules.Meta {
	return rules.Meta{
		ID: "A1", Name: "Text contrast", NameDe: "Textkontrast", Area: "accessibility", Severity: rules.Warning,
		SummaryDe:     "Text und Hintergrund haben zu wenig Kontrast.",
		ExplanationDe: "Text und Hintergrund sind zu ähnlich in der Farbe. Menschen mit Sehschwäche können den Text schlecht lesen. Logos und Markennamen sind von der Regel ausgenommen.",
	}
}

// Check relies on axe-core's color-contrast rule (4.5:1, large text 3:1).
// axe "incomplete" results (background images, overlaps) give not_assessable, never a violation (A1 Result mapping).
func (Rule) Check(_ context.Context, in rules.Input) (rules.Result, error) {
	res := axecheck.Check([]string{"color-contrast"}, in, func(_ rules.Page, n rules.AxeNode) *rules.Fix { return fixFor(n) })
	if res.State == rules.NotAssessable && hasAxe(in) {
		// W4: never a silent not_assessable (fieldtest-1: a consent backdrop made every check incomplete)
		res.NoteDe = noteIncomplete
		if incompleteReason(in, "pseudoContent") {
			res.NoteDe = notePseudo
		}
		for _, p := range in.Pages {
			if p.Overlay {
				res.NoteDe = noteOverlay
				break
			}
		}
	}
	return res, nil
}

const (
	noteIncomplete = "Der Kontrast ließ sich nicht automatisch messen (z. B. Text auf Bildern oder Verläufen) – bitte selbst prüfen."
	// axe gives up on every text above an ancestor's ::before/::after with a background (fieldtest-1: a page wrapper
	// with a decorative bar made all 50 pages not assessable)
	notePseudo  = "Der Kontrast ließ sich nicht automatisch messen, weil die Seite Hintergründe über CSS-Pseudo-Elemente (::before/::after) zeichnet – bitte selbst prüfen."
	noteOverlay = "Ein Cookie-Banner oder eine andere Ebene verdeckte die Seite, daher ließ sich der Kontrast nicht messen – bitte nach dem Schließen des Banners selbst prüfen."
)

func hasAxe(in rules.Input) bool {
	for _, p := range in.Pages {
		if p.Axe != nil {
			return true
		}
	}
	return false
}

// fixFor builds the A1 fix from axe's color-contrast check data (spec A1 "Fix templates", A1-3).
func fixFor(n rules.AxeNode) *rules.Fix {
	fg, _ := n.Data["fgColor"].(string)
	bg, _ := n.Data["bgColor"].(string)
	min := 4.5
	if e, ok := n.Data["expectedContrastRatio"].(string); ok {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(e, ":1"), 64); err == nil && v > 0 {
			min = v
		}
	}
	hex, _, ok := fixes.SuggestColor(fg, bg, min)
	if !ok {
		return &rules.Fix{
			TextDe: "Wähle eine Textfarbe mit ausreichend Kontrast zum Hintergrund.",
			NoteDe: "Hintergrund nicht eindeutig (z. B. Bild) – Kontrast bitte selbst prüfen.",
		}
	}
	// FX-2: the colour is adjustable; "ratio" is derived from it (one decimal, rounded down, fixes.RatioDe)
	t := rules.FixTemplate{
		TextDe: fixes.Fill("Ändere die Textfarbe von {{fg}} auf {{suggestedFg}} (Kontrast {{ratio}}:1).", map[string]string{"fg": fg}),
		Code:   "color: {{suggestedFg}};",
		After:  fixes.AddStyle(n.HTML, "color", "{{suggestedFg}}"), // FX-1b
		Params: []rules.FixParam{{Name: "suggestedFg", Kind: "color", LabelDe: "Textfarbe", Value: hex, Check: "contrast",
			Context: map[string]string{"bg": bg, "min": strconv.FormatFloat(min, 'f', -1, 64)}}},
	}
	return fixes.FromTemplate(t, "", &rules.FixPreview{Kind: "style", Prop: "color", Value: hex}) // FX-1c
}

// incompleteReason reports whether an incomplete color-contrast node of any page has axe's messageKey key.
func incompleteReason(in rules.Input, key string) bool {
	for _, p := range in.Pages {
		if p.Axe == nil {
			continue
		}
		for _, v := range p.Axe.Incomplete {
			if v.ID != "color-contrast" {
				continue
			}
			for _, n := range v.Nodes {
				if k, _ := n.Data["messageKey"].(string); k == key {
					return true
				}
			}
		}
	}
	return false
}
