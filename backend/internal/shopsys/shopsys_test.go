package shopsys

import (
	"testing"

	"compliancechecker/internal/rules"
)

func page(html string) rules.Page { return rules.Page{URL: "https://s.example/", HTML: html} }

// Spec: C-6f — shop systems by signature; C-6d — shop signals.
func TestDetect(t *testing.T) {
	cases := []struct {
		name   string
		pages  []rules.Page
		system string
		shop   bool
	}{
		{"woocommerce", []rules.Page{page(`<body class="woocommerce-page"><link href="/wp-content/plugins/woocommerce/x.css"></body>`)}, "WooCommerce", true},
		{"shopify", []rules.Page{page(`<script src="https://cdn.shopify.com/s/files/x.js"></script>`)}, "Shopify", true},
		{"shopware", []rules.Page{page(`<meta name="author" content="Shopware AG"><link href="/bundles/storefront/x.css">`)}, "Shopware", true},
		{"wordpress blog", []rules.Page{page(`<link href="/wp-content/themes/x/style.css"><a href="/blog">Blog</a>`)}, "WordPress", false},
		{"wix with cart link", []rules.Page{page(`<img src="https://static.wixstatic.com/a.png"><a href="/cart-page">Warenkorb</a>`)}, "Wix", true},
		{"custom shop with product data", []rules.Page{page(`<script type="application/ld+json">{"@type": "Product","name":"Tee"}</script>`)}, "", true},
		{"cart only on second page", []rules.Page{page(`<p>Willkommen</p>`), page(`<button>In den Warenkorb</button>`)}, "", true},
		{"plain site", []rules.Page{page(`<h1>Verein</h1><a href="/kontakt">Kontakt</a>`)}, "", false},
	}
	for _, c := range cases {
		got := Detect(c.pages)
		if got.System != c.system || got.IsShop != c.shop {
			t.Errorf("%s: got %+v, want system %q shop %v", c.name, got, c.system, c.shop)
		}
	}
}
