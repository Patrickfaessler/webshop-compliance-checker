package crawler

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Spec: C-9 — crawl, axe-core and the keyboard probe see the page at 1280×900, the size of the report screenshots.
func TestCrawlViewport(t *testing.T) {
	s := openOrSkip(t, &Crawler{})
	const page = `<!DOCTYPE html><html lang="de"><head><style>
.mobile { display: none } @media (max-width: 1000px) { .mobile { display: block } .desktop { display: none } }
</style></head><body><p id="vp"></p><nav class="desktop"><a href="/a">Desktop-Menü</a></nav>
<button class="mobile" style="outline:none">Menü</button>
<script>document.getElementById('vp').textContent = 'vp=' + innerWidth + 'x' + innerHeight;</script></body></html>`
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := s.AnalyzeHTML(ctx, "file:///corpus/viewport.html", page, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if want := "vp=1280x900"; !strings.Contains(p.HTML, want) {
		t.Errorf("viewport: want %q in the DOM, got %q", want, between(p.HTML, `id="vp">`, "<"))
	}
	// the mobile-only button is not rendered at 1280 px, so the keyboard probe must not report it
	if k := p.Keyboard; k != nil {
		for _, n := range append(append(k.NoFocusStyle, k.Unreachable...), k.NotFocusable...) {
			if strings.Contains(n.Snippet, "mobile") {
				t.Errorf("keyboard probe judged the mobile-only button at desktop width: %+v", n)
			}
		}
	} else {
		t.Error("page was not probed")
	}
}

func between(s, from, to string) string {
	i := strings.Index(s, from)
	if i < 0 {
		return ""
	}
	s = s[i+len(from):]
	if j := strings.Index(s, to); j >= 0 {
		return s[:j]
	}
	return s
}
