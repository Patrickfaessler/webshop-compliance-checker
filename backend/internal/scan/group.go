package scan

import "sort"

// AssignGroups marks findings that are the same element on several pages (RP-14): same rule, sub-rule, selector
// and snippet. Each member gets Group = the ID of the member on the earliest page in pageOrder (the leader);
// findings that occur on one page only keep Group "".
func AssignGroups(findings []Finding, pageOrder []string) {
	pos := map[string]int{}
	for i, u := range pageOrder {
		if _, ok := pos[u]; !ok {
			pos[u] = i
		}
	}
	rank := func(u string) int {
		if i, ok := pos[u]; ok {
			return i
		}
		return len(pageOrder)
	}
	type key struct{ rule, sub, sel, snip string }
	members := map[key][]int{}
	var keys []key
	for i, f := range findings {
		k := key{f.RuleID, f.Sub, f.Selector, f.Snippet}
		if len(members[k]) == 0 {
			keys = append(keys, k)
		}
		members[k] = append(members[k], i)
	}
	for _, k := range keys {
		idx := members[k]
		pages := map[string]bool{}
		for _, i := range idx {
			pages[findings[i].URL] = true
		}
		if len(pages) < 2 {
			continue
		}
		sort.SliceStable(idx, func(a, b int) bool { return rank(findings[idx[a]].URL) < rank(findings[idx[b]].URL) })
		leader := findings[idx[0]].ID
		for _, i := range idx {
			findings[i].Group = leader
		}
	}
}
