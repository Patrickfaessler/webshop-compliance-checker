# 02 Requirements

Status column: draft / reviewed / implemented / verified (see `README.md`).

## Functional

| ID | Requirement | Prio | Acceptance criterion | Status |
| --- | --- | --- | --- | --- |
| F1 | Enter a shop URL, choose check areas (accessibility, legal), start a scan. No login. Options for A5: keyboard probe on all pages (10 min), Tab limit 50–1000 (A5-8). | Must | Invalid or internal URLs are rejected with a German message (C-SSRF); a valid request returns a scan ID and a result link | draft |
| F2 | Crawler visits up to 50 pages incl. product, cart, checkout (checkout only in test shop) | Must | Limits from `05-crawler.md` hold; visited pages are listed in the report | draft |
| F3 | Automatic WCAG checks A1–A7 | Must | Corpus: recall ≥ 90 %, false alarms ≤ 10 % per rule | draft |
| F4 | Provider identification check (R1) | Must | Each missing mandatory field named individually | draft |
| F5 | Privacy notice, cookie banner, trackers before consent (R2–R4) | Must | Tracker requests listed per browser state with domain | draft |
| F6 | Terms, withdrawal information, order button, withdrawal function (R5–R7) | Must | Button label quoted verbatim | draft |
| F7 | Report with score, severity, list of all findings | Must | Score reproducible from rule results (`04-scoring.md`) | draft |
| F8 | Finding detail: explanation, location (URL + selector), screenshot, suggested fix | Must | Fix is copyable; its origin (`template` or `ai`) and evidence are visible. Trace: A1-F…A6-F, RP-13, app page `/r/:id/f/:findingId` | draft |
| F9 | Compare a new scan with an uploaded JSON report (reference): per-finding states new / unchanged / changed / fixed / not comparable, coverage shown separately, HTML/JSON export, CLI with CI exit codes (`14-scan-compare.md`, E2-1…E2-6) | Must | E2-6 comparison corpus (≥ 12 cases) green in CI; a page not reached again never counts as fixed. **Raised from Later (2026-12-17, outline section 13):** no stored history needed, the user uploads the reference (ADR-6 stays) | draft |
| F10 | Download the finished report as **PDF** (German) | Must | PDF has URL, date, score with its wording (S-3), all rule results, all findings with location, and the disclaimer from `01-legal-scope.md` on the first page. Raised from Should: the download is the only lasting copy (ADR-6). Printed from the HTML report when a browser is available, text PDF otherwise (ADR-7) | draft |
| F11 | Result link `/r/{id}` readable by anyone who has it, while the scan is in memory | Must | ID has ≥ 128 bits of randomness; not listed anywhere; **expires 1 hour after the scan was created (ADR-6)**; the page tells the user until when and to download the report | draft |
| F12 | Abuse protection without accounts | Must | Rate limits per IP and per target host as in `05-crawler.md` | draft |
| F13 | Download the finished report as **JSON** | Must | Versioned format (`format`, `version`) with scan data, rule results and findings incl. selector and snippet; same content as the PDF. **Version 2** (E2) adds settings, rule versions, per-page × rule × state coverage and element identity; v1 files stay readable | draft |
| F14 | View and download the finished report as **HTML** with a screenshot of each affected page and the faulty elements marked (`11-report.md`) | Must | Every finding with a visible element has a numbered frame on the right page; frame and finding card link to each other; self-contained file without script; passes A1–A6 (RP-A2, RP-A3) | draft |

| F15 | Scan any public URL; unsupported or protected sites end with an honest German message instead of wrong results (C-6) | Must | Field test T-4 on ≥ 30 real shops: 0 crashes, every `blocked`/`incomplete` scan says why | implemented (C-6, C-BOT; field test T-4 open) |
| F16 | Information on AI/bot usage preferences: what robots.txt, TDMRep, Content-Usage and the terms say to known AI bots, and the legal default (I1) | Should | Per-bot table with quoted robots.txt line; never in the score (S-5) | implemented (I1, 2026-11-28; legal check open) |
| F17 | Fix workflow: before/after view and an adjustable suggestion with live check (`12-fix-workflow.md`, FX-1, FX-2) | Must | Edited parameters update code and diff without a server call; A1 shows the new contrast ratio | partly implemented |
| F19 | Apply a fix to the source of an allowlisted own test shop, verify it by re-scanning, undo it (`13-fix-apply.md`, E1-1…E1-6; ADR-8) | Must | Section 14 demo of the outline runs end to end on the Werkstatt shop; E1 integration tests green | draft |

Removed from V2: user accounts, scheduled scans, e-mail notifications (ADR-1). Not stored for now: scan results (ADR-6); the comparison (F9) works on a report the user uploads.

## Non-functional

| ID | Category | Requirement | Measurement | Status |
| --- | --- | --- | --- | --- |
| N1 | Performance | 50 pages in < 5 min **without** Claude calls | Reference env: 4 vCPU, 8 GB RAM, test shop local in Docker | draft |
| N2 | Comprehensibility | German explanations without jargon | Review by 3 non-technical people | draft |
| N3 | Honesty | Disclaimer on report, detail view and PDF | Visual check, widget test | draft |
| N4 | Privacy | Only public pages; no form input on third-party shops; no personal data stored; **scans are never written to disk and are deleted from memory 1 hour after creation (ADR-6)**; IPs only kept transiently (hashed) for rate limiting | Code review, purge test | draft |
| N5 | Extensibility | New rule = new Go package implementing `Rule`, no change to core | Example rule in repo | draft |
| N6 | Security | SSRF protection (`05-crawler.md`); HTTPS; no secrets in repo | Unit tests for address filter | draft |
| N7 | Accessibility of the tool | The Flutter UI passes A1–A6 | Self-scan in CI | draft |
| N8 | Quality | Backend coverage ≥ 70 %; CI runs all tests on each push | `go test -cover`, CI | draft |
| N10 | Performance | Expensive probes (A5, later forms) may run in parallel tabs without changing results (C-5, idea) | Same results with `PROBE_PARALLEL=1` and `4` on the test shops; runtime of "alle Seiten" measured before/after | postponed (measured 2026-11-28, see C-5) |
| N11 | Performance on real shops | A shop with ≤ 50 pages is scanned within the 5-minute limit (C-1, C-7) | Field test (T-4): ≥ 80 % of such shops finish without `incomplete` | draft |
| N9 | AI minimisation | Claude is called only on fallback (D-rules); share of findings needing Claude is reported | Metric in corpus run | draft |
