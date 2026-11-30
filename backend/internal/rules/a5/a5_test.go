package a5

import (
	"context"
	"strings"
	"testing"

	"compliancechecker/internal/rules"
)

func check(t *testing.T, pages ...rules.Page) rules.Result {
	t.Helper()
	r, err := New().Check(context.Background(), rules.Input{Pages: pages})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func done() *rules.KeyboardReport {
	return &rules.KeyboardReport{MaxPresses: 200, Presses: 10, Completed: true}
}

// Spec: A5 Result mapping — no probed page → not_assessable.
func TestNoProbedPage(t *testing.T) {
	if r := check(t, rules.Page{URL: "https://s.example/"}); r.State != rules.NotAssessable {
		t.Errorf("state = %s", r.State)
	}
}

// Spec: A5 Result mapping, A5-2 — a finding fails the rule with sub-rule, selector, snippet and page.
func TestFindingFails(t *testing.T) {
	k := done()
	k.NoFocusStyle = []rules.KeyboardNode{{Selector: "#b", Snippet: `<button id="b">`}}
	k.Traps = []rules.KeyboardNode{{Selector: "#t", Snippet: "<input id=\"t\">"}}
	r := check(t, rules.Page{URL: "https://s.example/p", Keyboard: k})
	if r.State != rules.Failed || r.DecidedBy != rules.DecidedStructural || len(r.Findings) != 2 {
		t.Fatalf("result = %+v", r)
	}
	f := r.Findings[0]
	if f.PageURL != "https://s.example/p" || f.Selector != "#b" || f.Snippet != `<button id="b">` || f.Sub != "no-focus-style" {
		t.Errorf("finding = %+v", f)
	}
	if r.Findings[1].Sub != "keyboard-trap" {
		t.Errorf("sub = %q", r.Findings[1].Sub)
	}
}

// Spec: A5 Result mapping, A5-1 — all loops completed, nothing found → passed without note.
func TestAllCompletedPasses(t *testing.T) {
	r := check(t, rules.Page{URL: "a", Keyboard: done()}, rules.Page{URL: "b"})
	if r.State != rules.Passed || r.NoteDe != "" || r.DecidedBy != rules.DecidedStructural {
		t.Errorf("result = %+v", r)
	}
}

// Spec: A5-7 — limit reached on one of three probed pages, no finding → passed with the note.
func TestLimitReachedPassesWithNote(t *testing.T) {
	capped := &rules.KeyboardReport{MaxPresses: 200, Presses: 200}
	r := check(t, rules.Page{URL: "a", Keyboard: done()}, rules.Page{URL: "b", Keyboard: capped}, rules.Page{URL: "c", Keyboard: done()})
	want := "Erreichbarkeit nur für die ersten 200 Bedienelemente geprüft (Limit erreicht auf 1 von 3 geprüften Seiten)."
	if r.State != rules.Passed || r.NoteDe != want {
		t.Errorf("result = %s %q, want passed %q", r.State, r.NoteDe, want)
	}
}

// Spec: A5 Logic 3 — every sub-rule name.
func TestSubRules(t *testing.T) {
	k := done()
	n := []rules.KeyboardNode{{Selector: "x"}}
	k.Unreachable, k.NoFocusStyle, k.Traps, k.NotFocusable = n, n, n, n
	r := check(t, rules.Page{URL: "a", Keyboard: k})
	got := map[string]bool{}
	for _, f := range r.Findings {
		got[f.Sub] = true
	}
	for _, s := range []string{"unreachable", "no-focus-style", "keyboard-trap", "not-focusable"} {
		if !got[s] {
			t.Errorf("sub-rule %s missing", s)
		}
	}
}

// Spec: A5-9 — a probe that ran out of time names the presses actually made, not the limit.
func TestTimeoutNoteNamesPressesMade(t *testing.T) {
	part := &rules.KeyboardReport{MaxPresses: 1000, Presses: 120}
	r, err := New().Check(context.Background(), rules.Input{Pages: []rules.Page{{URL: "https://s.at/", Keyboard: part}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Erreichbarkeit nur für die ersten 120 Bedienelemente geprüft (Limit erreicht auf 1 von 1 geprüften Seiten)."; r.NoteDe != want {
		t.Errorf("note = %q, want %q", r.NoteDe, want)
	}
}

// Spec: A5 Logic 6, A5-11 (fieldtest-1 replay) — a dialog open on load that holds the focus is judged alone; when
// every probed page was like that, the pages themselves were not judged: not_assessable with a note, never passed.
func TestModalOnly(t *testing.T) {
	modal := func() *rules.KeyboardReport { k := done(); k.ModalOnly = true; return k }
	r := check(t, rules.Page{URL: "a", Keyboard: modal()}, rules.Page{URL: "b", Keyboard: modal()})
	if r.State != rules.NotAssessable || !strings.Contains(r.NoteDe, "auf 2 von 2 geprüften Seiten") {
		t.Errorf("all modal-only: %+v", r)
	}
	r = check(t, rules.Page{URL: "a", Keyboard: modal()}, rules.Page{URL: "b", Keyboard: done()})
	if r.State != rules.Passed || !strings.Contains(r.NoteDe, "auf 1 von 2 geprüften Seiten") {
		t.Errorf("one modal-only page: %+v", r)
	}
	k := modal()
	k.NoFocusStyle = []rules.KeyboardNode{{Selector: "#ok", Snippet: `<button id="ok">`}}
	r = check(t, rules.Page{URL: "a", Keyboard: k})
	if r.State != rules.Failed || !strings.Contains(r.NoteDe, "Cookie-Banner") {
		t.Errorf("finding inside the dialog: %+v", r)
	}
}

// Spec: A5-12 (W7 D6) — a weak focus change is a hint in the note, never a finding or another state.
func TestWeakFocusHint(t *testing.T) {
	k1, k2 := done(), done()
	k1.WeakFocus = []rules.KeyboardNode{{Selector: "#a"}, {Selector: "#b"}}
	k2.WeakFocus = []rules.KeyboardNode{{Selector: "#c"}}
	r := check(t, rules.Page{URL: "https://s.example/", Keyboard: k1}, rules.Page{URL: "https://s.example/p", Keyboard: k2})
	want := "Der Fokus ist bei 3 Elementen nur schwach zu sehen (Kontrast unter 3:1). Ein deutlicher Rahmen hilft Tastatur-Nutzern."
	if r.State != rules.Passed || len(r.Findings) != 0 || r.NoteDe != want {
		t.Errorf("result = %+v", r)
	}
	k2.WeakFocus = nil
	k1.WeakFocus = k1.WeakFocus[:1]
	if r := check(t, rules.Page{URL: "https://s.example/", Keyboard: k1}); !strings.HasPrefix(r.NoteDe, "Der Fokus ist bei 1 Element nur schwach") {
		t.Errorf("singular: %q", r.NoteDe)
	}
	if r := check(t, rules.Page{URL: "https://s.example/", Keyboard: done()}); strings.Contains(r.NoteDe, "schwach") {
		t.Errorf("no weak focus, but note %q", r.NoteDe)
	}
}
