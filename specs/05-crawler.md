# 05 Crawler, browser states, safety

Status: draft · implemented 2026-11-05: C-SSRF filter (`internal/ssrf`), SSRF-safe fetcher, rate limits, browser crawler (`internal/crawler`, chromedp, see ADR-4) with request interception, robots.txt, 50-page / depth-3 limits, legal links first, axe-core injection.
Implemented 2026-11-28: C-6 (blocked status, challenge/overlay/empty detection, same-site redirect, shop system and shop signals in `internal/shopsys`) and C-BOT (User-Agent with contact URL, `BOT_INFO_URL`, info page `frontend/web/bot.html`).
Not yet: egress proxy (DNS-rebinding window remains for the browser), parallel tabs (pages are loaded one at a time), cookie states C-4, checkout C-3, product/category page selection by shop selectors (C-2 uses link keywords only).
Read "Playwright" in this file as "headless Chromium via chromedp".

## Limits (C-1)

| Parameter | MVP value |
| --- | --- |
| Max pages per scan | 50 |
| Domain | exact host of the start URL plus its `www` variant; no other subdomains |
| Link depth | 3 from start page |
| Duplicates | a directory and its index file (`/x/`, `/x/index.html`, `index.htm`, `index.php`) are one page |
| Page load timeout | 15 s load, then settle (C-1a, max 2 s) |
| Total scan time | 5 min, then report is marked `incomplete` |
| Total scan time, mode „alle Seiten“ (A5) | 10 min (the user chose the keyboard probe on every page, `rules/A5-keyboard.md`) |
| Parallel tabs per scan | 4 (`CRAWL_PARALLEL`, default 2, C-7b) |
| Politeness | obey `robots.txt` (a disallowed page is skipped and listed), max 2 requests/s per host, own User-Agent with contact URL |

## Settle after load (C-1a)

Client-rendered shops (React, Vue, Shopify themes) add content after the load event. A page is read (DOM, links, axe,
keyboard probe) only when it has settled:

- at least 0.7 s after the load event (cookie banners often appear on a timer), at most 2 s;
- settled = no network request in flight for 0.5 s **and** no DOM change for 0.5 s **and** no visible loading
  indicator: `[aria-busy="true"]`, `role=progressbar`, or a `role=status` / `.loading` / `.spinner` / `.skeleton`
  element whose text says it is loading (`wird geladen`, `werden geladen`, `lädt`, `laden…`, `bitte warten`, `loading`,
  `please wait`; review of #12, 2026-11-30), or any visible text whose whole content
  is a loading phrase (`Wird geladen …`, `Bitte warten`, `Loading…`; W5, 2026-11-30);
- reaching 2 s is not an error: the page is read as it is then (pages that never stop changing, e.g. tickers).

The capture for the visual report uses the same rule, so screenshots show what the rules saw. Code: `crawler/settle.go`.

**C-1b Page replaced by script (2026-11-30).** A page may replace itself by script after load (language redirect,
reload after consent: `location.replace`, `location.href = …`). When the document is replaced while the crawler
waits for it to settle or reads it (DOM, links, axe), the crawler waits for the new document to settle and reads it
from the start, at most **2** times per page; the page's URL is then the new document's URL (it went through the
same SSRF check as every request). A third replacement fails the page as before. Found in the review of #12.

## Viewport (C-9, W7 D1, decided and implemented 2026-11-30)

Every tab that crawls, runs axe-core or the keyboard probe uses a **1280×900** viewport (device scale 1), the same as the
report screenshots (RP-1). Before, the crawl tab set none and headless Chromium rendered at 800×600, so a finding could
describe the tablet layout while its screenshot showed the desktop layout. The change shifts the results of every rule:
corpus, test shops and the field-test baseline are re-run in the same change. A mobile pass (390 px) is a separate, later
option. Code: `crawler/viewport.go`, set in `Session.load` before navigation; test `TestCrawlViewport`. Corpus and test
shops gave the same results at 1280×900 (2026-11-30); the field-test baseline still has to be retaken.

## Page selection (C-2)

1. Start page.
2. Links found by role: legal notice, privacy, terms, withdrawal (footer first, then any page).
3. Up to 5 category pages and 10 product pages (found by shop-system selectors, then by structured data `Product`).
4. Cart page (link words also `basket`, `panier`, `winkelwagen`, `carrello`, `koszyk`; W6).
   Many shops disallow cart and checkout in `robots.txt` (8 of 15 reviewed shops in fieldtest-1); the crawler obeys
   it and the report says so: `Warenkorb und Kasse wurden nicht geprüft: Die robots.txt des Shops verbietet Bots den
   Zugriff. Formulare dort (z. B. Adresse, Zahlung) bitte selbst prüfen.` (W6). Whether a user-requested check may
   load these pages anyway is an open question.
5. Checkout: **only in our own test shop**. For other shops, checkout is read only if reachable without input (C-3).

## Legal links (C-2 addition, 2026-11-21)

Links whose URL **or link text** matches a priority word are visited first; each page records the URL requested before
redirects (`RequestedURL`), so rules can match a link to the page it led to.

## Checkout (C-3)

- Test shop: add a test product, fill test data, advance to the last step, record the order button label, **stop before submit**.
- Third-party shop: never fill or submit forms; if the cart/checkout needs input, rule R6 is `not_assessable`.

## Cart and checkout behind robots.txt (C-10, W7 D2, decided 2026-11-30)

- **C-10a (now; report note since W6, PR #27):** robots.txt is obeyed for cart and checkout like for every page (C-1). When the cart or checkout is
  disallowed, the report says so: `Warenkorb und Kasse wurden nicht geprüft: Die robots.txt des Shops verbietet Bots den
  Zugriff.` (field test 1: 8 of 15 shops).
- **C-10b Owner check — specified, postponed (2026-11-30).** Lets a verified shop owner have the cart and the first
  checkout step checked although robots.txt disallows them. Not built: the crawler never adds products (it never
  submits forms, C-3), so it would only see the **empty** cart, and most shops redirect an empty checkout to the cart.
  The defects missed in field test 1 sat in the full cart and the address form. Revisit only if the team allows
  add-to-cart for verified owners (a change to C-3) or a second field test shows defects on empty carts.
  - **C-10b-1 Token.** The start page offers `Ich bin Inhaber dieses Shops`. `POST /api/owner-tokens {url}` returns a
    random token (128 bit, base32, prefix `wcc-`) bound to the URL's host and its `www` variant, valid 24 h. Tokens
    live in memory only, stored hashed (ADR-1 no accounts, ADR-6 nothing stored); the same rate limits as scans (C-RL).
  - **C-10b-2 Proof.** The owner puts the token on the shop in **either** form: `<meta name="wcc-verify"
    content="TOKEN">` in the start page's `<head>` (read from the rendered start page), **or** a text file
    `/.well-known/wcc-verify.txt` whose first line is the token (fetched with the SSRF-safe fetcher, ≤ 1 KiB,
    `text/plain`, no redirect to another host). The scan request carries the token; the proof is checked once when the
    scan starts. Comparison in constant time.
  - **C-10b-3 Effect.** With a valid proof, URLs that `IsCartOrCheckout` matches may be loaded despite `Disallow`: at
    most **2** pages (the cart and the first checkout step linked from it), read-only, never a form submit, never a
    click (C-3). Every other robots.txt rule, the page limits, politeness, SSRF rules and bot-protection handling (C-6a)
    stay unchanged. The report says `Inhaberschaft bestätigt (Meta-Tag|Datei). Warenkorb und Kasse wurden trotz
    robots.txt geprüft.` and the C-10a note is not shown.
  - **C-10b-4 No or wrong proof.** The scan runs as in C-10a (robots.txt obeyed) with the note `Inhaberschaft nicht
    bestätigt: Der Code wurde weder im Meta-Tag noch in /.well-known/wcc-verify.txt gefunden.` A failed proof never
    stops the scan.
  - **C-10b-5 Limits.** A token proves control of the site for this check only. It is not reusable for another host,
    not shown in reports or URLs, and is discarded after 24 h or when the scan ends, whichever is later.
  - Acceptance when built: C-10b-A1 a test shop with the meta tag and a cart `Disallow` gets its cart page checked;
    C-10b-A2 the same with the file; C-10b-A3 a wrong or expired token leaves robots.txt obeyed and adds the C-10b-4
    note; C-10b-A4 no more than 2 disallowed pages are loaded; C-10b-A5 a token for host A does not work on host B.

## Parallel probes per page (C-5, idea 2026-11-28; postponed after measurement)

Expensive per-page probes (A5 keyboard today, later form probes) run one after another in the crawl tab. With "alle Seiten"
(A5-8) that is up to 50 × 30 s. Idea: run them **in parallel tabs**, one page per tab.

- **C-5a** After the crawl, probes run from a pool of `PROBE_PARALLEL` tabs (default 2, max 4 = C-1 tab limit) in the same
  browser. Each tab reloads its page (browser cache allowed), so probes do not share focus or DOM state.
- **C-5b** Politeness is kept: all tabs share one per-host limiter (2 requests/s, C-1); the probe phase still counts
  towards the total scan time.
- **C-5c Focus.** Real key events only reach a focused page. Each probe tab enables focus emulation
  (`Emulation.setFocusEmulationEnabled`) so Tab events work in background tabs; a test proves the same A5 result with 1 and
  with 4 tabs on the test shops.
- **C-5d Deterministic output.** Results are sorted by page order of the crawl, never by finish time; the Tab limit (A5-8)
  stays per page. Report and score must not depend on `PROBE_PARALLEL`.
- **C-5e Resources.** Each tab costs memory (~100–300 MB); the pool shrinks to 1 when the host has < 2 GB free.
  Tests use fake clocks/budgets, not real timeouts (cf. the timing-dependent probe tests noted in PR #10).
- **C-5f Form probes** (future) may only focus fields and read attributes/states on third-party shops; never type or
  submit (principle 5). Error-message checks that need input run only in the test shops.
- Measure first: time per probe page on the test shops and 5 real shops (T-4) before and after; adopt only if the
  "alle Seiten" scan gets clearly faster without changing results.
- **Measurement 2026-11-28 (test shops, local, `TestMeasureProbes` with `MEASURE_PROBES=1`):**

  | Shop | Pages | Sample (5 probed) | All pages | Extra probe time per page |
  | --- | --- | --- | --- | --- |
  | teehaus | 12 | 12.7 s | 13.0 s | ~0.05 s |
  | radwerk | 11 | 15.8 s | 20.6 s | ~0.8 s |
  | seifen | 12 | 12.8 s | 13.2 s | ~0.05 s |

  Loading and settling a page costs ~1.2 s (700 ms settle + 500 ms host interval), more than a probe on every test shop.
  C-5a reloads each page in its probe tab, so parallel probes would make these scans **slower** and send more requests to
  the shop. **Decision: not adopted for now.** The field test records the probe time per page (`probeSec`, metrics line
  "Keyboard probes (C-5)", `rules.KeyboardReport.Duration`); revisit when real shops show probes clearly longer than a
  page load (e.g. mean > 3 s or probe share > 40 % of the runtime in "alle Seiten" mode).

## Arbitrary sites (C-6, 2026-11-28)

Any public URL can be scanned, not only WooCommerce. The crawler must fail **honestly**, never with a false result:

- **C-6a Bot protection** (Cloudflare/Akamai challenge page, CAPTCHA, HTTP 403/429 on the start page): scan ends as
  `blocked` with "Die Seite lässt automatische Prüfungen nicht zu"; no rule results. We never try to bypass it.
- **C-6b Consent wall / overlay** covering the page: pages are still checked; A-rules on elements hidden behind the
  overlay are reported only if axe sees them; the report notes "Cookie-Banner überdeckt die Seite".
- **C-6c Single-page apps:** wait for network idle (C-1); a page whose visible body text is < 60 characters after load (a short but complete legal notice has
  ~100–200, a single-page app that did not render almost none) is marked
  "leer nach Laden" (`Page.Empty`). An empty start page makes all legal rules `not_assessable`; an empty legal page counts as
  found but not loaded (`legal.FindLinked`), so R1/R2/R5 say "nicht prüfbar", never "fehlt". A report note counts empty pages.
  Challenge pages after the start page are skipped and counted in a note (C-6a).
- **C-6d Not a shop** (no shop system, no schema.org Product/Offer, no cart/checkout link or button on any page): R5–R7 are
  `not_applicable` with "kein Shop erkannt"; A-rules, R1, R2 and I1 still run. Rules without site data (corpus) assume a shop.
- **C-6e Redirect to another host** on the start page: follow once if it is the `www` variant or the same registrable
  domain (scan that host), else stop with a German message naming the target.
- **C-6f Shop system detection** (WooCommerce, Shopify, Shopware, Magento, JTL, Wix, …) by signatures, recorded in the
  scan and report (used by C-2, FX-3, T-4).

- **C-6g Shop outside the EU** (W7 D9, implemented 2026-11-30). When no crawled page shows an EU language, a price in
  EUR or another EU currency, or shipping to an EU country, the report adds the note `Der Shop richtet sich nicht
  erkennbar an Kunden in der EU. Die Rechtsregeln folgen EU-Recht.` No rule state changes (ADR-2). Signals
  (`shopsys.EUTargeted`): `<html lang>` with an official EU language other than English, or English with an EU region
  (`en-IE`); a currency in visible text (`€`, `EUR`, `PLN`, `zł`, `CZK`, `Kč`, `HUF`, `Ft`, `RON`, `lei`, `DKK`, `SEK`,
  `BGN`, `лв`), JSON-LD `priceCurrency` or `product:price:currency`; a shipping word (`Versand`, `Lieferung`,
  `ship`, `delivery`, …) followed within 60 characters by an EU country (de/en name), `EU` or `Europa`/`Europe`.

## Findings from the first field test run (C-7, 2026-11-28)

First T-4 run (from vps1, a data centre outside DE/AT): the first two shops, both large Shopify shops, hit the 5-minute
limit (`incomplete`) after 25 and 48 pages (~6–12 s per page; test shops ~1 s). One shop redirected the scanner to its
English EU version, and both crawls contained the same page twice. These items follow from that; each needs the
measurement or acceptance named in it before it is built.

- **C-7a Phase timing.** The crawler records per page: load until network idle, settle wait, DOM/links/signals, axe-core,
  keyboard probe (ms each). Not shown to users; the field test stores them (T-4d) so the next change targets the slowest
  phase instead of guessing. *Implemented 2026-11-28:* `rules.Page.Timing` (`PageTiming`), field test `phases` per page and
  a metrics line with the mean per phase and the share of runtime outside page phases.
- **C-7b Parallel page tabs** (uses the C-1 limit of 4 tabs). After the start page (decided alone: C-6a, C-6e, C-BOT),
  pages are loaded by a pool of `CRAWL_PARALLEL` tabs (default 2, max 4). Unlike C-5 nothing is loaded twice.
  - Politeness unchanged: one per-host limiter spaces **navigation starts** ≥ 500 ms apart (2 pages/s, C-1); robots.txt,
    SSRF, challenge handling and `MaxPages` as before. Fewer tabs when the host has < 2 GB free (as C-5e).
  - Deterministic output: the page list is ordered by discovery (priority, depth, discovery index), not by finish time;
    a page that finishes after `MaxPages` was reached is dropped. Findings, score and report must not depend on
    `CRAWL_PARALLEL`.
  - Acceptance: identical rule results on the test shops with 1, 2 and 4 tabs; in the field test the share of
    `incomplete` scans drops clearly (target: ≥ 80 % of shops with ≤ 50 pages finish within 5 min, N11). If C-7a shows
    the time is spent in CPU-bound axe runs on the server, measure CPU saturation before raising the default.
  - *Implemented 2026-11-28:* pages are **loaded ahead** by up to `CRAWL_PARALLEL` tabs, but every decision
    (blocking, duplicates C-7c, the A5 sample, queueing links) is taken in queue order on the loaded page, exactly as
    with one tab, so the result is identical by construction; the A5 probe runs in the still open tab at that point
    (focus emulation, C-5c). A page loaded ahead and later skipped is wasted work (at most `CRAWL_PARALLEL − 1` page
    loads). Test shops: same pages, sample and axe results with 1, 2, 4 tabs (`TestParallelCrawlIsDeterministic`);
    crawl time 12.8 → 7.8 s (2 tabs) on teehaus/seifen, 15.8 → 10.8 / 8.9 s (2 / 4 tabs) on radwerk; 4 tabs gain
    nothing more where the 500 ms navigation spacing is the limit.
- **C-7c Duplicate pages.** Seen: `/pages/kontakt` and `/pages/kontakt?livechat`; `/en/pages/imprint` and
  `/en-eu/pages/imprint`. Rules for the visited set (in addition to C-1 "Duplicates"):
  - a page that declares `<link rel="canonical">` on the same site is keyed by its canonical URL; a page whose canonical
    URL was already crawled is dropped (not counted, no findings);
  - query parameters are ignored in the key unless they select content: the allowlist is `page`, `p`, `id`, `product`,
    `variant`; links with `q` (search results) are not followed; tracking and UI parameters (`utm_*`, `ref`, `sort`,
    `livechat`, …) are dropped before queueing;
  - locale variants: when the start page lists `hreflang` alternates, only links under the start page's own locale
    prefix are followed (`/en-eu/…` not `/en/…`).
  - A canonical URL pointing to the start page from another page is ignored (common misconfiguration; it would collapse
    the crawl into one page). *Implemented 2026-11-28* (`crawler/dedupe.go`; a dropped duplicate was loaded but is not
    counted).
- **C-7d Region and language.** Shops redirect by IP and `Accept-Language`. The scanner sends
  `Accept-Language: de-DE,de;q=0.9,en;q=0.5` by default (later: language chosen in the form). When the start page lands on
  another locale or language than the start URL implies (redirect to `/en-eu/`, `<html lang>` not matching the URL's
  country domain), the report adds the note "Der Shop hat uns auf die Version … weitergeleitet. Kundinnen und Kunden in
  Ihrem Land sehen möglicherweise eine andere Version." No country spoofing (no proxies to fake a location).
  *Implemented 2026-11-28:* `fetch.AcceptLanguage` sent by the fetcher and every browser tab; `worker/locale.go` adds
  the note when the start page's first path segment changes to a locale (`/en-eu/`) or `<html lang>` differs from the
  language of a country domain (`.de/.at/.ch` → de, `.fr` → fr, …).

## Rendered visibility (C-8, 2026-11-30, from fieldtest-1 W1)

The rules judge the captured HTML, which also holds content the visitor never sees: `<template>` content, closed
`<dialog>`s and modals, elements hidden by stylesheet classes (`class="hidden"`), fallback content of `<video>`.
In the field test this made up most A4 false alarms (e.g. 174 empty headings from one off-canvas `<template>`).

- After the settle wait and **before** the DOM is read and axe runs, the crawler marks every image, svg, form field,
  button, link, heading, `[role]` element, iframe and media element that the browser does not render
  (`checkVisibility()` with `visibility:hidden`, plus fallback content of `<video>`/`<audio>`/`<object>`) with
  `data-wcc-hidden="1"`. The mark is never shown: snippets drop it.
- axe nodes on a marked element are dropped by every axe-based rule.
- `domutil.Hidden` (all DOM rules) also treats `<template>` content as hidden; `domutil.NotRendered` adds the mark,
  closed `<dialog>` and media fallback (also without a browser). A2 and A4 judge only rendered elements. A3 keeps
  judging fields that are merely hidden, because filter boxes and dialogs open on a click and their fields need a
  label then (a field test finding was a real defect of this kind).
- Pages are judged in their initial state at the crawl viewport (see `open-questions.md`, viewport).

- **C-8a Animations (2026-11-30, W4):** after the settle wait the crawler waits until every running animation with a
  finite end has finished, at most 1.5 s; infinite animations (spinners, marquees) are ignored. Before C-8a a consent
  banner fading in was measured half transparent and its text reported as low contrast.

## Our own bot (C-BOT, 2026-11-28)

- Product token `ComplianceCheckerBot`; User-Agent `ComplianceCheckerBot/0.2 (+<info URL>; …, no AI training)`. The info
  URL defaults to `https://check.patrick-faessler.dev/bot.html` (`frontend/web/bot.html`, German + English: what the bot
  does, how to block it, contact via GitHub issues) and can be changed with `BOT_INFO_URL`.
- robots.txt: we use our own group if present, else `*` (RFC 9309). Groups for AI bots (`GPTBot`, …) do not apply to us.
  A start page disallowed for us → scan ends `blocked` ("robots.txt erlaubt keine Prüfung"), I1 still reports.
- We are not mining for training: pages are processed for one report and dropped after 1 hour (ADR-6).
- Open (see `open-questions.md`): should a TDM reservation (I1-3/I1-5) also switch off the Claude fallback for that site?

## Browser states for cookie checks (C-4)

Each state uses a fresh browser profile with empty storage and no cache.

1. `no_interaction`: load page, do nothing, wait for network idle, log all requests and cookies.
2. `rejected`: click reject, reload, log requests and cookies.
3. `accepted`: click accept, log requests and cookies (comparison only).

Banner not found → R3/R4 `not_assessable` unless trackers load in `no_interaction`, which is a violation even without a banner.

## SSRF protection (C-SSRF)

- Only `http` and `https`, ports 80 and 443.
- Resolve the host; reject loopback, private, link-local, unique-local and cloud-metadata ranges
  (`10/8, 172.16/12, 192.168/16, 127/8, 169.254/16, 100.64/10, ::1, fc00::/7, fe80::/10`).
- Re-check after every redirect and for **every** sub-request the browser makes (egress proxy).
- Browser runs in its own container with no route to internal networks; only the egress proxy has outbound access.
- Pin the resolved IP for the connection (defence against DNS rebinding).
- **C-SSRF-DEV (local testing only):** `ALLOW_LOOPBACK_TARGETS=1` additionally allows hosts that resolve only to
  loopback addresses (`127/8`, `::1`), on any port, so the local test shops (T-3) can be scanned through the app.
  All other blocked ranges stay blocked. The API refuses to start with this switch unless `API_ADDR` listens on
  a loopback address. Never set it on a deployed server.

## Abuse limits without accounts (F12 / C-RL)

- Per client IP: max 3 scans per hour (configurable with `RATE_LIMIT_PER_HOUR` for local testing), max 1 running scan.
- Per start address: a scan of the same start URL (scheme, host, path; query and fragment ignored) within 10 minutes returns the existing result instead of scanning again. Per URL, not per host, because several shops can share one host (hosting platforms, the test shops on GitHub Pages, T-3).
- **C-RL-PROXY:** behind a reverse proxy, `TRUSTED_PROXIES` (comma-separated CIDRs) names the proxy addresses. Only for a request whose connecting address is in that list, the client IP is the **last** entry of `X-Forwarded-For` (the one the proxy itself appended; earlier entries are client-controlled). Otherwise `X-Forwarded-For` is ignored. Empty = never trust it.
- Global cap on running scans; excess scans are queued and show the queue position.
- Optional proof-of-work or CAPTCHA token on `POST /scans` if abuse appears (decision deferred).

