package fixes

import (
	"strings"
	"testing"
)

// Spec: FX-3 — a sentence only for known systems and rule kinds, always hedged with "meist".
func TestWhereDe(t *testing.T) {
	if w := WhereDe("A1", "", "Shopify"); !strings.Contains(w, "Benutzerdefiniertes CSS") {
		t.Errorf("A1 Shopify = %q", w)
	}
	if w := WhereDe("A5", "no-focus-style", "WooCommerce"); !strings.Contains(w, "Zusätzliches CSS") {
		t.Errorf("A5 focus WooCommerce = %q", w)
	}
	for _, c := range [][3]string{{"A1", "", ""}, {"A1", "", "Wix"}, {"I1", "", "Shopify"}} {
		if w := WhereDe(c[0], c[1], c[2]); w != "" {
			t.Errorf("%v = %q, want none", c, w)
		}
	}
	for sys, m := range whereTexts {
		for k, s := range m {
			if !strings.Contains(s, "meist") || !strings.HasPrefix(s, sys+":") {
				t.Errorf("%s/%s not hedged or not named: %q", sys, k, s)
			}
		}
	}
}
