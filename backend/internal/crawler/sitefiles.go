package crawler

import (
	"context"
	"fmt"
	"strings"

	"compliancechecker/internal/rules"
)

// Size limits for the site files (I1 Input): robots.txt as Google reads it, TDMRep and llms.txt small.
const (
	maxRobotsBytes = 500 << 10
	maxTDMRepBytes = 64 << 10
)

// FetchSiteFiles reads robots.txt, /.well-known/tdmrep.json and /llms.txt of a site (C-1, I1) with the SSRF-safe
// getter. base is scheme://host. Errors leave the status at 0; they never stop a scan.
func FetchSiteFiles(ctx context.Context, g Getter, base string) rules.SiteFiles {
	f := rules.SiteFiles{Fetched: g != nil}
	if g == nil {
		return f
	}
	if p, err := g.Get(ctx, base+"/robots.txt"); err == nil {
		f.RobotsStatus = p.Status
		if p.Status == 200 && !looksLikeHTML(p.Body) {
			f.RobotsTxt = string(limit(p.Body, maxRobotsBytes))
		}
	}
	if p, err := g.Get(ctx, base+"/.well-known/tdmrep.json"); err == nil {
		f.TDMRepStatus = p.Status
		if p.Status == 200 && !looksLikeHTML(p.Body) {
			f.TDMRep = string(limit(p.Body, maxTDMRepBytes))
		}
	}
	if p, err := g.Get(ctx, base+"/llms.txt"); err == nil && p.Status == 200 && len(p.Body) > 0 && !looksLikeHTML(p.Body) {
		f.LLMsTxt = true
	}
	return f
}

// looksLikeHTML catches shops that answer every unknown path with their HTML start page (soft 404).
func looksLikeHTML(b []byte) bool {
	s := strings.ToLower(strings.TrimSpace(string(limit(b, 512))))
	return strings.HasPrefix(s, "<!doctype html") || strings.HasPrefix(s, "<html") || strings.Contains(s, "<head")
}

func limit(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}

// keptHeaders are the response headers rule I1 reads (I1-2, I1-3, I1-4).
var keptHeaders = []string{"x-robots-tag", "tdm-reservation", "tdm-policy", "content-usage"}

func pickHeaders(h map[string]any) map[string]string {
	var out map[string]string
	for k, v := range h {
		lk := strings.ToLower(k)
		for _, want := range keptHeaders {
			if lk == want {
				if out == nil {
					out = map[string]string{}
				}
				out[lk] = strings.TrimSpace(fmt.Sprint(v))
			}
		}
	}
	return out
}
