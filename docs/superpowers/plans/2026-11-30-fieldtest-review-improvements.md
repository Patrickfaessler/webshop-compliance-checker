# Field test 1: results of the manual review and improvement plan

Date 2026-11-30. Source: blind manual review (T-4c) of 15 real shops with a complete scan (field test run 2026-11-28).
Shop names and per-shop evidence stay in the git-ignored `fieldtest/out/manual/SUMMARY.md`; this file is anonymised
(shops are named by system only).

## 1. What was done

- 15 shops (WooCommerce, Shopify, Shopware 5/6, Magento/Hyvä, Salesforce, PrestaShop, JTL, Gambio, OXID, custom),
  languages de, de-AT, fr, en. One further shop blocked the reviewer (403) and was not worked around.
- Per shop, **phase 1 blind**: own verdict per rule before opening any checker output. Tools: headless Chromium with
  own scripts (DOM checks, own WCAG contrast calculation, Tab walk up to 300 presses with focus-style diff, focus
  screenshots, legal texts grepped per language). No axe-core, no project code.
- **Phase 2**: rule states compared, up to 10 findings per rule opened and marked `tp`/`fp`, missed defects noted,
  each disagreement given a cause (`checker-bug`, `spec-gap`, `crawl`, `reviewer-miss`, `reviewer-unsure`).

## 2. Results

| Rule | State agreement | False alarms (fp / sampled) | Shops with missed defects | Verdict |
| --- | --- | --- | --- | --- |
| A1 contrast | 13/15 | 5 / 33 (15 %) | 3 | reliable; timing problem with consent banners |
| A2 alt text | 9/15 | 4 / 27 (15 %) | 5 | misses `alt=""` as only link content |
| A3 form labels | 8/15 | 0 / 37 (0 %) | 3 | most precise rule; disagreements were reviewer misses |
| A4 headings | 14/15 | 22 / 46 (48 %) | 5 | right state, but half the findings are about content that is never shown |
| A5 keyboard | 8/15 | 26 / 60 (43 %) | 4 | `unreachable`/`keyboard-trap` noisy; `not-focusable` very valuable |
| A6 language | 14/15 | 0 / 1 | 0 | fine (helper documents only) |
| R1 legal notice | 12/15 | – | 2 | fine in de/en; fr/nl/it not assessable |
| R2 privacy | 11/15 | – | 2 | presence check too weak for "retention" |
| R5 terms/withdrawal | 13/15 | – | 0 | fine |
| I1 AI/bot preferences | 15/15 | – | 0 | fine |

Main observations:

1. **The checker beats the manual review where scripts cannot look:** non-focusable click targets (`div`/`span`
   with click listeners), forms on side pages, collapsed filter boxes. In 3 shops `not-focusable` found **cookie
   banner buttons that a keyboard user cannot operate at all**, which a click-away review never sees.
2. **Most false alarms come from four root causes**, not from the rules themselves:
   content that is in the HTML but never rendered (A3/A4/A2), the keyboard probe ending its loop too early (A5),
   consent layers (A1/A5), and timing (late-rendered elements, banner fade-in).
3. **Legal rules work for de/en**; non-German shops get `not_assessable` (known spec gap), and one shop's legal
   pages were not loaded at all (crawl, cause still unknown).

## 3. Root causes and planned fixes

Priority: **P1** = many false alarms with a clear cause, **P2** = fewer findings or cause still to be confirmed,
**P3** = needs a spec decision first. Each item gets an anonymised `testcorpus/` case (T-4e) written **before** the
fix (red first), numbers refer to the case list in section 5.

### W1 (P1) Rendered visibility for the static rules A2, A3, A4

Problem: A2/A3/A4 judge the captured HTML with `domutil.Hidden`, which knows only markup (`hidden`, `aria-hidden`,
inline `display:none`). False alarms seen:
- `<template>` content parsed as page content (174 empty headings on one shop, a search field in another),
- headings in a closed `<dialog>` or closed Bootstrap modal,
- headings hidden by CSS class (Tailwind `class="hidden"`),
- `<img>` fallback inside `<video>`.

Fix:
- Crawler (`internal/crawler`): before capturing the HTML, mark every element that is not rendered in the live DOM
  (`display:none`, `visibility:hidden`, 0×0 box with no visible descendants, closed `<dialog>`, `inert`) with
  `data-wcc-hidden="1"`. One pass in the page, cheap.
- `domutil.Hidden`: honour the marker; as a fallback without a browser also treat `template`, `dialog:not([open])`
  and `video`/`audio`/`object` fallback content as hidden.
- Spec: A2/A3/A4 Logic gets one sentence "elements not rendered on the captured page are not judged"
  (`specs/rules/A2…A4`).

Corpus: 7, 8, 11. Acceptance: those cases green; existing corpus unchanged.

### W2 (P1) A5 probe: when is the Tab loop really complete?

Problem (`crawler/keyboard.go`): `st.Left` (focus on `body`) sets `rep.Completed = true` and ends the loop. When a
consent box without `aria-modal` steals focus, or the focused element is removed (rotating slider), focus lands
on `body` in the middle of the page; everything after it is then reported `unreachable`. In 4 shops every sampled
`unreachable` finding was reachable by Tab.

Fix:
- `Left` counts as completed only when the last focused element is the last candidate in tab order (or focus
  wraps to the first). Otherwise press Tab again (focus continues from `body`); after 2 unexpected `Left` events
  stop and mark the loop **not completed** (then no `unreachable` findings, per Logic).
- `unreached()`: re-filter candidates at the end (`isConnected`, not hidden, `tabindex != -1` **now**), so slides
  that a carousel hid during the walk are dropped.
- A candidate counts as reached when a focusable descendant was focused (`li[role=menuitem]` wrapper around `<a>`).
- Modal detection (Logic 6): search `[aria-modal="true"]` and `dialog:modal` also inside **open shadow roots**
  (two shops use a consent tool that renders there; currently reported as `keyboard-trap`).
- `not-focusable`: confirm the probe viewport; two hidden mobile-menu triggers were reported although `hidden()`
  should filter them. Check whether the probe runs at a different width than the capture.

Corpus: 1, 2, 12, 15, 16, 21. Acceptance: A5 fp rate on the replay (section 4) below 15 %.

### W3 (P1) A2 Logic step 2 is not implemented

Problem: `alt=""` is accepted everywhere (axe `image-alt`). Spec A2 step 2 says it is valid only for decorative
images or inside a link/button that already has text. Three shops have links/buttons whose only content is an
`<img alt="">` (logo link, teasers, slider buttons): no accessible name, checker says `passed`.

Fix: in `rules/a2`, after the axe results, walk links/buttons (rendered, see W1) whose accessible name is empty and
whose only content is images with `alt=""` → finding sub `empty-alt-only-content`, fix template "describe the link
target in the alt text".

Corpus: 14. Acceptance: case green; no new findings on the test shops.

### W4 (P2) A1 timing and consent layers

Problems:
- Consent buttons measured during the banner fade-in: 97 false findings on one shop (4.56:1 measured statically).
- A consent backdrop over the page made axe return every contrast check as `incomplete` → silent
  `not_assessable` on all 50 pages of one shop.

Fix: before axe, wait until `document.getAnimations()` of fixed/sticky layers have finished (max 1 s, part of the
C-1 settle budget). If a full-viewport layer covers the content, try the consent reject/close path we already use
for screenshots; if that fails, `not_assessable` **with** a German note "Ein Overlay verdeckt die Seite".

Corpus: 6, 17.

### W5 (P2) Late-rendered content (A4 `no-h1`)

Problem: 47 `no-h1` findings on product pages of a Hyvä/Alpine shop that do have a visible h1. Likely captured
before the h1 was rendered.

Fix: first check whether the C-1a settle fix (open PR #12) already solves it by re-scanning that shop. If not:
re-read headings once after a short delay when a page has no h1 but the title/`og:title` suggests one.

Corpus: 20.

### W6 (P2) Legal rules R1, R2, R5

- **Legal pages not loaded:** one shop's plain footer links to Impressum/Datenschutz/AGB were "verlinkt, aber nicht
  geladen" although C-2 crawls legal links first. Read `run.log` on the server for those URLs before changing
  code (blocked? timeout? budget?). Corpus 18 once the cause is known.
- **`legal.Embedded`** counts any iframe in the content, including 0-px tracking sandboxes (Shopify web pixels) →
  wrong note "Text ist eingebettet". Ignore iframes that are hidden (W1 marker), 0×0, or `sandbox` pixels. Corpus 9.
- **R2 retention marker:** "Löschung" in the list of rights counts as "Speicherdauer". Require a period phrase near it
  ("gelöscht, sobald", "Jahre", "Monate", "Aufbewahrungsfrist"). Corpus 4.
- **Crawl sample:** cart and first checkout step were often not among the 50 pages (missed A3/A4/A1 defects on 3
  shops). Add cart/checkout to the priority links next to legal links (C-2), within the existing budget.

### W7 (P3) Spec decisions needed (no code before a decision)

| Gap | Seen in | Options |
| --- | --- | --- |
| R1/R2/R5 only de/en | fr shops (one fails R1: contact form only, no e-mail) | add fr/it/nl lexicons vs. AI fallback (ADR-3) |
| Overlay closed by Escape called a trap | search layer | probe tries Escape before calling a trap (WCAG 2.1.2 "standard exit") |
| Focus change too weak to see | border colour change only | minimum contrast for the focus indicator (WCAG 2.4.11/2.4.13) |
| Icon-only links without name | inline SVG social links, icon fonts | A2 sub-rule vs. new link-name rule |
| Logotype exemption in A1 | brand name as banner text | note only, cannot be detected reliably |
| Helper documents (lightbox popups) without `lang` | one shop | judge or skip documents only opened in lightboxes |
| Non-EU shop | one US shop in the list | note "Shop richtet sich nicht erkennbar an die EU" (ADR-2) |

## 4. How we measure that it worked

- **Replay instead of a new manual review:** the 15 reviewed `*.review.json` files are a baseline. A small script in
  `cmd/fieldtest` (`-compare <old-out-dir>`) matches findings of a new run by page URL + selector: every `fp`
  finding must disappear, every `tp` finding must stay, missed defects are listed. Output: aggregates only, no shop
  names (as `-metrics`).
- Targets after W1–W4: A4 fp below 15 %, A5 fp below 15 %, A2 agreement ≥ 12/15, no silent `not_assessable`.
- Then re-run the 11 incomplete shops with the current binary (C-7 fixes) and review them with the same prompt
  (`fieldtest/MANUAL-CHECK-PROMPT.md`), replacing the non-EU shop in the list first.
- Lesson for the manual method: Tab through the consent banner **before** closing it; the click-away hid three real
  keyboard defects.

## 5. Corpus cases to write (T-4e, anonymised, invented names)

1. Consent box without `aria-modal` that pulls focus into itself → no `unreachable` for footer links.
2. Click target in a `display:none` parent → no `not-focusable`.
4. German privacy policy with "Recht auf … Löschung" but no storage period → retention missing.
6. Low-contrast breadcrumb under a full-viewport consent backdrop → `failed` or `not_assessable` with note.
7. `<h2 class="hidden">` (CSS `display:none`) and a closed `<dialog>` with an `h3` → A4 `passed`.
8. `<video><img src="thumb.jpg"></video>` → A2 `passed`.
9. AGB with withdrawal text and a hidden tracking iframe → R5 `passed`, no "eingebettet" note.
11. `<template>` with an empty `h5` and a placeholder-only input → no A3/A4 findings.
12. `li[role=menuitem]` around a focusable link → no `unreachable`.
14. `<a href="/x"><img alt=""></a>` and `<button><img alt=""></button>` → A2 `failed`.
15. Consent dialog with `aria-modal` inside an open shadow root → no `keyboard-trap`.
16. Header with 10 links and a consent layer that takes focus → no `unreachable` after reject.
17. Banner fading in (opacity 0→1, 400 ms), buttons 4.56:1 → no A1 finding.
18. 60 category links before the footer legal links → R1/R2/R5 assessed within 50 pages.
20. h1 inserted 800 ms after load → no `no-h1`.
21. Carousel with off-screen slides `aria-hidden="true" tabindex="-1"` → no `unreachable`.

Cases 3, 5, 10, 13, 19 wait for the W7 decisions.

## 6. Order of work (PRs)

| PR | Content | Depends on |
| --- | --- | --- |
| 1 | Corpus cases 1–21 that do not need a decision (red), replay script `-compare` | – |
| 2 | W1 rendered-visibility marker + `domutil.Hidden` | 1 |
| 3 | W2 A5 loop completion, shadow-DOM modals, menuitem, re-filter | 1 |
| 4 | W3 A2 step 2 | 2 |
| 5 | W4 A1 animation wait + overlay note | 1 |
| 6 | W6 legal: embedded iframes, retention marker, cart/checkout priority; legal-load cause after reading the log | 1 |
| 7 | W5 late h1 (only if PR #12 does not fix it) | #12 |
| – | W7 decisions in `specs/open-questions.md`, then their own PRs | team |

After PRs 2–5: replay against the baseline, then re-run the incomplete shops.
