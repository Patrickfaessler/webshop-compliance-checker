# A7 Link and button names

- **Status:** proposed (W7 D7, 2026-11-30), not reviewed · **legal-checked:** n/a · **Area:** accessibility · **Severity:** warning
- **Basis:** WCAG 2.1 SC 2.4.4 (Link Purpose, In Context), 4.1.2 (Name, Role, Value) (EN 301 549 clause 9.2.4.4, 9.4.1.2)
- **applies_when:** page has a link (`a[href]`, `role=link`) or a button (`button`, `role=button`, `input[type=button|submit|reset]`)
- **ai_fallback:** no

> Proposal from field test 1: icon-only links (inline SVG or icon font without `aria-label`/`<title>`: social media,
> partner logos, cart icon) have no name for screen readers, and A2 does not catch them because there is no image
> with `alt`. Not in effect until the team agrees (then status `reviewed`, weight in `04-scoring.md`).

## Input
Rendered pages (C-8 mark), axe-core results.

## Logic
1. axe-core `link-name` and `button-name` on rendered elements (nodes with the C-8 mark are dropped).
2. A2's `empty-alt-only-content` (link or button whose only content is an `<img alt="">`) moves here as sub-rule
   `empty-alt-only-content`, so one rule owns "control without a name"; A2 keeps judging images only.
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
- Link or button with an inline SVG: code `aria-label="{{label}}"`, label default `Ziel des Links` / `Funktion der
  Schaltfläche`; for known social networks (host of `href`) the network name, e.g. `Instagram`.
- Icon font: same `aria-label`; note `Das Symbol selbst mit aria-hidden="true" ausblenden.`
- `empty-alt-only-content`: as in A2 today (alt text describing the target).

## Acceptance (sub-requirements)
- A7-1: `<a href="https://social.example/shop"><svg>…</svg></a>` fails (`link-name`); with `aria-label="Instagram"` passes.
- A7-2: `<button><i class="icon-cart"></i></button>` fails (`button-name`); with visible text passes.
- A7-3: an `<svg>` with `<title>` inside the link passes.
- A7-4: links hidden by the C-8 mark are not judged.
- Corpus: ≥ 3 planted defects, ≥ 3 clean counter-examples; A2 corpus cases `a2-empty-alt-only-*` move to A7.
