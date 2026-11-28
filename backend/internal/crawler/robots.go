package crawler

import "compliancechecker/internal/robotstxt"

// Robots answers robots.txt questions for one product token: its own groups if present, else "*", longest
// matching Allow/Disallow path wins (Allow wins ties). Spec: specs/05-crawler.md (C-1, C-BOT), RFC 9309.
type Robots struct {
	g robotstxt.Group
}

// ParseRobots parses robots.txt content for the given product token (e.g. "ComplianceCheckerBot").
func ParseRobots(content, token string) *Robots {
	return &Robots{g: robotstxt.Parse(content).For(token)}
}

// Allowed reports whether path (with optional query) may be fetched.
func (r *Robots) Allowed(path string) bool {
	if r == nil {
		return true
	}
	return r.g.Allowed(path)
}
