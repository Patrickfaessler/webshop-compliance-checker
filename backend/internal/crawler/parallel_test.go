package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"testing"
	"time"
)

// Spec: C-7b — memory guard and clamping of the tab count.
func TestParallelTabs(t *testing.T) {
	if free, ok := availableMemory(); !ok || free == 0 {
		t.Skip("no /proc/meminfo")
	} else if free < minFreeForParallel {
		t.Skip("little free memory on this machine")
	}
	for in, want := range map[string]int{"": 2, "1": 1, "4": 4, "9": MaxParallel, "0": 1, "x": 2} {
		if got := ParallelTabs(in); got != want {
			t.Errorf("ParallelTabs(%q) = %d, want %d", in, got, want)
		}
	}
}

// fingerprint is what must not depend on the tab count: pages in order, A5 sample, axe violations per page.
func fingerprint(res Result) []string {
	var out []string
	for _, p := range res.Pages {
		kb := "-"
		if p.Keyboard != nil {
			kb = p.Keyboard.PageType + fmt.Sprintf("/%d", len(p.Keyboard.Unreachable)+len(p.Keyboard.Traps)+len(p.Keyboard.NoFocusStyle))
		}
		var ids []string
		if p.Axe != nil {
			for _, v := range p.Axe.Violations {
				ids = append(ids, fmt.Sprintf("%s:%d", v.ID, len(v.Nodes)))
			}
		}
		sort.Strings(ids)
		out = append(out, fmt.Sprintf("%s kb=%s axe=%v", p.URL, kb, ids))
	}
	return out
}

// Spec: C-7b — the test shops give the same pages, A5 sample and axe results with 1, 2 and 4 tabs, in both
// keyboard modes.
func TestParallelCrawlIsDeterministic(t *testing.T) {
	if _, err := FindBrowser(""); err != nil {
		t.Skip("no browser")
	}
	if _, err := os.Stat("../../../testshops/site/radwerk"); err != nil {
		t.Skip("testshops/site not generated")
	}
	srv := httptest.NewServer(http.FileServer(http.Dir("../../../testshops/site")))
	defer srv.Close()
	for _, shop := range []string{"teehaus", "radwerk", "seifen"} {
		for _, all := range []bool{false, true} {
			var base []string
			for _, par := range []int{1, 2, 4} {
				opt := Options{MaxPages: 50, MaxDepth: 3, PageTimeout: 20 * time.Second, MinInterval: 10 * time.Millisecond,
					Keyboard: KeyboardOptions{AllPages: all}, Parallel: par}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				res, err := (&Crawler{Validate: allowLoopback}).Crawl(ctx, srv.URL+"/"+shop+"/", opt, fakeGetter{}, nil)
				cancel()
				if err != nil {
					t.Fatalf("%s par=%d: %v", shop, par, err)
				}
				fp := fingerprint(res)
				if par == 1 {
					base = fp
					continue
				}
				if !reflect.DeepEqual(fp, base) {
					t.Errorf("%s all=%v par=%d differs:\n got  %v\n want %v", shop, all, par, fp, base)
				}
			}
		}
	}
}

// Spec: C-7b — with a page cap, pages loaded ahead do not change which pages are kept.
func TestParallelRespectsMaxPages(t *testing.T) {
	if _, err := FindBrowser(""); err != nil {
		t.Skip("no browser")
	}
	srv := httptest.NewServer(http.FileServer(http.Dir("../../../testshops/site")))
	defer srv.Close()
	var base []string
	for _, par := range []int{1, 4} {
		opt := Options{MaxPages: 4, MaxDepth: 3, PageTimeout: 20 * time.Second, MinInterval: 10 * time.Millisecond, Parallel: par}
		res, err := (&Crawler{Validate: allowLoopback}).Crawl(context.Background(), srv.URL+"/radwerk/", opt, fakeGetter{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var urls []string
		for _, p := range res.Pages {
			urls = append(urls, p.URL)
		}
		if len(urls) != 4 {
			t.Fatalf("par=%d: %d pages", par, len(urls))
		}
		if par == 1 {
			base = urls
		} else if !reflect.DeepEqual(urls, base) {
			t.Errorf("par=%d pages %v, want %v", par, urls, base)
		}
	}
}
