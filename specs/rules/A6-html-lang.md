# A6 Page language declared

- **Status:** verified (2026-11-05): unit tests A6-1..A6-4 and corpus (3 defect + 3 clean cases, recall 3/3, 0 false alarms) pass. Code: `backend/internal/rules/a6`. Wired to the crawler and API; live-tested. Fix templates implemented and tested (2026-11-21, A6-F; code in `backend/internal/fixes` and the rule).
- **legal-checked:** n/a
- **Area:** accessibility
- **Severity:** notice
- **Basis:** WCAG 2.1 SC 3.1.1 Language of Page (via EN 301 549 clause 9.3.1.1, Directive (EU) 2019/882)
- **applies_when:** every HTML page
- **ai_fallback:** no

This is the **first rule to implement end to end** (M2): it is simple and fully deterministic.

## Input
Rendered DOM of each crawled page.

## Logic
1. Read `lang` attribute of the `<html>` element.
2. Valid if it is a well-formed BCP 47 tag (primary subtag 2–3 letters, e.g. `de`, `de-AT`, `en`).
3. Missing, empty or malformed → violation.

## Result mapping
| Situation | State |
| --- | --- |
| all pages valid | passed |
| at least one page missing/invalid | failed |
| no HTML page reachable | not_assessable |

## Finding
URL, selector `html`, snippet = opening `<html …>` tag.

Helper documents (W7 D9, implemented 2026-11-30): HTML documents opened only inside a lightbox or popup are judged
like pages, because visitors read them. A crawled page counts as a helper document when the crawled pages reference
it only from popup links (`data-lightbox`, `data-fancybox`, `data-featherlight`, `data-lity`, `data-glightbox`,
`data-modal`, `data-toggle="lightbox|modal"`, a `rel`/`class` containing lightbox, fancybox, colorbox, magnific,
glightbox, popup, modal, lity, venobox or prettyPhoto) or as an `<iframe>` source, never from a plain link. Its
finding gets sub-rule `helper-document` and the fix note starts with `Hilfsdokument (in einem Popup geöffnet): Auch
diese Datei braucht ein lang-Attribut.` so the owner can find the file (A6-5).

## Explanation (German)
Die Seite sagt nicht, in welcher Sprache sie geschrieben ist. Screenreader wissen dann nicht, wie sie den Text aussprechen sollen.

## Fix templates
- Text `Setze das Attribut lang im html-Element.`, code `<html lang="{{lang}}">`. `{{lang}}` is guessed from the visible text by a deterministic stopword detector (de, en, fr, it, es, nl; sure = top language ≥ 8 hits and ≥ 2× the second); if unsure, `de` with the note `Sprache bitte anpassen.`

## Acceptance
- A6-1: `<html lang="de">` passes.
- A6-2: `<html>` without lang fails with selector `html`.
- A6-3: `lang=""` and `lang="deutsch"` fail.
- A6-4: `lang="de-AT"` passes.
- A6-5 (W7 D9): a page linked only with `data-lightbox` (or only as an iframe) and without `lang` fails with sub-rule
  `helper-document` and the helper note; the same page also linked plainly gets the plain finding (`TestHelperDocument`).
- A6-F: every finding carries a fix (origin `template`, non-empty German text); page values in the code are HTML-escaped.
- Corpus cases: `testcorpus/cases/a6-has-lang`, `a6-missing-lang` (more to add).

