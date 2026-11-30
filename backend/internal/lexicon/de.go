package lexicon

var de = List{
	Lang: "de",
	Links: map[Kind][]string{
		LegalNotice: {"impressum", "anbieterkennzeichnung", "offenlegung"},
		Privacy:     {"datenschutzerklärung", "datenschutz", "datenschutzhinweise"},
		Terms:       {"agb", "allgemeine geschäftsbedingungen", "geschäftsbedingungen", "verkaufsbedingungen", "lieferbedingungen", "nutzungsbedingungen"},
		Withdrawal:  {"widerrufsbelehrung", "widerrufsrecht", "widerrufsrichtlinie", "widerruf", "rücktrittsrecht", "rücktritt", "rückgabe", "rückerstattung"},
	},
	Generic: []string{"rechtliches", "rechtliche hinweise", "rechtliche informationen"},
	Sections: []Section{
		{"Verantwortlicher", []string{"verantwortlicher", "verantwortliche stelle", "verantwortlich"}},
		{"Zwecke und Rechtsgrundlage", []string{"rechtsgrundlage", "zweck", "art. 6"}},
		{"Empfänger", []string{"empfänger", "weitergabe", "auftragsverarbeiter"}},
		// W6: only words that name a period; "Löschung" alone is usually the right to erasure
		{"Speicherdauer", []string{"speicherdauer", "dauer der speicherung", "speicherfrist", "löschfrist", "aufbewahrungsfrist",
			"aufbewahrungsdauer", "aufbewahrungspflicht", "gelöscht, sobald", "gelöscht, wenn", "gelöscht, nachdem",
			"werden gelöscht", "gelöscht werden", "löschen wir", "gespeichert, bis", "gespeichert, solange",
			"so lange gespeichert", "solange gespeichert", "nach ablauf"}},
		{"Rechte der betroffenen Personen", []string{"ihre rechte", "auskunft", "berichtigung", "widerspruch", "datenübertragbarkeit", "betroffenenrechte"}},
		{"Beschwerderecht bei der Aufsichtsbehörde", []string{"beschwerde", "aufsichtsbehörde", "datenschutzbehörde"}},
	},
	Withdrawal:    []string{"widerrufsrecht", "widerrufen", "widerruf", "rücktrittsrecht", "rücktritt"},
	Periods:       []string{"14 tagen", "14 tage", "vierzehn tagen", "vierzehn tage", "14-tägig"},
	Exempt:        []string{"download", "digitale inhalte", "maßanfertigung", "versiegelt", "personalisiert"},
	EmailLabels:   []string{"e-mail", "email", "mail"},
	AddressLabels: []string{"anschrift", "adresse", "sitz", "postanschrift"},
	NameLabels:    []string{"inhaber", "inhaberin", "betreiber", "firmenname", "firma", "medieninhaber", "geschäftsführer", "unternehmen"},
}
