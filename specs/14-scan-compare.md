# 14 Scan comparison and regression detection (extension 2)

Status: draft (2026-12-17) · from the project outline, section 13 "Scanvergleich und Regressionserkennung" ·
makes F9 a Must (in the scope below) · builds on F13 (JSON report) · used by E1-4 (`13-fix-apply.md`) · IDs `E2-*`

Goal: a traceable comparison between a **reference report** (a downloaded JSON) and a **follow-up scan**, in the app
and on the command line, usable on its own as well as for E1. Tests carry the same IDs (`// Spec: E2-3c`).
No accounts and no stored scan history (ADR-1, ADR-6): the user brings the reference.

## Report format version 2 (prerequisite for E2-2)

The JSON report (`format: "webshop-check-report"`) goes from `version: 1` to `version: 2`. Additive: every v1 field stays.

| Field | Content |
| --- | --- |
| `scan.settings` | everything that changes what is checked: `areas`, `maxPages`, `viewport` (`1280x900`), `locale`, `keyboardAllPages`, `keyboardMaxPresses`, `crawlParallel` is **not** included (does not change results) |
| `ruleset` | `{ "version": "<n>", "rules": { "A1": "<rule version>", … }, "axe": "4.10.2", "lexicon": {"de": n, "en": n, "aibots": n} }` |
| `pages[]` (all visited, not only captured) | `url`, `requestedUrl`, `pageKey` (normalised, E2-3b), `status` (`loaded`, `http_error`, `timeout`, `skipped_limit`, `skipped_duplicate`, `blocked`) |
| `checks[]` | one entry per page × rule × browser state: `pageKey`, `rule`, `state` (today always `initial`; R3/R4 add `no_action`, `rejected`, `accepted`, C-4), `status` (`done`, `not_applicable`, `not_run`, `timeout`, `error`, `not_implemented`) |
| `findings[].identity` | element features for matching (E2-3a): `tag`, `id`, `name`, `for`, `type`, `src`/`href` path, `accessibleName` (first 80 chars), `textHash` (SHA-256 of normalised visible text, first 16 hex), `landmark` (nearest landmark role + its label), `state` |

- **Rule versions.** Each rule package declares `Version` (integer, starts at 1). It is bumped whenever detection or
  thresholds change in a way that can change results; the bump goes in the same commit as the change and the rule spec's
  status line names it. `ruleset.version` is the build's list hash.
- **E2-0** Reports written before v2 stay readable (E2-1c).

## Import the reference report (E2-1)

- **E2-1a** The result page and the start page offer „Mit früherem Bericht vergleichen": upload a JSON report (max 20 MiB).
  Two ways: compare it with a **finished scan in memory** (the new scan), or **start a new scan** of the same shop with
  the reference's settings and compare when it ends.
- **E2-1b** Checked on import: valid JSON; `format` = `webshop-check-report`; `version` ∈ {1, 2}; host of `scan.startUrl`
  equals the new scan's host (eTLD+1 plus subdomain, after the C-6 redirect rule) unless a URL mapping (E2-3c) says
  otherwise. Each failure → `422` with a German reason, e.g. „Der Bericht gehört zu einem anderen Shop (teehaus.… statt
  radwerk.…)."
- **E2-1c** A v1 report has no `checks`, `settings` or `ruleset`: every area is `not_comparable` with reason „Bericht ohne
  Angaben zur Prüfungsabdeckung (Format 1)". Findings are still listed side by side.
- **E2-1d** The imported report is data only: nothing in it is executed, fetched or written to any shop (no E1 write
  can be triggered from it). Strings are escaped like scan data.
- **E2-1e** The import lives in memory with the comparison and the same 1-hour retention as scans (ADR-6). A reference
  whose public result link has expired works the same way (the file is the source).

## Comparability and coverage (E2-2)

- **E2-2a Units.** The comparison unit is a **check**: page × rule × browser state. A unit is comparable only if both
  reports have it with status `done` or `not_applicable`, the rule versions match, and `scan.settings` match on the
  fields that affect that rule (`areas` for all; `keyboard*` for A5; `viewport` for A1/A3/A5/A7; `locale` for R*).
- **E2-2b Documented compatibility.** `backend/internal/compare/compat.go` may list rule-version pairs that compare
  safely (e.g. a pure text change); each entry names the commit and the reason. Nothing else is assumed compatible.
- **E2-2c Scope changes** are shown separately and never become fixed/new: pages only in the reference („nicht erneut
  geprüft"), pages only in the new scan („neu geprüft"), checks not run, timed out, errored, or not implemented.
- **E2-2d** Missing metadata never counts as a passed check (E2-1c).
- **E2-2e** The report lists comparable and not comparable areas separately, each not comparable unit with its reason.

Acceptance E2-2: a finding on a page that the new scan did not reach is `not_comparable`, not `fixed`; the same finding
on a page that the reference did not check is not `new`; a bumped A1 version makes all A1 units `not_comparable` unless
listed in `compat.go`.

## Stable matching and classification (E2-3)

- **E2-3a Matching key.** Within one comparable unit (rule + page key + state), findings are paired by `identity`:
  1. Page-level findings (no element: A6, R1, R2, R5, I1, A4 outline findings) pair by rule + page + `sub`.
  2. Element findings: candidates are pairs with equal `tag` and at least one equal **strong** feature (`id`, `name`+`type`,
     `for`, `src`/`href` path, `accessibleName`); among them, a score counts equal features (`landmark`, `textHash`, `type`).
     A pair is made only if it is the **unique best** for both sides.
  3. The CSS selector and the sibling position are **not** used (a wrapper `div` or a moved sibling must not create a
     false new/fixed pair).
- **E2-3b Page key.** Scheme and host lower-case, default port dropped, fragment dropped, trailing slash dropped, query
  reduced to the C-7c allowlist and sorted; `/index.html` = `/`.
- **E2-3c Configured mappings** (file `compare.json` or UI fields): URL renames (`"/produkte/minze" → "/tee/minze"`), host
  mapping (staging → live), and explicit element pairings by `id`. They are part of the comparison output.
- **E2-3d Ambiguity.** Two or more equally good candidates → none is paired; all of them are `not_comparable` with reason
  „Zuordnung nicht eindeutig (n gleichartige Elemente)". Never guessed.
- **E2-3e States** (outline 13.1):

  | State | Meaning |
  | --- | --- |
  | `new` | finding in the new scan, none paired in the reference, and its unit was checked and comparable in both |
  | `unchanged` | paired; same `summaryDe` facts (rule-defined comparison fields, e.g. A1 ratio rounded to 0.1) and same severity |
  | `changed` | paired; facts or severity differ. `worsened: true` when severity rises (notice < warning < critical) or the rule marks the fact as worse (A1 lower ratio) |
  | `fixed` | reference finding not paired, and its unit was checked again **completely** and comparably |
  | `not_comparable` | no comparable unit, ambiguous match, or missing metadata; the concrete reason is given |

- **E2-3f Determinism.** Inputs are sorted by (rule, page key, state, identity) before matching; same inputs → same
  output byte for byte (except `generatedAt`).

## Show and export the comparison (E2-4)

- **E2-4a** App page `/vergleich/:id`: counts per state at the top; a list filterable by state and by rule; each paired
  finding shows before/after location (URL + selector), severity and evidence (snippet, crop if still in memory).
- **E2-4b Score.** Both scores and the difference, always next to the coverage difference (pages, checks). Wording never
  says „verbessert" from the score alone: „Punktzahl 64 → 78; 3 Seiten wurden diesmal nicht geprüft."
- **E2-4c Export** as HTML (self-contained, no script, works offline, like RP-5) and JSON
  (`format: "webshop-check-comparison"`, `version: 1`) with all states, reasons and the configured mappings.
- **E2-4d** The comparison HTML passes A1–A7 (same gate as RP-A2).

## Command line and CI (E2-5)

- **E2-5a** `backend/cmd/compare`, documented in `docs/compare-cli.md`:

  ```
  compare -ref old.json -cur new.json [flags]          # two reports
  compare -ref old.json -scan [URL] [flags]            # new scan with the reference's settings (URL default: reference start URL)
    -fail-on warning|critical|notice   (default warning)
    -config compare.json               (E2-3c mappings, scope)
    -scope all|pages=…|rules=…         (default all; written into the output)
    -json out.json  -html out.html     (default: human-readable text on stdout)
    -allow-loopback                    (only for local test shops, as C-SSRF-DEV)
  ```

- **E2-5b** The CLI calls the same package (`internal/compare`) as the API; the app does no matching itself.
- **E2-5c Exit codes** (outline 13.2): `0` scope fully comparable and no `new`/`worsened` finding at or above the
  threshold; `1` scope fully comparable and at least one such finding; `2` invalid input, technical error, incomplete
  scan or any `not_comparable` unit in scope. `2` wins over `1`; regressions are still printed.
- **E2-5d** A unit can leave the scope only through `-scope`/`-config`, and the output lists what was left out. Nothing
  is dropped silently to get exit code 0.
- **E2-5e CI example** (`.github/workflows/compare-example.yml`, also documented): serve the test shops, scan Werkstatt
  seed against its committed reference → exit 0; apply a planted regression patch (`testshops/werkstatt-regression.patch`,
  a new A1 failure in another file) → exit 1; run with a forced timeout → exit 2.

## Reproducible comparison tests (E2-6)

- **E2-6a** Corpus `testcorpus/compare/<case>/` with `ref.json`, `cur.json`, optional `compare.json`, and
  `expected.json` (pairs, states, reasons, exit code). Expected results are written **before** the matching code.
- **E2-6b** At least 12 cases:

  | # | Case | Expected |
  | --- | --- | --- |
  | 1 | identical scans | all `unchanged`, exit 0 |
  | 2 | one finding fixed | 1 `fixed`, exit 0 |
  | 3 | one new finding (warning) | 1 `new`, exit 1 |
  | 4 | severity raised | `changed` + `worsened`, exit 1 |
  | 5 | A1 ratio changed, same severity | `changed`, not worsened if higher ratio, exit 0 |
  | 6 | extra wrapper `div` around a labelled element | `unchanged` |
  | 7 | sibling moved | `unchanged` |
  | 8 | configured URL rename | `unchanged` through the mapping |
  | 9 | two identical buttons, one fixed | both `not_comparable` (ambiguous), exit 2 |
  | 10 | page missing in the new scan | its findings `not_comparable`, exit 2 |
  | 11 | page timed out in the new scan | `not_comparable`, never `fixed`, exit 2 |
  | 12 | A1 rule version bumped | A1 units `not_comparable`, exit 2 |
  | 13 | new page with a finding | scope change, not `new` |
  | 14 | v1 reference | all `not_comparable` (E2-1c), exit 2 |

  At least three cases use page structures from outside the four test shops (taken from `testcorpus/cases` or written
  by hand; no real shop names, T-4).
- **E2-6c** The corpus test runs every case twice and compares outputs (E2-3f); it asserts that no case counts missing
  coverage as `fixed`. Part of the CI (`09-testing.md`).

## API (to be added to `08-api.yaml` with the implementation)

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/comparisons` | multipart: `reference` (JSON file) + `scanId`, or + `startScan: true`; optional `config` → comparison ID |
| `GET` | `/api/comparisons/{id}` | status, counts, list (filter `state`, `rule`) |
| `GET` | `/api/comparisons/{id}/report.html` / `.json` | export (E2-4c) |

Same rate limits as scans for `startScan`; uploads count against a separate limit (30 per hour per hashed IP).

## Implementation state

Nothing implemented. Reused: `internal/fieldtest/compare.go` (matching by rule + URL + selector) is **not** sufficient
(E2-3a forbids selector-only matching) but its page-URL normalisation and test layout can be a starting point.
