# 11 Visual report (HTML + PDF)

Status: draft · Owner: Kahraman · Requirements: F8 (location, screenshot), F10 (PDF), F14 (HTML report), N3, N7

The report shows **where** each problem is: a screenshot of every affected page with numbered marks on the faulty
elements, next to the list of findings. It exists as a self-contained HTML file (view and download) and as a PDF
printed from the same HTML (ADR-7). It builds on the JSON report (`internal/report`, F13).

## Capture (RP-1 … RP-4)

- **RP-1 Separate step after the rules.** The crawler closes each tab before the rules run, so element positions are
  unknown while crawling. After all rules ran, the worker opens every page **that has findings** once more and takes
  one capture per page. Pages without findings are not captured.
- **RP-2 One render per page.** Screenshot and element positions come from the **same** render, so the marks match.
  Viewport 1280 × 900 CSS px, device scale 1. The screenshot covers the full page height, capped at **8 000 px**
  (`truncated` is set). Width is the page's scroll width, capped at 2 × viewport. JPEG, quality 70.
- **RP-3 Positions per finding.** For each finding's selector the browser returns the element's box in document
  coordinates (`getBoundingClientRect` + scroll offset). Each finding gets one `position`:

  | position | Meaning | Shown as |
  | --- | --- | --- |
  | `element` | element found, visible, inside the screenshot | numbered frame on the screenshot + cropped detail |
  | `page` | selector is `html` (rule concerns the whole page, e.g. A6, A4 `no-h1`) | banner "betrifft die ganze Seite" |
  | `hidden` | element found but without area (width and height 0), `display:none`, `visibility:hidden` or `opacity:0` | listed, "Element ist nicht sichtbar" |
  | `outside` | element lies outside the capped screenshot (below it, or left/right of the page) | listed, "außerhalb des Screenshot-Ausschnitts" |
  | `not_found` | selector matches nothing in the new render, matches an element that is not the finding's element (RP-3a), or is invalid | listed, "Position nicht ermittelbar" |
  | *(empty)* | no capture for this page (no browser, limit, error) | listed without marks |

  An element with only one zero side (e.g. an empty `<h2></h2>`, A4 `empty-heading`) is `element` with a frame of
  at least 8 px, so the user still sees where it is. The `outside` test uses that minimum frame, so an empty heading
  at the very top is still `element`.
- **RP-3a Match check.** The second render can differ from the crawl (carousels, banners, A/B tests), so a selector
  may hit a different element. The capture therefore checks the matched element against the finding's snippet
  (its opening tag): the **tag name** must be equal, and every **`id`, `name` and `for`** attribute in the snippet
  must have the same value on the element. Otherwise the finding is `not_found`, never a frame on a wrong element.
  (`src`/`class` are not compared: lazy loaders and scripts change them.) A snippet without an opening tag is not
  checked. Known limit: two siblings with the same tag and none of these attributes cannot be told apart.
- **RP-3b Selector syntax.** Selectors built by our own rules (`domutil.Selector`) write an id as an escaped CSS
  identifier (`#a\.b`, like `CSS.escape`), so ids with `.`, `:`, `[`, a leading digit etc. select the right element.
- **RP-4 Limits and safety.** At most **15 pages** are captured per scan (crawl order). Every request of the capture
  tab goes through the same SSRF check as the crawler (C-SSRF). The screenshots of one scan may take at most
  **24 MiB** together; once that is reached, the remaining pages are not captured (shown without marks, like over the
  page limit). A failed capture never fails the scan; the report is
  then shown without marks for that page. Captures stay in memory with the scan and are deleted with it (ADR-6, N4);
  the PostgreSQL store does not persist them.

## HTML report (RP-5 … RP-9)

- **RP-5 Self-contained file.** One HTML document, German (`lang="de"`), all CSS inline, images as `data:` URIs,
  **no JavaScript, no external requests**. It works offline and can be downloaded and passed on.
- **RP-6 Content.** Header: shop address, date (Vienna time), status, pages scanned, score with the S-3 wording
  ("Anteil bestandener automatischer Prüfungen", never "konform"), counts per state, the disclaimer (N3) at the top
  and at the end. Rule table (name, severity, state, pages affected). Then one section per affected page. When the accessibility area ran, the header also has the A5 line
  `Tastaturprüfung: Stichprobe ({n} Seiten), bis zu {N} Tab-Drücke pro Seite` or
  `Tastaturprüfung: alle Seiten ({n} Seiten), bis zu {N} Tab-Drücke pro Seite`, followed by the probed page URLs.
  A rule result's note (`noteDe`, e.g. A5-7) is shown under the rule name in the rule table.
- **RP-7 Page section.** Left: screenshot with numbered frames (positions in % of the image, so it scales). Right:
  finding cards with number, severity (text, not colour only), rule ID and German name, explanation (`summaryDe`),
  location (URL, selector, snippet), position note (RP-3), and for `element` a cropped detail of the area.
  Findings are numbered 1…n across the whole report. The number badge sits left of its frame, top-aligned with it
  (never above the image). When the frame starts in the left 12 % of the image (screenshot or crop; 12 % leaves room for
  a 3-digit badge down to about 300 px display width) the badge sits inside the frame's top-left corner instead, so it
  is never cut off. All sizes are judged **on screen** at the smallest display width we design for (300 px for the
  image), because the image is shown scaled down while the badge is not: if such a frame is smaller than the badge on
  screen (narrower than 40 or lower than 24 px), the badge sits just below the frame when there is room inside the image,
  else just above it, else inside the corner (better than a cut-off number).
- **RP-8 Linking without script.** A frame links to its card (`#f-<n>`) and the card links back to the frame
  (`#m-<n>`); the target is highlighted with CSS `:target`.
- **RP-9 Accessible report (N7).** Real headings in order, contrast ≥ 4.5:1, every frame has a text label
  ("Fundstelle 3: …"), visible keyboard focus, screenshots have alt text naming the page and the number of marks.
  The report must pass our own rules A1–A7 (self-scan test).

## PDF (RP-10 … RP-11)

- **RP-10 Printed from the HTML (ADR-7).** The PDF is the HTML report printed by headless Chromium (A4, backgrounds
  on, **tagged PDF** for screen readers, document outline). The print tab blocks every network request; the HTML is
  set with `Page.setDocumentContent`, not via a URL. Print CSS: one column, page breaks between page sections,
  marks and numbers stay visible.
- **RP-11 Fallback.** Without a browser (or if printing fails) the existing text PDF (`fpdf`) is served, so the
  download never breaks.

## Fix block (RP-13)

- **RP-13** Every finding card shows the block "So können Sie es beheben (Vorlage)" with the fix text, the code in
  `<pre><code>` (escaped) and the note (F8, D-3). The JSON report has `explanationDe` and `fix`
  (`origin`, `textDe`, `code`, `noteDe`) per finding (additive, `version` stays 1). The fpdf fallback prints
  "Vorschlag: …" and the code line.

## Repeated elements (RP-14, field test 2026-11-28)

- **RP-14** The same element on many pages (header search field, footer links, cookie banner) produced up to 48 identical
  findings per shop. Findings with the same rule, sub-rule, selector and snippet on several pages are shown as **one card**
  "auf N Seiten" with the list of pages (collapsed after 5); its mark is shown on the first page in crawl order only.
  - The summary counts both: "148 Elemente, 193 Fundstellen".
  - JSON and API keep every finding and add `group` (same id for all members) so nothing is lost.
  - Score unchanged: it depends on rule states (S-1), not on finding counts.
  - Acceptance: a test shop with the same unlabelled search field on every page shows one A3 card listing all pages.
  - *Implemented 2026-11-28:* `scan.AssignGroups` (worker, leader = earliest page in crawl order); HTML card with the
    first 5 pages and the rest in `<details>`; text PDF prints the leader with "Gleiches Element auf N Seiten"; JSON
    report and API `group`; the app shows one tile "Gleiches Element auf N Seiten" and the title with both counts.

## Rendering limits (RP-12)

- **RP-12 Cache and concurrency.** A finished scan never changes, so the HTML report and the printed PDF are rendered
  **once per scan** and cached in memory for at most the scan retention (ADR-6), at most 32 scans (oldest evicted).
  The "erstellt am" time in the report is the time of that first render. At most **2 PDFs** are printed at the same
  time; a request that cannot start printing within 20 s gets the text PDF (RP-11) instead of waiting longer or
  starting another browser.

## API

- `GET /api/scans/{id}/report.html` shows the HTML report inline; with `?download=1` it is sent as attachment
  `webshop-check_<host>_<date>.html`. Same 404/409 rules as the PDF/JSON downloads.
- `GET /api/scans/{id}/report.pdf` unchanged URL; content per RP-10/RP-11.
- JSON report (F13): findings gain `position` and `box` (`x, y, width, height` in CSS px of the screenshot), the
  report gains `pages` (`url, width, height, viewportWidth, truncated`). Screenshots themselves are **not** in the
  JSON. The changes only add fields, so `version` stays 1.

## Acceptance

- RP-A1: the capture of a page returns one position per selector; `html` → `page`; a missing selector → `not_found`;
  a `display:none` element → `hidden`; boxes lie inside the image for `element`.
- RP-A2: the HTML report of a scan with findings on two pages has two page sections, one frame per `element`
  finding, numbers 1…n without gaps, a link from every frame to its card and back, and the disclaimer twice.
- RP-A3: the HTML contains no `<script>`, no `http://`/`https://` resource URLs (only text) and no event handler
  attributes; user-controlled text (snippet, selector, URL) is escaped.
- RP-A4: test shops "Radwerk Alpin" and "Seifen": for every planted defect of A1–A4 (`expected.json` → `planted`,
  page + rule; `page` may be a comma list of globs such as `produkt-*.html`, "alle Seiten" = every page) at least one finding of that rule on that page is framed (`element`); planted A6 defects are `page`.
  Other findings may have any position except empty (every page with findings is captured).
- RP-A6: a capture whose selector matches an element with another tag or another `id`/`name`/`for` than the snippet
  returns `not_found`; `domutil.Selector` escapes ids (`a.b` → `#a\.b`, `1x` → `#\31 x`).
- RP-A7: the HTML/PDF of a scan is rendered once for repeated requests; with 2 prints running, a third request gets
  the text PDF after the wait limit.
- RP-A5: the printed PDF starts with `%PDF`, contains the disclaimer text and is tagged; without a browser the
  `fpdf` PDF is returned.
