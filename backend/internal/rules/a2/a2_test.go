package a2

import (
	"context"
	"strings"
	"testing"

	"compliancechecker/internal/rules"
)

func run(t *testing.T, htmlSrc string, axe *rules.AxeReport) rules.Result {
	t.Helper()
	res, err := New().Check(context.Background(), rules.Input{Pages: []rules.Page{{URL: "https://shop.at/", HTML: htmlSrc, Axe: axe}}})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// Spec: A2-3 — alt text that is a file name or camera name fails.
func TestFileNameAlt(t *testing.T) {
	clean := &rules.AxeReport{}
	for _, alt := range []string{"IMG_0012.jpg", "foto.png", "DSC1234", "image_7", "produkt-bild.webp", "Bild 12"} {
		res := run(t, `<html><body><img src="x" alt="`+alt+`"></body></html>`, clean)
		if res.State != rules.Failed || len(res.Findings) != 1 || res.Findings[0].Sub != "filename-alt" {
			t.Errorf("alt=%q: state=%s findings=%+v", alt, res.State, res.Findings)
		}
	}
	for _, alt := range []string{"Rotes T-Shirt", "Startseite", "Foto der Werkstatt in Salzburg", ""} {
		res := run(t, `<html><body><img src="x" alt="`+alt+`"></body></html>`, clean)
		if res.State == rules.Failed {
			t.Errorf("alt=%q must not fail: %+v", alt, res.Findings)
		}
	}
}

// Spec: A2-1 — axe violations (missing alt) fail the rule; selector and snippet come from axe.
func TestAxeViolation(t *testing.T) {
	rep := &rules.AxeReport{Violations: []rules.AxeResult{{ID: "image-alt", Nodes: []rules.AxeNode{{Selector: "img", HTML: `<img src="a.jpg">`}}}}}
	res := run(t, `<html><body><img src="a.jpg"></body></html>`, rep)
	if res.State != rules.Failed || res.Findings[0].Selector != "img" {
		t.Fatalf("%s %+v", res.State, res.Findings)
	}
}

// Spec: A2-2 — decorative images pass; no images is not applicable; axe missing is not assessable.
func TestStates(t *testing.T) {
	if s := run(t, `<html><body><img src="a" alt="" role="presentation"></body></html>`, &rules.AxeReport{}).State; s != rules.Passed {
		t.Errorf("decorative: %s", s)
	}
	if s := run(t, `<html><body></body></html>`, &rules.AxeReport{Inapplicable: axeIDs}).State; s != rules.NotApplicable {
		t.Errorf("no images: %s", s)
	}
	if s := run(t, `<html><body><img src="a" alt="Logo"></body></html>`, nil).State; s != rules.NotAssessable {
		t.Errorf("no axe: %s", s)
	}
	// a DOM finding is decisive even without axe
	if s := run(t, `<html><body><img src="a" alt="IMG_1.jpg"></body></html>`, nil).State; s != rules.Failed {
		t.Errorf("filename alt without axe: %s", s)
	}
}

func TestMeta(t *testing.T) {
	if m := New().Meta(); m.ID != "A2" || m.Severity != rules.Warning || m.AIFallback {
		t.Fatalf("%+v", m)
	}
}

// Spec: A2 Logic 2 (fieldtest-1 W3) — alt="" is valid only when the link or button has another name.
func TestEmptyAltOnlyContent(t *testing.T) {
	clean := &rules.AxeReport{}
	fail := map[string]string{
		"link":          `<a href="/geschenke"><img src="t.jpg" alt=""></a>`,
		"button":        `<button type="button"><img src="s.jpg" alt=""></button>`,
		"role-link":     `<span role="link" tabindex="0"><img src="s.jpg" alt=" "></span>`,
		"two-empty":     `<a href="/x"><img src="a.jpg" alt=""><img src="b.jpg" alt=""></a>`,
		"hidden-text":   `<a href="/x"><img src="a.jpg" alt=""><span style="display:none">Geschenke</span></a>`,
		"labelledby-no": `<a href="/x" aria-labelledby="missing"><img src="a.jpg" alt=""></a>`,
	}
	for name, body := range fail {
		res := run(t, `<html><body>`+body+`</body></html>`, clean)
		if res.State != rules.Failed || len(res.Findings) != 1 || res.Findings[0].Sub != "empty-alt-only-content" {
			t.Errorf("%s: state=%s findings=%+v", name, res.State, res.Findings)
			continue
		}
		if f := res.Findings[0]; f.Fix == nil || f.Fix.TextDe == "" || !strings.HasPrefix(f.Snippet, "<img") {
			t.Errorf("%s: finding %+v", name, f)
		}
	}
	pass := map[string]string{
		"text":        `<a href="/x"><img src="a.jpg" alt=""> Geschenke</a>`,
		"other-alt":   `<a href="/"><img src="i.svg" alt=""><img src="logo.png" alt="Lindenhof Startseite"></a>`,
		"aria-label":  `<a href="/x" aria-label="Geschenke"><img src="a.jpg" alt=""></a>`,
		"labelledby":  `<span id="l">Geschenke</span><a href="/x" aria-labelledby="l"><img src="a.jpg" alt=""></a>`,
		"title":       `<button title="Weiter"><img src="p.svg" alt=""></button>`,
		"svg-title":   `<a href="/x"><img src="a.jpg" alt=""><svg><title>Geschenke</title></svg></a>`,
		"no-link":     `<div><img src="deko.jpg" alt=""></div>`,
		"anchor-only": `<a name="top"><img src="a.jpg" alt=""></a>`,
		"template":    `<template><a href="/x"><img src="a.jpg" alt=""></a></template>`,
		"marked":      `<a href="/x" data-wcc-hidden="1"><img src="a.jpg" alt=""></a>`,
	}
	for name, body := range pass {
		if res := run(t, `<html><body>`+body+`</body></html>`, clean); res.State == rules.Failed {
			t.Errorf("%s must pass: %+v", name, res.Findings)
		}
	}
	// an image without any alt in the link is axe's finding (image-alt), not a second one here
	if res := run(t, `<html><body><a href="/x"><img src="a.jpg" alt=""><img src="b.jpg"></a></body></html>`, clean); len(res.Findings) != 0 {
		t.Errorf("missing alt left to axe: %+v", res.Findings)
	}
}
