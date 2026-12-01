package a3

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/fixes"
	"compliancechecker/internal/rules"
)

// labelFix builds the A3 fix for a form field (spec A3 "Fix templates"). next numbers fields that need a new
// id (feld-1, feld-2, … per page); taken reports ids that already exist on the page. field is nil when the
// snippet could not be read (e.g. cut off by axe): then no code is suggested.
// snippet is the finding's snippet, the base of "Nachher" (FX-1b); the label text is adjustable (FX-2).
func labelFix(field *html.Node, snippet string, next func() int, taken func(string) bool) *rules.Fix {
	const text = "Gib dem Feld eine sichtbare Beschriftung."
	if field == nil {
		return &rules.Fix{TextDe: text, NoteDe: `Beschriftung mit <label for="…"> und der id des Feldes ergänzen.`}
	}
	attr := func(k string) string {
		v, _ := domutil.Attr(field, k)
		return strings.TrimSpace(v)
	}
	id, name, ph := attr("id"), attr("name"), attr("placeholder")
	typ := strings.ToLower(attr("type"))
	group := typ == "radio" || typ == "checkbox" // the name is shared by the whole group
	label, note := ph, ""
	if group {
		label, note = attr("value"), "Optionsgruppen zusätzlich mit <fieldset> und <legend> beschriften."
	}
	if label == "" && typ == "search" {
		label = "Suche" // German, also when the name is English ("search_q")
	}
	if label == "" && !group && hasWord(name) {
		label = humanize(name)
	}
	if label == "" {
		label = "Beschriftung"
		if note == "" {
			note = "Beschriftungstext bitte anpassen."
		}
	}
	missingID := id == ""
	if missingID {
		if name != "" && !group && !taken(name) {
			id = name
		} else {
			id = "feld-" + strconv.Itoa(next())
		}
	}
	ids := map[string]string{"id": id} // constant; only the label text is a parameter
	code := fixes.Fill(`<label for="{{id}}">{{labelText}}</label>`, ids)
	after := snippet
	if missingID {
		code += "\n" + fixes.Fill(`id="{{id}}" am Feld ergänzen`, ids)
		after = fixes.SetAttr(snippet, "id", fixes.Attr(id))
	}
	if after != "" {
		after = code[:strings.Index(code, "</label>")+len("</label>")] + "\n" + after
	}
	return fixes.FromTemplate(rules.FixTemplate{
		TextDe: text, Code: code, After: after,
		Params: []rules.FixParam{{Name: "labelText", Kind: "text", LabelDe: "Beschriftung", Value: label, Check: "label"}},
	}, note, &rules.FixPreview{Kind: "label", Value: label})
}

// humanize turns a field name into a label: "e_mail" → "E mail".
func humanize(name string) string {
	s := strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == '-' }), " ")
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// hasWord reports whether a field name contains a word of at least 3 letters; names like "q" or "s_q_x" make no
// useful label.
func hasWord(name string) bool {
	run := 0
	for _, r := range name {
		if unicode.IsLetter(r) {
			run++
			if run >= 3 {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}
