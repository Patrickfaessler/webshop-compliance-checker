package crawler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// Spec: C-5 "Measure first", C-7b — crawl time on the test shops: sample vs. all pages, 1/2/4 tabs.
// Run with MEASURE_PROBES=1 CHROME_PATH=… go test ./internal/crawler -run TestMeasureProbes -v
func TestMeasureProbes(t *testing.T) {
	if os.Getenv("MEASURE_PROBES") == "" {
		t.Skip("set MEASURE_PROBES=1")
	}
	if _, err := FindBrowser(""); err != nil {
		t.Skip("no browser")
	}
	srv := httptest.NewServer(http.FileServer(http.Dir("../../../testshops/site")))
	defer srv.Close()
	for _, shop := range []string{"teehaus", "radwerk", "seifen"} {
		for _, run := range []struct {
			all bool
			par int
		}{{false, 1}, {true, 1}, {false, 2}, {false, 4}, {true, 4}} {
			all := run.all
			opt := DefaultOptions()
			opt.Keyboard = KeyboardOptions{AllPages: all}
			opt.Parallel = run.par
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			t0 := time.Now()
			res, err := (&Crawler{Validate: allowLoopback}).Crawl(ctx, srv.URL+"/"+shop+"/", opt, fakeGetter{}, nil)
			d := time.Since(t0)
			cancel()
			if err != nil {
				t.Fatalf("%s: %v", shop, err)
			}
			probed := 0
			for _, p := range res.Pages {
				if p.Keyboard != nil {
					probed++
				}
			}
			t.Logf("%-8s all=%-5v par=%d pages=%2d probed=%2d total=%6.1fs", shop, all, run.par, len(res.Pages), probed, d.Seconds())
		}
	}
}
