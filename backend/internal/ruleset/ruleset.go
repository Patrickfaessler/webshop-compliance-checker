// Package ruleset is the list of rules a real scan runs, shared by the API and the field test (T-4b).
package ruleset

import (
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/a1"
	"compliancechecker/internal/rules/a2"
	"compliancechecker/internal/rules/a3"
	"compliancechecker/internal/rules/a4"
	"compliancechecker/internal/rules/a5"
	"compliancechecker/internal/rules/a6"
	"compliancechecker/internal/rules/a7"
	"compliancechecker/internal/rules/i1"
	"compliancechecker/internal/rules/r1"
	"compliancechecker/internal/rules/r2"
	"compliancechecker/internal/rules/r5"
)

// All returns every rule in report order.
func All() []rules.Rule {
	return []rules.Rule{a1.New(), a2.New(), a3.New(), a4.New(), a5.New(), a6.New(), a7.New(), r1.New(), r2.New(), r5.New(), i1.New()}
}

// Meta returns the metadata of All by rule id.
func Meta() map[string]rules.Meta {
	m := map[string]rules.Meta{}
	for _, r := range All() {
		m[r.Meta().ID] = r.Meta()
	}
	return m
}
