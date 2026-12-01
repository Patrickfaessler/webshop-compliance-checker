# A1 Text contrast

- **Status:** verified (2026-11-05): corpus 3 defect + 3 clean, recall 3/3, 0 false alarms with axe-core 4.10.2 in Edge. Code: `backend/internal/rules/a1`. Fix templates implemented and tested (2026-11-21, A1-F; code in `backend/internal/fixes` and the rule). ·  **legal-checked:** n/a · **Area:** accessibility · **Severity:** warning
- **Basis:** WCAG 2.1 SC 1.4.3 (EN 301 549 clause 9.1.4.3)
- **applies_when:** page contains visible text
- **ai_fallback:** no

## Input
Rendered DOM with computed styles.

## Logic
1. Run axe-core rule `color-contrast` (version pinned in repo).
2. Violation if ratio < 4.5:1 (normal text) or < 3:1 (large text: ≥ 24 px, or ≥ 18.66 px bold).
3. axe "incomplete" results (background image, overlap) → element-level `not_assessable`, not a violation.
4. The crawler waits for running finite CSS/Web animations to end (max 1.5 s) before axe runs, so a fading-in cookie
   banner is measured at full opacity (C-8a, fieldtest-1 W4).
5. `not_assessable` while axe ran always carries a German note (never silent, fieldtest-1 W4), by priority:
   a cookie/consent layer covered the page (`Page.Overlay`) → overlay note; an incomplete node with axe `messageKey`
   `pseudoContent` (an ancestor's `::before`/`::after` draws a background; axe then gives up on every text above it)
   → pseudo-element note; otherwise a generic "bitte selbst prüfen" note. Without any axe result the crawl note explains
   it and A1 adds none.
6. Pseudo-element backgrounds (A1-6, W7 D4, implemented 2026-11-30, `crawler.pseudoRecheckJS`). For each `color-contrast` node
   that axe reports `incomplete` with `messageKey` `pseudoContent`, the crawler computes the boxes of the
   `::before`/`::after` pseudo-elements of the node's ancestors from their computed styles (`position`, insets,
   `width`/`height`; only `transform: none`). When no such box with a non-transparent background intersects the node's
   text box, axe re-runs `color-contrast` for exactly those nodes with the check option `ignorePseudo: true`; its
   result replaces the incomplete one. Otherwise the node stays incomplete. Never `ignorePseudo` for the whole page
   (buttons that draw their background with `::before` would become false alarms). The node's own pseudo-elements
   count like its ancestors'. Pseudo-elements without a visible background (transparent colour, no image) or with
   `content: none` are ignored. A box that cannot be computed (in-flow pseudo-element, `%`/`auto` sizes without both
   insets, a transform) counts as overlapping, so the node stays incomplete.

## Result mapping
| Situation | State |
| --- | --- |
| no violations | passed |
| ≥ 1 violation | failed |
| only incomplete results | not_assessable |
| no text | not_applicable |

## Finding
URL, selector, snippet, measured ratio, foreground/background colours.

## Explanation (German)
Text und Hintergrund sind zu ähnlich in der Farbe. Menschen mit Sehschwäche können den Text schlecht lesen. Logos und Markennamen sind von der Regel ausgenommen.

(The last sentence: W7 D9, implemented 2026-11-30, `TestExplanationLogotypes`. WCAG 1.4.3 exempts logotypes; they are not detected.)

## Fix templates
- Default: text `Ändere die Textfarbe von {{fg}} auf {{suggestedFg}} (Kontrast {{ratio}}:1).`, code `color: {{suggestedFg}};`. `suggestedFg` is the nearest colour (same hue and saturation, lightness changed) reaching the required ratio (`expectedContrastRatio`, default 4.5:1), computed algorithmically; `ratio` is the suggestion's own ratio with a German decimal comma and one decimal (e.g. `4,6`).
- Background unknown (no opaque `bgColor`, e.g. image or gradient): text `Wähle eine Textfarbe mit ausreichend Kontrast zum Hintergrund.`, note `Hintergrund nicht eindeutig (z. B. Bild) – Kontrast bitte selbst prüfen.`, no code.

## Acceptance
- A1-1: #777 on white fails (ratio ≈ 4.48), #767676 passes.
- A1-2: large text threshold 3:1 applies.
- A1-3: suggested colour always reaches the required ratio (property test).
- A1-F: every finding carries a fix (origin `template`, non-empty German text); page values in the code are HTML-escaped.
- A1-6 (W7 D4): corpus `a1-pseudo-wrapper` is `failed` (grey breadcrumb 2.18:1 below a decorative `::before` bar on
  the page wrapper); `a1-pseudo-button` (white text on a button's own `::before` background) stays `not_assessable`
  with the pseudo-element note, never `failed` (crawler test `TestPseudoOverlap`).
