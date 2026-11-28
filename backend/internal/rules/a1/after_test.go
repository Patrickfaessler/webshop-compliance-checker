package a1

import (
	"testing"

	"compliancechecker/internal/fixes"
	"compliancechecker/internal/rules"
)

// Spec: FX-1b, FX-2a, FX-1c — A1 has an adjustable colour, a "Nachher" snippet and a style preview.
func TestA1FixTemplate(t *testing.T) {
	f := fixFor(rules.AxeNode{HTML: `<p class="price">9,90 €</p>`, Data: map[string]any{"fgColor": "#aaaaaa", "bgColor": "#ffffff", "expectedContrastRatio": "4.5:1"}})
	if f.Template == nil || len(f.Template.Params) != 1 {
		t.Fatalf("template = %+v", f.Template)
	}
	p := f.Template.Params[0]
	if p.Name != "suggestedFg" || p.Kind != "color" || p.Check != "contrast" || p.Context["bg"] != "#ffffff" || p.Context["min"] != "4.5" {
		t.Errorf("param = %+v", p)
	}
	if want := `<p class="price" style="color: ` + p.Value + `;">9,90 €</p>`; f.After != want {
		t.Errorf("after = %q, want %q", f.After, want)
	}
	if f.Preview == nil || f.Preview.Kind != "style" || f.Preview.Value != p.Value {
		t.Errorf("preview = %+v", f.Preview)
	}
	// the filled defaults are exactly the template filled with the defaults (what the app shows first)
	vals := fixes.Values(f.Template.Params)
	if fixes.Fill(f.Template.TextDe, vals) != f.TextDe || fixes.Fill(f.Template.Code, vals) != f.Code {
		t.Error("template and filled fix disagree")
	}
}
