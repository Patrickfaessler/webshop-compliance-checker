package crawler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
)

// Spec: C-1a — open requests keep the page unsettled; idle time counts from the last request end.
func TestInflight(t *testing.T) {
	f := newInflight()
	f.observe(&network.EventRequestWillBeSent{RequestID: "1"})
	f.observe(&network.EventRequestWillBeSent{RequestID: "2"})
	if f.idleFor() != 0 {
		t.Fatal("open requests: idleFor must be 0")
	}
	f.observe(&network.EventLoadingFinished{RequestID: "1"})
	f.observe(&network.EventLoadingFailed{RequestID: "2"})
	time.Sleep(20 * time.Millisecond)
	if f.idleFor() < 20*time.Millisecond {
		t.Fatalf("idleFor = %v after all requests ended", f.idleFor())
	}
	f.observe(&network.EventResponseReceived{RequestID: "3"}) // other events do not reset the clock
	if f.idleFor() < 20*time.Millisecond {
		t.Fatal("unrelated event reset the idle clock")
	}
}

// settlePages serves the client-rendered pages for TestRenderWaitsForContent.
func settlePages() *httptest.Server {
	mux := http.NewServeMux()
	// content after a timer with no network, announced by a loading status (SPA with a delayed data step)
	mux.HandleFunc("/timer", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><main id="m"><p role="status">Produkte werden geladen …</p></main>
<script>setTimeout(() => { document.getElementById('m').innerHTML = '<h1>Kaffee</h1><a href="/produkt/' + 'a/">Produkt A</a>'; }, 1100);</script>
</body></html>`))
	})
	// W5: content after a timer, only a plain "Wird geladen …" paragraph says the page is not ready
	mux.HandleFunc("/placeholder", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><main id="m"><p>Wird geladen …</p></main>
<script>setTimeout(() => { document.getElementById('m').innerHTML = '<h1>Fleece' + 'jacke</h1>'; }, 1100);</script>
</body></html>`))
	})
	// content after a slow API request, no loading indicator
	mux.HandleFunc("/api/slow", func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(1100 * time.Millisecond)
		w.Write([]byte(`{"email":"kontakt@shop.example"}`))
	})
	mux.HandleFunc("/fetch", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><main id="m"></main>
<script>fetch('/api/slow').then(r => r.json()).then(d => { document.getElementById('m').textContent = 'E-Mail: ' + d.email; });</script>
</body></html>`))
	})
	// never settles: the DOM changes every 100 ms forever
	mux.HandleFunc("/busy", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><p id="c">0</p>
<script>let n = 0; setInterval(() => { document.getElementById('c').textContent = ++n; }, 100);</script>
</body></html>`))
	})
	return httptest.NewServer(mux)
}

// Spec: C-1a — the crawler reads a page only after delayed client-side content arrived, and gives up after settleMax.
func TestRenderWaitsForContent(t *testing.T) {
	s := openOrSkip(t, &Crawler{Validate: allowLoopback})
	srv := settlePages()
	defer srv.Close()

	for _, tt := range []struct{ path, want string }{
		{"/timer", `href="/produkt/a/"`},
		{"/fetch", "kontakt@shop.example"},
		{"/placeholder", "<h1>Fleecejacke</h1>"},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		r, err := s.Render(ctx, srv.URL+tt.path, 15*time.Second)
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", tt.path, err)
		}
		if !strings.Contains(r.Page.HTML, tt.want) {
			t.Errorf("%s: delayed content %q missing from the DOM", tt.path, tt.want)
		}
	}
	if r, _ := s.Render(context.Background(), srv.URL+"/timer", 15*time.Second); !containsLink(r.Links, "/produkt/a/") {
		t.Errorf("/timer: delayed link not collected: %v", r.Links)
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := s.Render(ctx, srv.URL+"/busy", 15*time.Second); err != nil {
		t.Fatal(err)
	}
	// settleMax plus load, axe-core and tab overhead
	if d := time.Since(start); d > settleMax+5*time.Second {
		t.Errorf("never-settling page took %v", d)
	}
}

func containsLink(links []string, suffix string) bool {
	for _, l := range links {
		if strings.HasSuffix(l, suffix) {
			return true
		}
	}
	return false
}

// Spec: C-1a — common German and English loading wordings count as a loading indicator. The content arrives by timer
// after 1.2 s without a network request and the DOM is quiet before, so only the indicator keeps the page busy.
func TestRenderWaitsForLoadingWords(t *testing.T) {
	s := openOrSkip(t, &Crawler{Validate: allowLoopback})
	indicators := map[string]string{
		"werden":  `<p role="status">Produkte werden geladen</p>`,
		"nospace": `<div class="loading">Laden…</div>`,
		"warten":  `<p role="status">Bitte warten, die Produkte kommen gleich</p>`,
		"wait":    `<div class="spinner">Please wait</div>`,
	}
	mux := http.NewServeMux()
	for name, ind := range indicators {
		mux.HandleFunc("/"+name, func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><main id="m">` + ind + `</main>
<script>setTimeout(() => { document.getElementById('m').innerHTML = '<h1>Fleece' + 'jacke</h1>'; }, 1200);</script>
</body></html>`))
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()
	for name := range indicators {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		r, err := s.Render(ctx, srv.URL+"/"+name, 15*time.Second)
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(r.Page.HTML, "<h1>Fleecejacke</h1>") {
			t.Errorf("%s: page read while %q was still shown", name, indicators[name])
		}
	}
}
