// Command fieldtest scans the private list of real shops one at a time through the normal pipeline and writes the
// results for the manual review (specs/09-testing.md T-4). With -metrics it prints the aggregated metrics (T-4d).
//
//	go run ./cmd/fieldtest                       # scan every shop not yet scanned today
//	go run ./cmd/fieldtest -only example -n 3    # only shops whose URL contains "example", at most 3
//	go run ./cmd/fieldtest -metrics              # Markdown tables, no shop names
//
// The list (fieldtest/shops.csv: url,system,lang,added) and all output stay in the git-ignored fieldtest/ folder.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/fetch"
	"compliancechecker/internal/fieldtest"
	"compliancechecker/internal/report"
	"compliancechecker/internal/ruleset"
	"compliancechecker/internal/scan"
	"compliancechecker/internal/ssrf"
	"compliancechecker/internal/worker"
)

func main() {
	root := findRoot()
	list := flag.String("list", filepath.Join(root, "shops.csv"), "shop list (CSV: url,system,lang,added)")
	out := flag.String("out", filepath.Join(root, "out"), "output folder")
	pause := flag.Duration("pause", time.Minute, "pause between two shops")
	only := flag.String("only", "", "only shops whose URL contains this text")
	max := flag.Int("n", 0, "scan at most n shops (0 = all)")
	metrics := flag.Bool("metrics", false, "print the metrics of all results and reviews instead of scanning")
	flag.Parse()

	if *metrics {
		pairs, err := fieldtest.Load(*out)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Print(fieldtest.Markdown(fieldtest.Metrics(pairs)))
		return
	}

	f, err := os.Open(*list)
	if err != nil {
		log.Fatalf("shop list: %v (create %s, see specs/09-testing.md T-4a)", err, *list)
	}
	shops, err := fieldtest.ParseList(f)
	f.Close()
	if err != nil {
		log.Fatal(err)
	}

	fetch.SetBotInfoURL(os.Getenv("BOT_INFO_URL")) // C-BOT: same User-Agent and contact URL as the live service
	path, err := crawler.FindBrowser("")
	if err != nil {
		log.Fatalf("the field test needs a browser (set CHROME_PATH): %v", err)
	}
	var policy ssrf.Policy // C-SSRF: never loopback or private targets here
	fetcher := fetch.New(nil)
	fetcher.Policy = policy
	validate := func(ctx context.Context, raw string) error { _, _, err := policy.Validate(ctx, raw, nil); return err }
	cr := &crawler.Crawler{ExecPath: path, NoSandbox: os.Getenv("CHROME_NO_SANDBOX") == "1", Validate: validate}
	store := scan.NewMemoryStore()
	opt := crawler.DefaultOptions()
	opt.Parallel = crawler.ParallelTabs(os.Getenv("CRAWL_PARALLEL")) // C-7b
	log.Printf("crawl: %d tabs in parallel", opt.Parallel)
	runner := &worker.Runner{
		Store: store, Rules: ruleset.All(), Timeout: 5 * time.Minute, TimeoutAllPages: 10 * time.Minute,
		Source: worker.CrawlSource{Crawler: cr, Options: opt, Robots: fetcher},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	meta := ruleset.Meta()
	scanned := 0
	for _, s := range shops {
		if ctx.Err() != nil || (*max > 0 && scanned >= *max) {
			break
		}
		if *only != "" && !strings.Contains(s.URL, *only) {
			continue
		}
		today := time.Now().Format("2006-01-02")
		if fieldtest.ScannedOn(*out, today, s.URL) {
			log.Printf("skip %s: already scanned today", s.URL)
			continue
		}
		if scanned > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(*pause):
			}
			if ctx.Err() != nil {
				break
			}
		}
		scanned++
		log.Printf("scan %s", s.URL)
		res, sc := fieldtest.Scan(ctx, runner, s, validate, time.Now)
		var js []byte
		if rep, err := report.Build(sc, meta, time.Now()); err == nil {
			js, _ = rep.JSON()
		} else if !errors.Is(err, report.ErrNotFinished) {
			log.Printf("report: %v", err)
		}
		if err := fieldtest.Write(*out, res, js); err != nil {
			log.Fatal(err)
		}
		log.Printf("  %s in %.0f s, %d pages, %d findings%s", res.Status, res.RuntimeSec, res.PagesScanned, len(res.Findings), crashNote(res))
	}
	log.Printf("%d shops scanned; review the *.review.json files in %s, then run with -metrics", scanned, *out)
}

func crashNote(r fieldtest.Result) string {
	if r.Crashed {
		return ", CRASHED: " + r.Panic
	}
	return ""
}

// findRoot returns the fieldtest/ folder of the repo, looked up from the working directory upwards.
func findRoot() string {
	dir, _ := os.Getwd()
	for i := 0; i < 4; i++ {
		p := filepath.Join(dir, "fieldtest")
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return p // repo root: fieldtest/ does not exist yet
		}
		dir = filepath.Dir(dir)
	}
	return "fieldtest"
}
