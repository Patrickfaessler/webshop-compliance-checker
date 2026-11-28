package domutil

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Spec: RP-3b, RP-A6 — ids are written as escaped CSS identifiers, like CSS.escape.
func TestCSSEscapeIdent(t *testing.T) {
	cases := map[string]string{
		"main":   "main",
		"a.b":    `a\.b`,
		"x:y[0]": `x\:y\[0\]`,
		"1x":     `\31 x`,
		"-1":     `-\31 `,
		"-":      `\-`,
		"a b":    `a\ b`,
		"ü-ok_1": "ü-ok_1",
		"a\x00b": "a�b",
	}
	for in, want := range cases {
		if got := CSSEscapeIdent(in); got != want {
			t.Errorf("CSSEscapeIdent(%q) = %q, want %q", in, got, want)
		}
	}
}

// Spec: RP-3b — Selector uses the escaped id.
func TestSelectorEscapesID(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(`<html><body><div id="a.b"><img src="x.png"></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	var img *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "img" {
			img = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if got, want := Selector(img), `#a\.b > img`; got != want {
		t.Errorf("Selector = %q, want %q", got, want)
	}
}

// Spec: W1 (fieldtest-1) — what counts as hidden (all rules) and as not rendered (A2, A4).
func TestHiddenAndNotRendered(t *testing.T) {
	doc := Parse(`<html><body>
<h2 id="vis">Sichtbar</h2>
<template><h5 id="tpl"></h5><input id="tplin"></template>
<dialog><h3 id="dlg">Filter</h3></dialog><dialog open><h3 id="dlgopen">Offen</h3></dialog>
<video><source id="src" src="a.mp4"><img id="fallback" src="a.jpg"></video>
<h2 id="marked" data-wcc-hidden="1"></h2><div data-wcc-hidden="1"><h4 id="inmarked">x</h4></div>
<div style="display:none"><input id="inline"></div>
<h1 id="ah" aria-hidden="true">A</h1><div aria-hidden="true"><h2 id="inah">B</h2></div><h1 id="ahnone" aria-hidden="true" style="display:none">C</h1>
</body></html>`)
	byID := map[string]*html.Node{}
	Walk(doc, func(n *html.Node) bool {
		if id, ok := Attr(n, "id"); ok {
			byID[id] = n
		}
		return true
	})
	for id, want := range map[string][2]bool{ // {Hidden, NotRendered}
		"vis": {false, false}, "tpl": {true, true}, "tplin": {true, true}, "dlg": {false, true}, "dlgopen": {false, false},
		"src": {false, false}, "fallback": {false, true}, "marked": {false, true}, "inmarked": {false, true}, "inline": {true, true},
	} {
		n := byID[id]
		if n == nil {
			t.Fatalf("%s not parsed", id)
		}
		if got := [2]bool{Hidden(n), NotRendered(n)}; got != want {
			t.Errorf("%s: Hidden, NotRendered = %v, want %v", id, got, want)
		}
	}
	for id, want := range map[string]bool{"vis": false, "ah": true, "inah": true, "ahnone": false, "tpl": false} {
		if n := byID[id]; n != nil && ShownButAriaHidden(n) != want {
			t.Errorf("%s: ShownButAriaHidden = %v, want %v", id, !want, want)
		}
	}
	if got := OpeningTag(byID["marked"]); got != `<h2 id="marked">` {
		t.Errorf("OpeningTag keeps the mark: %s", got)
	}
	if s, ok := StripHiddenMark(`<img data-wcc-hidden="1" src="a.jpg">`); !ok || s != `<img src="a.jpg">` {
		t.Errorf("StripHiddenMark = %q, %v", s, ok)
	}
	if _, ok := StripHiddenMark(`<img src="a.jpg">`); ok {
		t.Error("StripHiddenMark found a mark that is not there")
	}
}
