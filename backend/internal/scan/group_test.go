package scan

import "testing"

// Spec: RP-14 — the same element on several pages forms a group led by the earliest page; single findings stay alone.
func TestAssignGroups(t *testing.T) {
	fs := []Finding{
		{ID: "a", RuleID: "A3", Sub: "placeholder-only", Selector: "#q", Snippet: "<input id=q>", URL: "/b"},
		{ID: "b", RuleID: "A3", Sub: "placeholder-only", Selector: "#q", Snippet: "<input id=q>", URL: "/a"},
		{ID: "c", RuleID: "A3", Sub: "placeholder-only", Selector: "#q", Snippet: "<input id=q>", URL: "/c"},
		{ID: "d", RuleID: "A3", Sub: "placeholder-only", Selector: "#mail", Snippet: "<input id=mail>", URL: "/a"},
		{ID: "e", RuleID: "A1", Selector: "#q", Snippet: "<input id=q>", URL: "/b"}, // other rule
		{ID: "f", RuleID: "A2", Selector: "img", Snippet: "<img>", URL: "/a"},       // twice on one page
		{ID: "g", RuleID: "A2", Selector: "img", Snippet: "<img>", URL: "/a"},
	}
	AssignGroups(fs, []string{"/a", "/b", "/c"})
	want := map[string]string{"a": "b", "b": "b", "c": "b", "d": "", "e": "", "f": "", "g": ""}
	for _, f := range fs {
		if f.Group != want[f.ID] {
			t.Errorf("%s: group %q, want %q", f.ID, f.Group, want[f.ID])
		}
	}
}
