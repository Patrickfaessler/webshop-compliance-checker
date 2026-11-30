package fixes

import (
	"encoding/json"
	"os"
	"testing"
)

type parityCases struct {
	Fill []struct {
		Template string            `json:"template"`
		Values   map[string]string `json:"values"`
		Want     string            `json:"want"`
	} `json:"fill"`
	Ratio []struct {
		FG   string `json:"fg"`
		BG   string `json:"bg"`
		Want string `json:"want"`
	} `json:"ratio"`
}

// Spec: FX-2b — the shared table the app's Dart fill must match.
func TestParityTable(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/fill-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c parityCases
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	for _, f := range c.Fill {
		if got := Fill(f.Template, f.Values); got != f.Want {
			t.Errorf("Fill(%q) = %q, want %q", f.Template, got, f.Want)
		}
	}
	for _, r := range c.Ratio {
		v, ok := ContrastOf(r.FG, r.BG)
		if got := RatioDe(v); !ok || got != r.Want {
			t.Errorf("ratio %s on %s = %q (ok=%v), want %q", r.FG, r.BG, got, ok, r.Want)
		}
	}
}
