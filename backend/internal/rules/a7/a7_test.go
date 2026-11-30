package a7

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

func violation(id, nodeHTML string) *rules.AxeReport {
	return &rules.AxeReport{Violations: []rules.AxeResult{{ID: id, Nodes: []rules.AxeNode{{Selector: "a", HTML: nodeHTML}}}}}
}

// Spec: F8 — meta: id, German name, warning (weight 2, 04-scoring).
func TestMeta(t *testing.T) {
	m := New().Meta()
	if m.ID != "A7" || m.NameDe != "Link- und Buttonnamen" || m.Severity != rules.Warning || m.Area != "accessibility" ||
		m.ExplanationDe != "Links und Schaltflächen brauchen einen Namen, den Screenreader vorlesen. Ein Symbol allein (z. B. ein Logo oder ein Pfeil) reicht nicht." {
		t.Errorf("meta = %+v", m)
	}
}

// Spec: A7-1, A7-2, A7 result mapping — axe link-name / button-name violations fail with a fix.
func TestAxeViolations(t *testing.T) {
	link := `<a href="https://www.instagram.com/teehaus"><svg viewBox="0 0 24 24"><path d="M0 0h24v24H0z"></path></svg></a>`
	res := run(t, `<html><body>`+link+`</body></html>`, violation("link-name", link))
	if res.State != rules.Failed || len(res.Findings) != 1 || res.Findings[0].Sub != "link-name" {
		t.Fatalf("link: %+v", res)
	}
	f := res.Findings[0].Fix
	if f == nil || f.Code != `aria-label="Instagram"` || !strings.Contains(f.After, `aria-label="Instagram"`) {
		t.Errorf("link fix = %+v", f)
	}
	other := `<a href="/merkzettel"><svg><path d="M0 0"></path></svg></a>`
	if f := run(t, `<html><body>`+other+`</body></html>`, violation("link-name", other)).Findings[0].Fix; f == nil || f.Code != `aria-label="Ziel des Links"` || f.NoteDe != "Beschriftung bitte anpassen." {
		t.Errorf("generic link fix = %+v", f)
	}
	btn := `<button type="button"><i class="icon-cart"></i></button>`
	res = run(t, `<html><body>`+btn+`</body></html>`, violation("button-name", btn))
	if res.State != rules.Failed || res.Findings[0].Sub != "button-name" {
		t.Fatalf("button: %+v", res)
	}
	if f := res.Findings[0].Fix; f == nil || f.Code != `aria-label="Funktion der Schaltfläche"` || !strings.Contains(f.NoteDe, `aria-hidden="true"`) {
		t.Errorf("icon-font button fix = %+v", f)
	}
}

// Spec: A7 result mapping — incomplete → not_assessable with a note; no links → not_applicable; else passed.
func TestStates(t *testing.T) {
	inc := &rules.AxeReport{Incomplete: []rules.AxeResult{{ID: "link-name", Nodes: []rules.AxeNode{{HTML: "<a href=\"/\">"}}}}}
	if res := run(t, `<html><body><a href="/">x</a></body></html>`, inc); res.State != rules.NotAssessable ||
		res.NoteDe != "Einige Links ließen sich nicht automatisch prüfen – bitte selbst prüfen." {
		t.Errorf("incomplete: %+v", res)
	}
	na := &rules.AxeReport{Inapplicable: []string{"link-name", "button-name"}}
	if res := run(t, `<html><body><p>Text</p></body></html>`, na); res.State != rules.NotApplicable {
		t.Errorf("no controls: %s", res.State)
	}
	if res := run(t, `<html><body><a href="/">Start</a></body></html>`, &rules.AxeReport{}); res.State != rules.Passed {
		t.Errorf("named link: %s", res.State)
	}
	if res := run(t, `<html><body></body></html>`, nil); res.State != rules.NotAssessable {
		t.Errorf("no axe: %s", res.State)
	}
}

// Spec: A7-4 — nodes not rendered (C-8 mark) are not judged.
func TestHiddenNodeSkipped(t *testing.T) {
	axe := &rules.AxeReport{Violations: []rules.AxeResult{{ID: "link-name", Nodes: []rules.AxeNode{{HTML: `<a href="/x">`, Hidden: true}}}}}
	if res := run(t, `<html><body></body></html>`, axe); res.State == rules.Failed {
		t.Errorf("hidden node judged: %+v", res.Findings)
	}
}

// Spec: A7 Logic 2, A7-5 (moved from A2, fieldtest-1 W3) — alt="" is valid only when the link or button has another name.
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
	// an image without any alt in the link is A2's finding (axe image-alt), not one here
	if res := run(t, `<html><body><a href="/x"><img src="a.jpg" alt=""><img src="b.jpg"></a></body></html>`, clean); len(res.Findings) != 0 {
		t.Errorf("missing alt left to A2: %+v", res.Findings)
	}
}

// Spec: A7 Logic 2 — axe link-name flags the same control as empty-alt-only-content: one finding, the one with the
// better fix (alt text on the image).
func TestNoDoubleFinding(t *testing.T) {
	link := `<a href="/geschenke"><img src="t.jpg" alt=""></a>`
	res := run(t, `<html><body>`+link+`</body></html>`, violation("link-name", link))
	if len(res.Findings) != 1 || res.Findings[0].Sub != "empty-alt-only-content" {
		t.Errorf("findings = %+v", res.Findings)
	}
}
