# CLAUDE.md

Webshop compliance checker (working title). Flutter web frontend + Go backend (both mandatory). Spec-driven.

## Rules for working in this repo

1. **`specs/` is the source of truth.** Read `specs/README.md` and the relevant spec file before changing code.
   If a request contradicts a spec, say so and update the spec first (with the user's agreement).
2. **Spec → test → code.** Every test cites a spec ID in a comment (`// Spec: R6-2`). No behaviour without a spec ID.
3. **Algorithms first, Claude as fallback** (ADR-3, `specs/06-detection-and-ai.md`). Never add an LLM call where a deterministic check can work.
   The LLM may never turn `failed` into `passed`; it must quote evidence.
4. **No user accounts** (ADR-1). Do not add login, user tables or per-person storage.
   Database: local Postgres by default, Supabase optional (ADR-5); only the Go backend connects, no Supabase Auth, no DB access from Flutter.
5. **EU-level legal scope** (ADR-2). Legal rules cite EU articles in `specs/01-legal-scope.md`. Do not mark a legal rule `verified` without the `legal-checked` entry.
6. **Never submit forms or place orders on third-party shops** (`specs/05-crawler.md`). SSRF rules are mandatory for any outbound request.
7. **Honesty:** never describe a score or result as "compliant". Use the disclaimer from `specs/01-legal-scope.md`.
8. **Language:** code, comments, specs in English; all user-facing text in German.
9. Secrets only via environment (`deploy/.env`, git-ignored). Never commit API keys.

## Layout

`specs/` · `backend/` (Go module `compliancechecker`) · `frontend/` (Flutter) · `testcorpus/` · `deploy/`

## Commands (once toolchains are installed)

- Backend: `cd backend; go vet ./...; go test ./...`
- Frontend: `cd frontend; flutter analyze; flutter test`
- DB: not used by default (ADR-6). Optional local PostgreSQL 17 (Windows service `postgresql-17`, localhost:5432) via `DATABASE_URL` in `deploy/.env` (ADR-5). Supabase optional. psql: `C:\Program Files\PostgreSQL\17\bin\psql.exe`

## Status

- Installed: Go 1.27, Git, GitHub CLI (logged in as Patrickfaessler), Flutter 3.47.9 (`C:\src\flutter`, on the user PATH since 2026-11-08; old shells still need the PATH line below).
  Also installed 2026-11-08: Google Chrome, Docker Desktop. WSL 2 NOT yet (needs an admin shell: `wsl --install --no-distribution`, then reboot); Docker only works after that.
  Repo: https://github.com/Patrickfaessler/webshop-compliance-checker (public, MIT; axe-core MPL-2.0, see THIRD_PARTY_NOTICES.md). Line endings LF via `.gitattributes`.
- Backend verified: `go vet`, `go test ./...` green. Done: scoring (S-1), rule A6 (verified against the corpus), SSRF address filter (`backend/internal/ssrf`).
  `backend/internal/corpus` runs `testcorpus/cases`; register each new rule in `allRules()` there.
- Browser: `internal/crawler` drives Edge/Chrome/Chromium with **chromedp** (not Playwright, ADR-4; chromedp v0.22 has a generic API: `chromedp.Run/Do/Call/Listen/Evaluate[T]`).
  Browser path from `CHROME_PATH` or auto-detected (Edge is installed on this machine). axe-core 4.10.2 is embedded (`internal/crawler/axe/axe.min.js`).
  Browser tests skip themselves when no browser exists. Without a browser the API falls back to start-page-only scanning.
- Server deploy: `deploy/docker-compose.server.yml` (Traefik + Let's Encrypt; only `DOMAIN`/`ACME_EMAIL` in `deploy/.env`; check./teehaus./radwerk./seifen.<DOMAIN>, DEP-1). Live since 2026-11-08 on vps1-ubuntu (37.27.218.167, Hetzner DNS): https://check.patrick-faessler.dev, shops on teehaus./radwerk./seifen.patrick-faessler.dev; repo in ~/webshop-compliance-checker (branch main), RATE_LIMIT_PER_HOUR=20 in its deploy/.env for testing. ufw needs 80/443 allowed (hairpin for the scanner). API reads `TRUSTED_PROXIES` (C-RL-PROXY).
- Test shops: `testshops/` (generator `gen/`, output `site/`, local server `serve/` on 127.0.0.1:5500). GitHub Pages publish (branch `gh-pages`, `git subtree push --prefix testshops/site origin gh-pages`) is NOT done yet. `internal/e2e` crawls them locally and checks `expected.json`. Scanning them through the local app needs `ALLOW_LOOPBACK_TARGETS=1` + `API_ADDR=127.0.0.1:8080` (C-SSRF-DEV, dev only) and `RATE_LIMIT_PER_HOUR=100`.
- Rules done and verified on the corpus: A1–A6 (register new ones in `internal/ruleset` (used by the API and the field test), `internal/corpus/corpus_test.go` AND the e2e lists in `internal/e2e`). R1, R2, R5 done (deterministic, de/en); missing R3, R4, R6, R7 and the AI fallback.
- **A5 keyboard (specs/rules/A5-keyboard.md):** `crawler.probeKeyboard` runs in the crawl tab after DOM/links/axe, real CDP Tab events only, own 30 s budget (probe failure keeps the page). Default sample = start + first category/product/cart/checkout page (`keyboard_sample.go`, max 5); form option "alle Seiten" probes every page with a 10 min scan limit (`Runner.TimeoutAllPages`). Tab limit 50–1000 (default 200) per scan; limit reached without findings → `passed` + `NoteDe`. Scan fields `KeyboardAllPages/KeyboardMaxPresses/KeyboardPages`, migration 0003 (pgstore not yet run against a DB). Radio groups count as one Tab stop.
- **Scans are not stored (ADR-6):** in memory for 1 hour (`scan.Retention`), purged every minute; users download `GET /api/scans/{id}/report.pdf` / `report.json` (`internal/report`, fpdf). `STORE=postgres` switches the PostgreSQL store back on.
- PostgreSQL store (off by default): `internal/pgstore` (pgx, migrations in `backend/migrations`, applied on start-up) when `DATABASE_URL` is set, else in-memory. `cmd/api` loads `deploy/.env` (local: role `checker`, DBs `checker` and `checker_test`). Store contract test: `internal/scan/storetest`.
- Windows Smart App Control sometimes blocks a freshly built test binary in %TEMP% ("Application Control policy has blocked this file"). Not a code error: rerun with `GOTMPDIR` set to another folder, e.g. `$env:GOTMPDIR="$env:LOCALAPPDATAgotest-tmp"`.
- API (interim, worker in the same process): `POST /api/scans`, `GET /api/scans/{id}`, `GET /api/scans/{id}/findings`
  with SSRF check, rate limits (3/h, 1 running per hashed IP), host cooldown, 30-day expiry. Run: `cd backend; go run ./cmd/api` (env `API_ADDR`, `CORS_ORIGIN`).
  Live-tested against https://example.com (browser crawl + axe-core through the API). Packages: `api`, `crawler`, `domutil`, `fetch`, `ratelimit`, `scan`, `ssrf`, `worker`, `scoring`, `rules/*`.
- Frontend verified: `flutter analyze`, `flutter test` (33 tests) green. Result page has a download card (PDF, JSON, copy link) via `url_launcher`; `App(onDownload:)` is injectable for tests. Screens: start page (URL + areas, F1), result page at `/r/:id`
  (progress polling every 2 s, score, rule results, findings, disclaimer, copy link; F7, F11, N3). Uses `http` + `go_router`, plain StatefulWidgets (no Riverpod/dio).
  API base via `--dart-define=API_BASE=http://localhost:8080`. Not yet viewed in a real browser. Missing: finding detail, suggestions, re-scan (postponed, ADR-6).
  To try it: backend `$env:CORS_ORIGIN='http://localhost:5000'; go run ./cmd/api`, frontend `flutter run -d chrome --web-port 5000`.
- In a fresh PowerShell, set PATH first: `$env:Path = 'C:\src\flutter\bin;' + [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')`.
- **Visual report (specs/11-report.md, ADR-7, owner Kahraman):** after the rules, `worker.CrawlAnnotator` re-renders each page with findings (max 15) via `crawler.Session.Capture` (screenshot + element boxes, RP-1…RP-4). `report.HTML()` renders a self-contained HTML report (marks on screenshots, cards, crops, no script); `GET /api/scans/{id}/report.html` (`?download=1` = file). `report.pdf` is printed from that HTML with `crawler.PrintPDF` (tagged PDF, network blocked), `fpdf` text PDF as fallback. Shots live in `scan.Scan.Shots` (memory only, not in pgstore). Capture checks the matched element against the snippet (tag + id/name/for, RP-3a; `crawler.Target`), ids in `domutil.Selector` are CSS-escaped (RP-3b), screenshots ≤ 24 MiB per scan (RP-4). The API renders HTML/PDF once per scan and prints at most 2 PDFs at a time (`internal/api/render.go`, RP-12). `REPORT_OUT=<dir> go test ./internal/e2e -run TestShopReports` writes the reports of the test shops for a visual check.
- **Fix templates (F8, D-3, 2026-11-21):** each rule attaches `rules.Fix{TextDe, Code, NoteDe}` to its findings while checking; shared helpers in `backend/internal/fixes` (`Fill` HTML-escapes page values, `SuggestColor` for A1-3, `DetectLang` for A6, `Tag` parses axe snippets). `axecheck.Check(ids, in, fix)` takes a per-node fix func. Worker copies `Fix` and `Meta.ExplanationDe` onto `scan.Finding` (not in pgstore). Shown on the report card (RP-13, h5 block), in report JSON, in `GET /api/scans/{id}/findings` (`fix`, `explanationDe`, `selector`, `snippet`, `hasCrop`) and on the app page `/r/:id/f/:fid` (`FindingPage`, copy button); crop via `GET /api/scans/{id}/findings/{fid}/crop.jpg`. `Fix.Code` is HTML source, shown verbatim. AI suggestions not yet (route reserved).
- **Legal text rules R1/R2/R5 (2026-11-21):** rules read only crawled pages. Shared helpers in `backend/internal/legal` (`FindLinked` by link text/URL path incl. `Page.RequestedURL` before redirects, `ContentText` without header/nav/footer/aside/form, `Language` = detector → `<html lang>` → lexicon hits, validators for e-mail/EU address/legal form/EU VAT/register) and word lists in `backend/internal/lexicon` (`de.go`, `en.go`). A false "fehlt" is avoided: doubt → `not_assessable` with a "bitte manuell prüfen" note (no AI yet). The crawler queues links by URL **or** anchor text. Corpus page URLs are `file:///corpus/<file>`.
- **Arbitrary sites C-6 + our bot C-BOT (2026-11-28):** `crawler.BlockedError` (robots / bot_protection / redirect) → scan status `blocked` with `ErrorDe` (migration 0004 for pgstore); `crawler.Challenge` detects bot-protection pages; start page redirect within the same eTLD+1 is followed (`Result.Host`); `Page.Empty` (< 200 chars text) and `Page.Overlay` (cookie layer over the page centre) from `contentSignalsScript`; `internal/shopsys` detects shop system + shop signals → `rules.Input.Site`, R5 `not_applicable` without shop; empty start page → legal rules `not_assessable`, empty legal page → found but not loaded. `PageSource.Pages` returns `worker.Crawled`. Scan gets `ShopSystem/IsShop/ScannedHost/NotesDe` (memory only), shown in API, report (HTML/PDF/JSON) and app. User-Agent with `BOT_INFO_URL` (default check.<DOMAIN>/bot.html, `frontend/web/bot.html`).
- **I1 AI/bot preferences (2026-11-28, specs/rules/I1-ai-bot-preferences.md):** information check, state `info` (S-5, migration 0005), never scored, shown in its own block "Hinweise (keine Pflicht)" (app, HTML/PDF/JSON, API `ruleResults[].info` = `rules.InfoReport`). Reads `rules.Site.Files` (robots.txt, `/.well-known/tdmrep.json`, `/llms.txt` via `crawler.FetchSiteFiles`) and `Page.Headers` (x-robots-tag, tdm-*, content-usage). Pinned bot list + TDM words in `lexicon/aibots.go` (bump `AIBotsVersion`). robots.txt parsing in `internal/robotstxt` (RFC 9309, shared with the crawler). Registered in `internal/ruleset`, e2e (expects `info`); not in the corpus.
- **Fix workflow FX-1/2/3 (2026-11-28, specs/12-fix-workflow.md "Implementation state"):** `rules.Fix` has `After` (snippet with fix, patches in `fixes/patch.go`), `Template` (+ `Params`, filled by `fixes.FromTemplate`/`Values`), `Preview` (declarative, applied by `crawler.Capture` → `Shot.AfterImage`, `Finding.AfterBox`, max 15) and `WhereDe` (shop-system hint, `fixes/where.go`, set by the worker). API `fix.template/after/whereDe`, `hasAfterCrop`, `…/after.jpg`; report shows before/after crops. App `FindingPage` edits params with live check, fill in `lib/fix_template.dart`; keep it in sync with `fixes.Fill` via `testdata/fill-cases.json` (Go + Dart tests).
- **Field test T-4 (2026-11-28):** `cd backend; go run ./cmd/fieldtest` scans `fieldtest/shops.csv` (git-ignored, never commit shop names) into `fieldtest/out/<date>/`; fill in the `*.review.json` files, then `go run ./cmd/fieldtest -metrics` (Markdown without shop names). Details in specs/09-testing.md T-4.
- Linux dev (nb1-arch, 2026-11-21): Go 1.27.4 + Flutter 3.47.9 via mise; browser tests need `CHROME_PATH=/usr/bin/chromium`. No Postgres/Docker there.
- Next: legal rules R3/R4 (cookie states C-4), R6/R7, the Claude fallback; egress proxy; PostgreSQL store + River queue on the local Postgres.
