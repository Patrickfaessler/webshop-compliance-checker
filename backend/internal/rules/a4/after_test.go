package a4

import (
	"context"
	"testing"

	"compliancechecker/internal/rules"
)

// Spec: FX-1b — heading findings show the renamed heading as "Nachher".
func TestA4After(t *testing.T) {
	res, _ := New().Check(context.Background(), rules.Input{Pages: []rules.Page{{URL: "u",
		HTML: `<html><body><h1>Shop</h1><h3 class="t">Tee</h3><h1>Noch eine</h1></body></html>`}}})
	got := map[string]string{}
	for _, f := range res.Findings {
		got[f.Sub] = f.Fix.After
	}
	if got["skipped-level"] != `<h2 class="t">` || got["multi-h1"] != `<h2>` {
		t.Errorf("after = %v", got)
	}
}
