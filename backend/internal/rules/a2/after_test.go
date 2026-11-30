package a2

import "testing"

// Spec: FX-1b, FX-2a — the alt text is a parameter; "Nachher" is the img tag with alt; SVG gets aria-label.
func TestA2FixTemplate(t *testing.T) {
	f := fixFor(nil, `<img src="/tee.jpg" class="p">`)
	if f.Template == nil || f.Template.Params[0].Name != "alt" || f.Template.Params[0].Check != "alt" {
		t.Fatalf("template = %+v", f.Template)
	}
	if f.After != `<img src="/tee.jpg" class="p" alt="Beschreibung des Bildes">` || f.Code != `alt="Beschreibung des Bildes"` {
		t.Errorf("after = %q code = %q", f.After, f.Code)
	}
	s := svgFix(`<svg role="img" viewBox="0 0 1 1">`)
	if s.After != `<svg role="img" viewBox="0 0 1 1" aria-label="Beschreibung der Grafik">` {
		t.Errorf("svg after = %q", s.After)
	}
}
