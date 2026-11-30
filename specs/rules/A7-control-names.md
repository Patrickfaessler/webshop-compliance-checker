# A7 Link and button names

- **Status:** implemented (2026-11-30): unit tests, corpus 4 defect + 5 clean (all as expected), test shops (Radwerk planted defect found, Teehaus/Seifen pass). Code: `backend/internal/rules/a7`; axe rules `link-name`, `button-name` in `crawler.axeRules`. Not yet `verified` (needs a field-test check) · **legal-checked:** n/a · **Area:** accessibility · **Severity:** warning
- **Basis:** WCAG 2.1 SC 2.4.4 (Link Purpose, In Context), 4.1.2 (Name, Role, Value) (EN 301 549 clause 9.2.4.4, 9.4.1.2)
- **applies_when:** page has a link (`a[href]`, `role=link`) or a button (`button`, `role=button`, `input[type=button|submit|reset]`)
- **ai_fallback:** no

Field test 1: icon-only links (inline SVG or icon font without `aria-label`/`<title>`: social media, partner logos,
cart icon) have no name for screen readers, and A2 does not catch them because there is no image with `alt`.

## Input
Rendered pages (C-8 mark), axe-core results.

## Logic
1. axe-core `link-name` and `button-name` on rendered elements (nodes with the C-8 mark are dropped).
2. A2's `empty-alt-only-content` (link or button whose only content is an `<img alt="">`) moved here as sub-rule
   `empty-alt-only-content`, so one rule owns "control without a name"; A2 keeps judging images only. Own DOM check:
   a rendered link (`a[href]`, `role=link`) or button (`button`, `role=button`) that contains an image with empty alt
   and has no accessible name (simplified: `aria-labelledby`, `aria-label`, rendered text, non-empty `alt` of another
   image, `svg <title>`, `aria-label` of a descendant, `title`); the finding is the first such image. A control that
   also holds an image without any `alt` is left to A2 (`image-alt`). When axe flags the same control with
   `link-name`/`button-name` (same opening tag on the same page), only the `empty-alt-only-content` finding is kept:
   its fix (alt text on the image) is the better one.
3. axe `incomplete` → `not_assessable` for that node, never a violation.

## Result mapping
| Situation | State |
| --- | --- |
| no violations | passed |
| ≥ 1 violation | failed |
| only incomplete results | not_assessable (note `Einige Links ließen sich nicht automatisch prüfen – bitte selbst prüfen.`) |
| no links or buttons | not_applicable |

## Finding
URL, selector, snippet (opening tag), sub-rule (`link-name`, `button-name`, `empty-alt-only-content`).

## Explanation (German, plain language)
`Links und Schaltflächen brauchen einen Namen, den Screenreader vorlesen. Ein Symbol allein (z. B. ein Logo oder ein
Pfeil) reicht nicht.`

## Fix templates
- `link-name`, `button-name`: text `Gib dem Element einen Namen, den Screenreader vorlesen.`, code
  `aria-label="{{label}}"` (adjustable, FX-2), label default `Ziel des Links` / `Funktion der Schaltfläche`; for known
  social networks (host of `href`: Instagram, Facebook, X, YouTube, TikTok, Pinterest, LinkedIn, XING, WhatsApp,
  Threads, Vimeo, Telegram) the network name, e.g. `Instagram`. Note `Beschriftung bitte anpassen.`
- Icon font (an `<i>` or icon-class `<span>` and no inline SVG): same, note adds `Das Symbol selbst mit
  aria-hidden="true" ausblenden.`
- `empty-alt-only-content`: text `Das Bild ist der einzige Inhalt des Links. Beschreibe im Alternativtext, wohin der
  Link führt.` (button: `… der Schaltfläche. Beschreibe im Alternativtext, was sie tut.`), code `alt="{{alt}}"` with
  the product name if found (A2's rule), else `Ziel des Links` / `Funktion der Schaltfläche`, note `Beschreibung bitte
  anpassen.`

## Acceptance (sub-requirements)
- A7-1: `<a href="https://social.example/shop"><svg>…</svg></a>` fails (`link-name`); with `aria-label="Instagram"` passes.
- A7-2: `<button><i class="icon-cart"></i></button>` fails (`button-name`); with visible text passes.
- A7-3: an `<svg>` with `<title>` inside the link passes.
- A7-4: links hidden by the C-8 mark are not judged.
- A7-5 (from A2-4): `<a href="/x"><img alt=""></a>` and `<button><img alt=""></button>` fail with
  `empty-alt-only-content`; `<a href="/x"><img alt=""> Text</a>` and the same link with `aria-label` pass.
- A7-F: every finding carries a fix (origin `template`, non-empty German text).
- Corpus: `a7-social-svg-link`, `a7-icon-font-button`, `a7-arrow-link`, `a7-empty-alt-only-link`,
  `a7-empty-alt-only-button` (defects); `a7-social-svg-labelled`, `a7-icon-button-with-text`, `a7-svg-title-link`,
  `a7-hidden-icon-link`, `a2-empty-alt-with-text` (clean).
