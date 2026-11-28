// Package robotstxt parses robots.txt (RFC 9309) once and answers for any product token.
// Used by the crawler for our own bot (C-1, C-BOT) and by rule I1 for the AI bots (I1-1, I1-2).
package robotstxt

import (
	"strings"
)

// Rule is one Allow/Disallow line.
type Rule struct {
	Allow bool
	Path  string
	Line  string // the line as written, for quotes in the report (I1-1)
}

type group struct {
	agents []string // lowercase
	rules  []Rule
}

// File is a parsed robots.txt.
type File struct {
	groups []group
	// ContentUsage are the values of "Content-Usage:" lines (IETF aipref draft, I1-2), in file order.
	ContentUsage []string
}

// Parse reads robots.txt content. Unknown lines are ignored; a line without a preceding user-agent is ignored.
func Parse(content string) *File {
	f := &File{}
	var cur *group
	lastWasAgent := false
	for _, raw := range strings.Split(content, "\n") {
		line := raw
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, val = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(val)
		switch key {
		case "user-agent":
			if !lastWasAgent || cur == nil {
				f.groups = append(f.groups, group{})
				cur = &f.groups[len(f.groups)-1]
			}
			cur.agents = append(cur.agents, strings.ToLower(val))
			lastWasAgent = true
		case "allow", "disallow":
			lastWasAgent = false
			if cur != nil {
				cur.rules = append(cur.rules, Rule{Allow: key == "allow", Path: val, Line: line})
			}
		case "content-usage":
			lastWasAgent = false
			f.ContentUsage = append(f.ContentUsage, val)
		default:
			lastWasAgent = false
		}
	}
	return f
}

// Group is the set of rules that applies to one product token.
type Group struct {
	Agents   []string // user-agent values of the matched groups ("*" for the fallback)
	Rules    []Rule
	Explicit bool // a group names the token itself; false = the "*" group or nothing applies
}

// matches reports whether a user-agent line applies to token: case-insensitive, equal or a prefix of the token
// ("ComplianceChecker" applies to "ComplianceCheckerBot"), never a substring in the middle.
func matches(agent, token string) bool {
	return agent != "" && agent != "*" && strings.HasPrefix(token, agent)
}

// For returns the rules for token. All groups naming the token are combined (RFC 9309 2.2.1); without one,
// all "*" groups are combined.
func (f *File) For(token string) Group {
	token = strings.ToLower(token)
	var g Group
	for _, gr := range f.groups {
		for _, a := range gr.agents {
			if matches(a, token) {
				g.Agents = append(g.Agents, a)
				g.Rules = append(g.Rules, gr.rules...)
				g.Explicit = true
				break
			}
		}
	}
	if g.Explicit {
		return g
	}
	for _, gr := range f.groups {
		for _, a := range gr.agents {
			if a == "*" {
				g.Agents = append(g.Agents, "*")
				g.Rules = append(g.Rules, gr.rules...)
				break
			}
		}
	}
	return g
}

// Allowed reports whether path (with optional query) may be fetched: the longest matching rule wins, Allow wins
// ties, no matching rule = allowed.
func (g Group) Allowed(path string) bool {
	allowed, _ := g.Decide(path)
	return allowed
}

// Decide is Allowed plus the deciding rule (nil if no rule matched).
func (g Group) Decide(path string) (bool, *Rule) {
	if path == "" {
		path = "/"
	}
	bestLen, allowed := -1, true
	var best *Rule
	for i, r := range g.Rules {
		if r.Path == "" { // empty Disallow = allow everything; empty Allow = no-op
			continue
		}
		if !match(r.Path, path) {
			continue
		}
		l := len(r.Path)
		if l > bestLen || (l == bestLen && r.Allow) {
			bestLen, allowed, best = l, r.Allow, &g.Rules[i]
		}
	}
	return allowed, best
}

// match matches a robots.txt path pattern (supports * and trailing $).
func match(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	pattern = strings.TrimSuffix(pattern, "$")
	parts := strings.Split(pattern, "*")
	pos := 0
	for i, part := range parts {
		idx := strings.Index(path[pos:], part)
		if idx < 0 || (i == 0 && idx != 0) {
			return false
		}
		pos += idx + len(part)
	}
	if anchored {
		last := parts[len(parts)-1]
		return strings.HasSuffix(path, last) && pos == len(path)
	}
	return true
}
