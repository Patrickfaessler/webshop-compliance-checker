package shopsys

import (
	"testing"

	"compliancechecker/internal/rules"
)

// Spec: C-6g (W7 D9) — a site counts as aimed at the EU when a page shows an EU language, an EU currency or shipping
// to an EU country; plain English without an EU region does not count.
func TestEUTargeted(t *testing.T) {
	for _, c := range []struct {
		name, html string
		want       bool
	}{
		{"german", `<html lang="de"><body><p>Preis 9,90</p></body></html>`, true},
		{"german-swiss", `<html lang="de-CH"><body><p>CHF 9.90</p></body></html>`, true},
		{"us", `<html lang="en-US"><body><p>Price $19.99. We ship within the United States.</p></body></html>`, false},
		{"no-lang-dollar", `<html><body><p>$5</p></body></html>`, false},
		{"uk-pound", `<html lang="en-GB"><body><p>£20</p></body></html>`, false},
		{"euro-sign", `<html lang="en"><body><p>Price €19.99</p></body></html>`, true},
		{"eur-code", `<html lang="en"><body><p>Price 19.99 EUR</p></body></html>`, true},
		{"zloty", `<html lang="en"><body><p>Cena 49 zł</p></body></html>`, true},
		{"jsonld-currency", `<html lang="en"><head><script type="application/ld+json">{"@type":"Offer","priceCurrency":"PLN"}</script></head><body><p>49</p></body></html>`, true},
		{"irish-english", `<html lang="en-IE"><body><p>Hello</p></body></html>`, true},
		{"ships-germany", `<html lang="en-US"><body><p>$20. We ship to Germany and Austria.</p></body></html>`, true},
		{"versand-oesterreich", `<html lang="en"><body><p>Versand nach Österreich</p></body></html>`, true},
		{"currency-in-script-only", `<html lang="en-US"><body><p>$20</p><script>var c = "EUR";</script></body></html>`, false},
	} {
		if got := EUTargeted([]rules.Page{{URL: "https://shop.example/", HTML: c.html}}); got != c.want {
			t.Errorf("%s: EUTargeted = %v, want %v", c.name, got, c.want)
		}
	}
	us := rules.Page{URL: "https://shop.example/", HTML: `<html lang="en-US"><body><p>$5</p></body></html>`}
	eu := rules.Page{URL: "https://shop.example/shipping", HTML: `<html lang="en-US"><body><p>Delivery to France: 5 €</p></body></html>`}
	if !EUTargeted([]rules.Page{us, eu}) {
		t.Error("one EU signal on any page must count")
	}
}
