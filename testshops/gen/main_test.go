package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Spec: T-3 — regenerating removes shops that were renamed or dropped (no stale expected.json on the overview or in
// the e2e test), but keeps the shops other builds write (the React shop).
func TestCleanKeepsOnlyExternalShops(t *testing.T) {
	out := t.TempDir()
	for _, f := range []string{"seifen-alt/expected.json", "roesterei/expected.json", "roesterei/index.html", "index.html", "stray.txt"} {
		p := filepath.Join(out, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(`{"shop":"x"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := clean(out); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 1 || entries[0].Name() != "roesterei" {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("left %v, want only roesterei", names)
	}
	if _, err := os.Stat(filepath.Join(out, "roesterei", "index.html")); err != nil {
		t.Errorf("external shop was touched: %v", err)
	}
	if got := builtElsewhere(out); len(got) != 1 || got[0].Slug != "roesterei" {
		t.Errorf("builtElsewhere = %v, want roesterei only", got)
	}
}

// Spec: T-3 — a missing output folder is created, not an error.
func TestCleanCreatesMissingFolder(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	if err := clean(out); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(out); err != nil || !fi.IsDir() {
		t.Errorf("site folder not created: %v", err)
	}
}
