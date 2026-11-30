package robotstxt

import "testing"

const sample = `
User-agent: *
Disallow: /admin
Allow: /admin/public

User-agent: GPTBot
User-agent: CCBot
Disallow: /

User-agent: ClaudeBot
Disallow: /produkte/
User-agent: Bot
Disallow: /alles

# second group for GPTBot is merged (RFC 9309 2.2.1)
User-agent: gptbot
Allow: /presse/
Content-Usage: train-ai=n
`

// Spec: I1-1, C-BOT — groups per token, merged, "*" fallback, exact/prefix token match only.
func TestFor(t *testing.T) {
	f := Parse(sample)
	cases := []struct {
		token, path string
		allowed     bool
		explicit    bool
	}{
		{"GPTBot", "/", false, true},
		{"GPTBot", "/presse/x", true, true}, // merged second group, longer Allow wins
		{"CCBot", "/shop", false, true},
		{"ClaudeBot", "/", true, true},
		{"ClaudeBot", "/produkte/tee", false, true},
		{"Google-Extended", "/admin/x", false, false},
		{"Google-Extended", "/admin/public/y", true, false},
		{"ComplianceCheckerBot", "/alles", true, false}, // "Bot" is no prefix of our token
	}
	for _, c := range cases {
		g := f.For(c.token)
		if got := g.Allowed(c.path); got != c.allowed || g.Explicit != c.explicit {
			t.Errorf("%s %s: allowed=%v explicit=%v, want %v %v", c.token, c.path, got, g.Explicit, c.allowed, c.explicit)
		}
	}
	if len(f.ContentUsage) != 1 || f.ContentUsage[0] != "train-ai=n" {
		t.Errorf("content-usage = %v", f.ContentUsage)
	}
	if _, r := f.For("GPTBot").Decide("/"); r == nil || r.Line != "Disallow: /" {
		t.Errorf("deciding rule = %+v", r)
	}
}
