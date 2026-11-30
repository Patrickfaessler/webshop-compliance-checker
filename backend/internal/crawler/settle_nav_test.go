package crawler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// axeTrap makes a test page replace itself exactly while the crawler reads it: when axe-core is injected, axe.run
// starts the navigation to next and never resolves, so the read is still running when the new document commits.
func axeTrap(next string) string {
	return `<script>(() => { let a;
  const run = () => { location.replace(` + next + `); return new Promise(() => {}); };
  Object.defineProperty(window, 'axe', { configurable: true, set: v => { a = v; },
    get: () => a && new Proxy(a, { get: (t, k) => k === 'run' ? run : t[k] }) }); })();</script>`
}

// Spec: C-1b — a page that replaces itself by script shortly after load (language redirect, reload after consent) is
// read after it settled, not dropped because the first document's script context was destroyed.
func TestRenderSurvivesScriptNavigation(t *testing.T) {
	s := openOrSkip(t, &Crawler{Validate: allowLoopback})
	mux := http.NewServeMux()
	mux.HandleFunc("/startread", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><p>Weiterleitung</p>` + axeTrap(`'/de/'`) + `</body></html>`))
	})
	for _, d := range []string{"100", "300"} {
		mux.HandleFunc("/start"+d, func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><p>Weiterleitung</p>
<script>setTimeout(() => location.replace('/de/'), ` + d + `);</script></body></html>`))
		})
	}
	mux.HandleFunc("/de/", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><h1>Willkommen</h1><a href="/produkt/a/">Produkt</a></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	for _, d := range []string{"100", "300", "read"} {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		r, err := s.Render(ctx, srv.URL+"/start"+d, 15*time.Second)
		cancel()
		if err != nil {
			t.Errorf("redirect %s: %v", d, err)
			continue
		}
		if !strings.Contains(r.Page.HTML, "<h1>Willkommen</h1>") {
			t.Errorf("redirect %s: target page not read", d)
		}
	}
}

// Spec: C-1b — a page that replaces itself every time it is read is given up after maxReplaced new documents, with
// an error, not read endlessly until the page timeout.
func TestRenderGivesUpEndlessScriptNavigation(t *testing.T) {
	s := openOrSkip(t, &Crawler{Validate: allowLoopback})
	var loads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r) // favicon
			return
		}
		loads.Add(1)
		w.Write([]byte(`<!DOCTYPE html><html lang="de"><body><p>Immer wieder</p>` +
			axeTrap(`location.pathname + '?n=' + Date.now()`) + `</body></html>`))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	start := time.Now()
	_, err := s.Render(ctx, srv.URL+"/", 15*time.Second)
	if err == nil || !replaced(err) {
		t.Fatalf("error = %v, want a replaced-document error", err)
	}
	// read 1+maxReplaced times; each read starts one more document, the last one may still be on its way
	if n := loads.Load(); n < 1+maxReplaced || n > 2+maxReplaced {
		t.Errorf("document loaded %d times, want %d or %d", n, 1+maxReplaced, 2+maxReplaced)
	}
	if d := time.Since(start); d > 12*time.Second {
		t.Errorf("gave up after %v, want well before the 15 s page timeout", d)
	}
}

// Spec: C-1b
func TestReplaced(t *testing.T) {
	for msg, want := range map[string]bool{
		"crawler: injecting axe-core: Inspected target navigated or closed (-32000)": true,
		"Execution context was destroyed. (-32000)":                                  true,
		"Cannot find context with specified id (-32000)":                             true,
		"context deadline exceeded":                                                  false,
		"crawler: reading DOM: unexpected end of JSON input":                         false,
	} {
		if got := replaced(errors.New(msg)); got != want {
			t.Errorf("replaced(%q) = %v, want %v", msg, got, want)
		}
	}
	if replaced(nil) {
		t.Error("replaced(nil) = true")
	}
}
