// Package shopsys recognises the shop system of a site and whether it is a shop at all.
// Spec: specs/05-crawler.md C-6d (not a shop), C-6f (shop system detection).
package shopsys

import (
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/rules"
)

// signature marks one system. shop=false for site builders that may or may not run a store (Wix, Squarespace,
// Jimdo, WordPress without WooCommerce): they name the system but do not prove a shop.
type signature struct {
	name  string
	signs []string // lowercase substrings of the HTML
	shop  bool
}

// Order matters: WooCommerce before plain WordPress.
var signatures = []signature{
	{"WooCommerce", []string{"woocommerce", "wc-block-", "wp-content/plugins/woocommerce"}, true},
	{"Shopify", []string{"cdn.shopify.com", "shopify.theme", "myshopify.com"}, true},
	{"Shopware", []string{"content=\"shopware", "/bundles/storefront/", "shopware"}, true},
	{"Magento / Adobe Commerce", []string{"mage/cookies", "magento_", "data-mage-init"}, true},
	{"JTL-Shop", []string{"jtl-shop", "content=\"jtl", "jtl_token"}, true},
	{"PrestaShop", []string{"prestashop", "content=\"prestashop"}, true},
	{"Gambio", []string{"gambio", "gx-compatibility"}, true},
	{"OXID eShop", []string{"oxid esales", "oxid eshop", "/out/flow/"}, true},
	{"BigCommerce", []string{"cdn11.bigcommerce.com", "bigcommerce"}, true},
	{"Ecwid", []string{"app.ecwid.com", "ecwid"}, true},
	{"Wix", []string{"static.wixstatic.com", "wix.com website builder", "x-wix-"}, false},
	{"Squarespace", []string{"static1.squarespace.com", "squarespace"}, false},
	{"Jimdo", []string{"jimdo", "jimstatic.com"}, false},
	{"WordPress", []string{"wp-content/", "wp-includes/"}, false},
}

// cartWords in a link URL or text mean the site has a cart or checkout (C-6d).
var cartWords = []string{
	"warenkorb", "cart", "basket", "checkout", "kasse", "panier", "carrello", "carrito", "winkelwagen", "koszyk",
	"in den warenkorb", "add to cart", "zur kasse",
}

// Detect looks at all crawled pages. The system is the first signature found on any page (generator meta or
// asset URLs); IsShop needs a shop system, product data (schema.org Product/Offer) or a cart/checkout link.
func Detect(pages []rules.Page) rules.Site {
	var site rules.Site
	for _, p := range pages {
		l := strings.ToLower(p.HTML)
		if site.System == "" {
			for _, s := range signatures {
				if containsAny(l, s.signs) {
					site.System = s.name
					if s.shop {
						site.IsShop = true
					}
					break
				}
			}
		}
		if !site.IsShop && (productData(l) || cartLink(p)) {
			site.IsShop = true
		}
		if site.System != "" && site.IsShop {
			break
		}
	}
	return site
}

func containsAny(s string, subs []string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// productData finds schema.org Product/Offer in JSON-LD or microdata.
func productData(l string) bool {
	return strings.Contains(l, "schema.org/product") || strings.Contains(l, "schema.org/offer") ||
		strings.Contains(l, `"@type":"product"`) || strings.Contains(l, `"@type": "product"`) ||
		strings.Contains(l, `"@type":"offer"`) || strings.Contains(l, `"@type": "offer"`)
}

// cartLink finds a link or button whose URL or text names a cart or checkout.
func cartLink(p rules.Page) bool {
	found := false
	domutil.Walk(domutil.Parse(p.HTML), func(n *html.Node) bool {
		if found {
			return false
		}
		if domutil.IsElement(n, "a") || domutil.IsElement(n, "button") {
			href, _ := domutil.Attr(n, "href")
			t := strings.ToLower(href + " " + domutil.Text(n))
			if containsAny(t, cartWords) {
				found = true
			}
			return false
		}
		return true
	})
	return found
}
