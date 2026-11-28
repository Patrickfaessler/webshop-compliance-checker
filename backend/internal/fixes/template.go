package fixes

import (
	"math"
	"strconv"
	"strings"

	"compliancechecker/internal/rules"
)

// Values are the placeholder values of a template: each parameter's value plus the derived ones (FX-2c):
// a "contrast" parameter adds "ratio", the contrast of its colour on Context["bg"] in German notation.
// The app computes the same (frontend lib/fix_template.dart, parity test testdata/fill-cases.json).
func Values(params []rules.FixParam) map[string]string {
	vals := map[string]string{}
	for _, p := range params {
		vals[p.Name] = p.Value
		if p.Check == "contrast" {
			if r, ok := ContrastOf(p.Value, p.Context["bg"]); ok {
				vals["ratio"] = RatioDe(r)
			}
		}
	}
	return vals
}

// FromTemplate builds a fix from its template with the default values (FX-2a): the filled strings stay in
// TextDe/Code/After so the report and older clients keep working.
func FromTemplate(t rules.FixTemplate, noteDe string, preview *rules.FixPreview) *rules.Fix {
	vals := Values(t.Params)
	return &rules.Fix{
		TextDe: Fill(t.TextDe, vals), Code: Fill(t.Code, vals), After: Fill(t.After, vals), NoteDe: noteDe,
		Template: &t, Preview: preview,
	}
}

// ContrastOf is the WCAG contrast of two CSS colours; ok is false if one is not an opaque colour.
func ContrastOf(fg, bg string) (float64, bool) {
	fr, fgc, fb, ok1 := ParseColor(fg)
	br, bgc, bb, ok2 := ParseColor(bg)
	if !ok1 || !ok2 {
		return 0, false
	}
	return Contrast([3]uint8{fr, fgc, fb}, [3]uint8{br, bgc, bb}), true
}

// RatioDe formats a contrast ratio with one decimal, rounded down (never claims more than reached), German comma.
func RatioDe(r float64) string {
	return strings.Replace(strconv.FormatFloat(math.Floor(r*10)/10, 'f', 1, 64), ".", ",", 1)
}
