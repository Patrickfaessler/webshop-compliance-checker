package fixes

// FX-3: one plain sentence on where a change is usually made in a known shop system. "meist": the owner's theme
// may differ, the sentence never claims to be exact. Unknown system or kind → "".

type changeKind string

const (
	kindCSS    changeKind = "css"
	kindAlt    changeKind = "alt"
	kindMarkup changeKind = "markup"
	kindLang   changeKind = "lang"
	kindLegal  changeKind = "legal"
)

var whereTexts = map[string]map[changeKind]string{
	"WooCommerce": {
		kindCSS:    "WooCommerce: meist unter Design → Customizer → Zusätzliches CSS.",
		kindAlt:    "WooCommerce: den Alternativtext meist in der Mediathek beim jeweiligen Bild eintragen.",
		kindMarkup: "WooCommerce: meist im Seiten-Editor oder in einer Vorlage des (Child-)Themes.",
		kindLang:   "WooCommerce: die Sprache kommt meist aus Einstellungen → Allgemein → Sprache der Website.",
		kindLegal:  "WooCommerce: meist unter Seiten im WordPress-Backend (z. B. die Seite Impressum).",
	},
	"Shopify": {
		kindCSS:    "Shopify: meist unter Onlineshop → Themes → Anpassen → Theme-Einstellungen → Benutzerdefiniertes CSS.",
		kindAlt:    "Shopify: den Alternativtext meist beim Produkt unter Medien → Bild → Alternativtext eintragen.",
		kindMarkup: "Shopify: meist im Theme-Code unter Onlineshop → Themes → Code bearbeiten.",
		kindLang:   "Shopify: die Sprache kommt meist aus Einstellungen → Sprachen.",
		kindLegal:  "Shopify: meist unter Einstellungen → Richtlinien oder Onlineshop → Seiten.",
	},
	"Shopware": {
		kindCSS:    "Shopware: meist im eigenen (Child-)Theme unter Inhalte → Themes.",
		kindAlt:    "Shopware: den Alternativtext meist unter Inhalte → Medien beim jeweiligen Bild eintragen.",
		kindMarkup: "Shopware: meist in einer Twig-Vorlage des (Child-)Themes oder in den Erlebniswelten.",
		kindLang:   "Shopware: die Sprache kommt meist aus Einstellungen → Verkaufskanäle → Sprachen.",
		kindLegal:  "Shopware: meist unter Inhalte → Shopseiten bzw. Erlebniswelten.",
	},
}

func kindOf(ruleID, sub string) changeKind {
	switch ruleID {
	case "A1":
		return kindCSS
	case "A2":
		return kindAlt
	case "A3", "A4", "A7":
		return kindMarkup
	case "A5":
		if sub == "no-focus-style" {
			return kindCSS
		}
		return kindMarkup
	case "A6":
		return kindLang
	case "R1", "R2", "R5":
		return kindLegal
	}
	return ""
}

// WhereDe returns the FX-3 sentence for a finding of ruleID/sub in the given shop system, or "".
func WhereDe(ruleID, sub, system string) string {
	return whereTexts[system][kindOf(ruleID, sub)]
}
