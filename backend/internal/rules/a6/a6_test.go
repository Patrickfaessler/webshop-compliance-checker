package a6

import (
	"context"
	"strings"
	"testing"

	"compliancechecker/internal/rules"
)

func check(t *testing.T, pages ...string) rules.Result {
	t.Helper()
	in := rules.Input{}
	for i, h := range pages {
		in.Pages = append(in.Pages, rules.Page{URL: "https://shop.example/p" + string(rune('0'+i)), HTML: h})
	}
	res, err := New().Check(context.Background(), in)
	if err != nil {
		t.Fatalf("Check returned error: %v", err)
	}
	return res
}

func TestCheck(t *testing.T) {
	tests := []struct {
		spec  string
		name  string
		pages []string
		want  rules.State
	}{
		{"A6-1", "lang=de passes", []string{`<!DOCTYPE html><html lang="de"><head></head><body></body></html>`}, rules.Passed},
		{"A6-2", "missing lang fails", []string{`<!DOCTYPE html><html><head></head><body></body></html>`}, rules.Failed},
		{"A6-3", "empty lang fails", []string{`<html lang=""><body></body></html>`}, rules.Failed},
		{"A6-3", "malformed lang fails", []string{`<html lang="deutsch"><body></body></html>`}, rules.Failed},
		{"A6-3", "whitespace only fails", []string{`<html lang="  "><body></body></html>`}, rules.Failed},
		{"A6-4", "region subtag passes", []string{`<html lang="de-AT"><body></body></html>`}, rules.Passed},
		{"A6", "one bad page among good ones fails", []string{`<html lang="de"></html>`, `<html></html>`}, rules.Failed},
		{"A6", "no pages is not assessable", nil, rules.NotAssessable},
	}
	for _, tt := range tests {
		t.Run(tt.spec+" "+tt.name, func(t *testing.T) { // Spec: see tt.spec
			if got := check(t, tt.pages...).State; got != tt.want {
				t.Fatalf("state = %s, want %s", got, tt.want)
			}
		})
	}
}

// Spec: A6-2 — finding carries selector `html` and the opening tag as snippet.
func TestFindingLocation(t *testing.T) {
	res := check(t, `<!DOCTYPE html><html class="no-js"><body></body></html>`)
	if len(res.Findings) != 1 {
		t.Fatalf("findings = %d, want 1", len(res.Findings))
	}
	f := res.Findings[0]
	if f.Selector != "html" {
		t.Errorf("selector = %q, want html", f.Selector)
	}
	if f.Snippet != `<html class="no-js">` {
		t.Errorf("snippet = %q", f.Snippet)
	}
	if res.DecidedBy != rules.DecidedStructural {
		t.Errorf("decided_by = %s, want structural", res.DecidedBy)
	}
}

// Spec: A6 Meta — severity notice (weight 1), no AI fallback.
func TestMeta(t *testing.T) {
	m := New().Meta()
	if m.ID != "A6" || m.Severity != rules.Notice || m.AIFallback {
		t.Fatalf("unexpected meta: %+v", m)
	}
}

// Spec: A6 helper documents (W7 D9) — a page reached only from a lightbox link or an iframe is still judged, and its
// finding names it "Hilfsdokument (in einem Popup geöffnet)"; a page also linked normally is a plain page.
func TestHelperDocument(t *testing.T) {
	const noLang = `<html><body><p>Größentabelle</p></body></html>`
	const helper = "Hilfsdokument (in einem Popup geöffnet)"
	for _, c := range []struct {
		name, start string
		want        bool
	}{
		{"lightbox", `<html lang="de"><body><a href="/p1" data-lightbox="size">Größentabelle</a></body></html>`, true},
		{"fancybox-class", `<html lang="de"><body><a href="p1" class="btn fancybox">Größentabelle</a></body></html>`, true},
		{"iframe", `<html lang="de"><body><iframe src="https://shop.example/p1"></iframe></body></html>`, true},
		{"also-plain-link", `<html lang="de"><body><a href="/p1" data-lightbox="size">Tabelle</a> <a href="/p1">Tabelle</a></body></html>`, false},
		{"plain-link", `<html lang="de"><body><a href="/p1">Größentabelle</a></body></html>`, false},
	} {
		res := check(t, c.start, noLang)
		if res.State != rules.Failed || len(res.Findings) != 1 {
			t.Fatalf("%s: %+v", c.name, res)
		}
		f := res.Findings[0]
		got := f.Sub == "helper-document" && f.Fix != nil && strings.HasPrefix(f.Fix.NoteDe, helper)
		if got != c.want {
			t.Errorf("%s: helper = %v, want %v (sub %q, fix %+v)", c.name, got, c.want, f.Sub, f.Fix)
		}
	}
}
