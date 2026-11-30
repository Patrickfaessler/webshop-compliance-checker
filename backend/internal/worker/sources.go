package worker

import (
	"context"
	"errors"
	"net/url"

	"compliancechecker/internal/crawler"
	"compliancechecker/internal/fetch"
	"compliancechecker/internal/rules"
)

// CrawlSource crawls the site in a headless browser (up to Options.MaxPages pages, axe-core on each).
type CrawlSource struct {
	Crawler *crawler.Crawler
	Options crawler.Options
	Robots  crawler.Getter // fetches robots.txt; nil = ignore robots.txt
}

func (c CrawlSource) Pages(ctx context.Context, startURL string, kb crawler.KeyboardOptions, progress func(done, total int)) (Crawled, error) {
	opt := c.Options
	opt.Keyboard = kb // A5 mode and Tab limit of this scan
	res, err := c.Crawler.Crawl(ctx, startURL, opt, c.Robots, progress)
	if err != nil && len(res.Pages) == 0 {
		return Crawled{Incomplete: res.Incomplete}, err
	}
	return Crawled{Pages: res.Pages, Incomplete: res.Incomplete, Challenged: len(res.Challenged), Host: res.Host, Files: res.Files, Skipped: res.Skipped}, nil
}

// FetchSource loads only the start page over plain HTTP. No browser, so no axe-core results:
// rules that need axe report not_assessable. Fallback when no browser is installed.
type FetchSource struct {
	Client *fetch.Client
}

// No browser, so no keyboard probe either: A5 reports not_assessable.
func (f FetchSource) Pages(ctx context.Context, startURL string, _ crawler.KeyboardOptions, progress func(done, total int)) (Crawled, error) {
	p, err := f.Client.Get(ctx, startURL)
	if err != nil {
		return Crawled{}, err
	}
	if vendor, ok := crawler.Challenge(p.Status, string(p.Body)); ok {
		return Crawled{}, &crawler.BlockedError{Reason: crawler.BlockedProtection, Detail: vendor} // C-6a
	}
	if p.Status >= 400 {
		return Crawled{}, errors.New("start page returned an error status")
	}
	if progress != nil {
		progress(1, 1)
	}
	files := crawler.FetchSiteFiles(ctx, f.Client, siteBase(p.FinalURL)) // I1
	return Crawled{Pages: []rules.Page{{URL: p.FinalURL, RequestedURL: startURL, HTML: string(p.Body)}}, Files: files}, nil
}

// siteBase is scheme://host of a URL ("" if it does not parse).
func siteBase(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
