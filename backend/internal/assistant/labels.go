package assistant

// CheckNameDe is the German heading of a check in the report and the app (AI-3b).
var CheckNameDe = map[string]string{
	CheckA2: "Bildtexte (zu A2)",
	CheckA3: "Beschriftungen von Formularfeldern (zu A3)",
	CheckA7: "Namen von Buttons und Links (zu A7)",
	CheckR1: "Impressum inhaltlich (zu R1)",
	CheckR2: "Datenschutzerklärung inhaltlich (zu R2)",
	CheckR5: "AGB und Widerruf inhaltlich (zu R5)",
}

// VerdictDe are the German verdict labels (AI-2a).
var VerdictDe = map[string]string{VerdictOK: "passt", VerdictDoubtful: "fraglich", VerdictMismatch: "passt nicht"}

// missingDe are the German names of the items the legal checks may report as missing (prompts ai-r1/r2/r5).
var missingDe = map[string]string{
	"operator": "Betreiber", "address": "Anschrift", "email": "E-Mail", "register": "Firmenbuch-/Registernummer",
	"vat": "UID-Nummer", "consistency": "Angaben passen nicht zusammen",
	"controller": "Verantwortlicher", "purposes": "Zwecke", "legal_basis": "Rechtsgrundlagen",
	"recipients": "Empfänger/Drittländer", "storage_period": "Speicherdauer", "rights": "Betroffenenrechte",
	"right": "Widerrufsrecht", "period": "Frist von 14 Tagen", "how": "Art des Widerrufs",
	"form": "Muster-Widerrufsformular", "return_costs": "Rücksendekosten",
}

// MissingDe turns missing keys into German names; unknown keys are left out (the model may invent some).
func MissingDe(keys []string) []string {
	var out []string
	for _, k := range keys {
		if de, ok := missingDe[k]; ok {
			out = append(out, de)
		}
	}
	return out
}
