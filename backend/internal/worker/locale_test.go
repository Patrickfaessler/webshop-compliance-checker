package worker

import (
	"strings"
	"testing"

	"compliancechecker/internal/rules"
)

// Spec: C-7d — a redirect to another locale or a language not matching the country domain gives a note.
func TestLocaleNote(t *testing.T) {
	cases := []struct {
		req, final, html, want string
	}{
		{"https://shop.example/", "https://shop.example/en-eu", `<html lang="en">`, "„/en-eu/“ weitergeleitet (Sprache der Seite: en)"},
		{"https://shop.example/de-at/", "https://shop.example/de-at/", `<html lang="de">`, ""},
		{"https://shop.example.de/", "https://shop.example.de/", `<html lang="en-GB">`, "Sprache „en“ ausgeliefert, obwohl die Adresse auf „de“"},
		{"https://shop.example.com/", "https://shop.example.com/", `<html lang="en">`, ""},
		{"https://shop.example/", "https://shop.example/collections/neu", `<html lang="de">`, ""}, // not a locale segment
	}
	for _, c := range cases {
		got := localeNote(rules.Page{RequestedURL: c.req, URL: c.final, HTML: c.html + "<body></body></html>"})
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s → %s: %q, want %q", c.req, c.final, got, c.want)
		}
		if got != "" && !strings.Contains(got, "möglicherweise eine andere Version") {
			t.Errorf("note without hint: %q", got)
		}
	}
}
