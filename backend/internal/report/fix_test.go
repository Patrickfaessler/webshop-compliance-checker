package report

import (
	"bytes"
	"strings"
	"testing"

	"compliancechecker/internal/rules"
)

// Spec: RP-13 — the JSON report carries explanation and fix per finding.
func TestReportJSONFix(t *testing.T) {
	sc := finished()
	sc.Findings[0].ExplanationDe = "Erklärung"
	sc.Findings[0].Fix = &rules.Fix{TextDe: "Ändere die Farbe.", Code: "color: #595959;"}
	r, err := Build(sc, nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := r.JSON()
	for _, want := range []string{`"explanationDe": "Erklärung"`, `"origin": "template"`, `"textDe": "Ändere die Farbe."`, `"code": "color: #595959;"`} {
		if !bytes.Contains(js, []byte(want)) {
			t.Errorf("JSON lacks %s: %s", want, js)
		}
	}
}

// Spec: RP-13 — every finding card shows the fix block with text, code and note.
func TestHTMLFixBlock(t *testing.T) {
	sc := finished()
	sc.Findings[0].Fix = &rules.Fix{TextDe: "Ändere die Farbe.", Code: "color: #595959;", NoteDe: "bitte prüfen"}
	r, _ := Build(sc, nil, t0)
	doc, err := r.HTML()
	if err != nil {
		t.Fatal(err)
	}
	s := string(doc)
	for _, want := range []string{`class="fix"`, "So können Sie es beheben", "(Vorlage)", "<p>Ändere die Farbe.</p>", "<pre><code>color: #595959;</code></pre>", "bitte prüfen"} {
		if !strings.Contains(s, want) {
			t.Errorf("HTML lacks %q", want)
		}
	}
}

// Spec: RP-13 — code built from page values cannot inject markup into the report (Review Focus 1).
func TestHTMLFixEscaped(t *testing.T) {
	sc := finished()
	sc.Findings[0].Fix = &rules.Fix{TextDe: "t", Code: `<label for="x">&#34;&gt;&lt;script&gt;</label>`}
	r, _ := Build(sc, nil, t0)
	doc, _ := r.HTML()
	if strings.Contains(string(doc), "<script") || strings.Contains(string(doc), `<label for="x">`) {
		t.Errorf("fix code not escaped in HTML")
	}
}

// Spec: RP-13 — the text PDF fallback prints the fix.
func TestPDFFallbackFix(t *testing.T) {
	sc := finished()
	sc.Findings[0].Fix = &rules.Fix{TextDe: "Ändere die Farbe.", Code: "color: #595959;"}
	r, _ := Build(sc, nil, t0)
	b, err := r.PDF(PDFOptions{Uncompressed: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("Vorschlag: \xc4ndere die Farbe.")) || !bytes.Contains(b, []byte("color: #595959;")) {
		t.Error("fix missing in PDF")
	}
}

// Spec: FX-1b — the fix block shows the "Nachher" snippet, escaped; the JSON report carries it.
func TestHTMLFixAfter(t *testing.T) {
	sc := finished()
	sc.Findings[0].Fix = &rules.Fix{TextDe: "t", Code: `alt="Tee"`, After: `<img src="a.png" alt="Tee">`}
	r, _ := Build(sc, nil, t0)
	doc, _ := r.HTML()
	if !strings.Contains(string(doc), `Nachher:`) || !strings.Contains(string(doc), `&lt;img src=&#34;a.png&#34; alt=&#34;Tee&#34;&gt;`) {
		t.Errorf("after snippet missing or unescaped")
	}
	js, _ := r.JSON()
	if !bytes.Contains(js, []byte(`"after": "\u003cimg src=`)) {
		t.Errorf("JSON lacks after: %s", js)
	}
}

// Spec: FX-3 — the "where" sentence appears in the fix block.
func TestHTMLFixWhere(t *testing.T) {
	sc := finished()
	sc.Findings[0].Fix = &rules.Fix{TextDe: "t", WhereDe: "Shopify: meist unter Einstellungen → Sprachen."}
	r, _ := Build(sc, nil, t0)
	doc, _ := r.HTML()
	if !strings.Contains(string(doc), "Shopify: meist unter Einstellungen → Sprachen.") {
		t.Error("whereDe missing in HTML")
	}
}
