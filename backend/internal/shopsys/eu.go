package shopsys

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/rules"
)

// euLanguages are the official EU languages except English: English alone also means the US, the UK, Australia …,
// so it counts only with an EU region (en-IE, en-MT, en-DE …).
var euLanguages = []string{"bg", "cs", "da", "de", "el", "es", "et", "fi", "fr", "ga", "hr", "hu", "it", "lt", "lv",
	"mt", "nl", "pl", "pt", "ro", "sk", "sl", "sv"}

var euRegions = []string{"at", "be", "bg", "hr", "cy", "cz", "dk", "ee", "fi", "fr", "de", "gr", "hu", "ie", "it", "lv",
	"lt", "lu", "mt", "nl", "pl", "pt", "ro", "sk", "si", "es", "se"}

// euCurrencyCodes are the euro and the other currencies of EU member states.
var euCurrencyCodes = []string{"EUR", "PLN", "CZK", "HUF", "RON", "DKK", "SEK", "BGN"}

var (
	euCurrencyText = regexp.MustCompile(`€|\b(?:EUR|PLN|CZK|HUF|RON|DKK|SEK|BGN)\b|\d\s?zł|\d\s?Kč|\d\s?Ft\b|\d\s?lei\b|\d\s?лв`)
	jsonCurrency   = regexp.MustCompile(`"priceCurrency"\s*:\s*"([A-Za-z]{3})"`)
	euShipping     = regexp.MustCompile(`(?i)\b(?:versand|versenden|lieferung|liefern|ship|ships|shipping|delivery|deliver|delivers)\b[^.!?\n]{0,60}?` +
		`(?:deutschland|germany|österreich|austria|frankreich|france|italien|italy|spanien|spain|niederlande|netherlands|` +
		`belgien|belgium|luxemburg|luxembourg|polen|poland|tschechien|czech|dänemark|denmark|schweden|sweden|finnland|` +
		`finland|irland|ireland|portugal|griechenland|greece|ungarn|hungary|rumänien|romania|bulgarien|bulgaria|kroatien|` +
		`croatia|slowenien|slovenia|slowakei|slovakia|estland|estonia|lettland|latvia|litauen|lithuania|malta|zypern|` +
		`cyprus|europäische union|european union|\beu\b|europa|europe)`)
)

// EUTargeted reports whether any crawled page shows that the shop is aimed at customers in the EU: an EU language in
// <html lang>, a price in an EU currency (text, JSON-LD priceCurrency, product:price:currency meta) or shipping to an
// EU country. Spec: specs/05-crawler.md C-6g (W7 D9). Only a hint: no rule depends on it.
func EUTargeted(pages []rules.Page) bool {
	return slices.ContainsFunc(pages, euPage)
}

func euPage(p rules.Page) bool {
	doc := domutil.Parse(p.HTML)
	euSignal := false
	domutil.Walk(doc, func(n *html.Node) bool {
		switch {
		case euSignal:
			return false
		case domutil.IsElement(n, "html"):
			lang, _ := domutil.Attr(n, "lang")
			euSignal = euLang(lang)
		case domutil.IsElement(n, "meta"):
			prop, _ := domutil.Attr(n, "property")
			if prop == "product:price:currency" || prop == "og:price:currency" {
				v, _ := domutil.Attr(n, "content")
				euSignal = slices.Contains(euCurrencyCodes, strings.ToUpper(strings.TrimSpace(v)))
			}
		case domutil.IsElement(n, "script"):
			if t, _ := domutil.Attr(n, "type"); t == "application/ld+json" {
				for _, m := range jsonCurrency.FindAllStringSubmatch(domutil.Text(n), -1) {
					if slices.Contains(euCurrencyCodes, strings.ToUpper(m[1])) {
						euSignal = true
					}
				}
			}
		}
		return true
	})
	if euSignal {
		return true
	}
	text := domutil.VisibleText(doc)
	return euCurrencyText.MatchString(text) || euShipping.MatchString(text)
}

func euLang(tag string) bool {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(tag)), "-")
	if parts[0] == "" {
		return false
	}
	if slices.Contains(euLanguages, parts[0]) {
		return true
	}
	return len(parts) > 1 && slices.Contains(euRegions, parts[1])
}
