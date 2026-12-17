# 12 From finding to fix: before/after and adjustable suggestions

Status: FX-1/FX-2/FX-3 partly implemented (2026-11-28, see "Implementation state") · builds on F8, D-3, RP-13 · IDs `FX-*`

Today a finding shows **what** is wrong and one fixed template text (`rules.Fix{TextDe, Code, NoteDe}`). The next step is
to help the owner **actually fix it**: show the change before and after, and let them adjust the suggestion to their shop
before copying it.

## Before/after (FX-1)

- **FX-1a** Every finding with a fix shows "Vorher" and "Nachher" side by side (stacked on narrow screens).
- **FX-1b Code.** "Vorher" = the snippet from the page; "Nachher" = the snippet with the fix applied. The changed parts
  are highlighted as a diff (added/removed, not by colour alone: `+`/`−` markers and text, N7).
- **FX-1c Visual preview** where the change is visible. Rendered by the scanner during the annotation pass
  (`worker.CrawlAnnotator`, RP-1…RP-4): apply the patch to the live page in the crawl tab (CSS property or attribute via
  CDP, no script from the shop is changed, nothing is sent to the shop) and capture the same crop again.
  Limits as RP-4 (crop budget per scan), max 15 previews per scan; others show code only.
- **FX-1d Per rule what "Nachher" means:**

  | Rule | Vorher / Nachher |
  | --- | --- |
  | A1 contrast | crop with old colour / crop with suggested colour, both with their ratio |
  | A2 alt text | "Vorlesetext: (nichts)" / "Vorlesetext: <alt>" (screen-reader text, no visual change) |
  | A3 labels | crop without / with visible label |
  | A4 headings | heading outline as indented list, old / new |
  | A5 keyboard | focus order list or trap location, old / suggested (code only, no preview) |
  | A6 lang | `<html>` line old / new |
  | R1, R2, R5 | found fields / template text with the missing fields marked `[bitte ergänzen]` |
  | R6 | quoted button label / suggested label (`zahlungspflichtig bestellen`) |

## Adjustable suggestion (FX-2)

- **FX-2a** A fix template declares its **parameters** (name, kind, German label, default value, validation), e.g.
  A1 `suggestedFg` (colour), A2 `alt` (text; SVG: `label`), A3 `labelText` (text), A6 `lang` (select), R6 `label` (select + free text).
  `rules.Fix` gains `Template` (the unfilled text/code) and `Params []FixParam`; the filled `TextDe`/`Code` stay, so the
  report and older clients keep working (additive, JSON `version` stays 1).
- **FX-2b** The app page `/r/:id/f/:fid` shows the parameters as form fields. Changing a value refills text, code and the
  "Nachher" diff **in the browser** without a server call. The fill function is the same as `fixes.Fill` (HTML-escape every
  value); a shared test table (`testdata/fill-cases.json`) runs in Go and Dart so both give identical output.
- **FX-2c Live check** for parameters the tool can judge deterministically: A1 recomputes the contrast ratio and shows
  "reicht / reicht nicht (mind. 4,5:1)"; A2 warns on empty alt for a non-decorative image or a file name as alt; A3 warns
  on an empty label; R6 checks the chosen label against the R6 accepted lexicon. No AI for these (D-2).
- **FX-2d** Visual preview (FX-1c) shows the **default** suggestion only; changed values update code and live check but not
  the screenshot (no browser per keystroke). Possible later: "Vorschau aktualisieren" button with its own rate limit.
- **FX-2e** Adjusted values are not stored on the server (ADR-6); they live in the page until it is closed. The downloaded
  report contains the default suggestion; the app offers "angepassten Vorschlag kopieren" and "als Datei speichern".

## Where to change it (FX-3, Should)

- When the shop system is known (C-2 signatures: WooCommerce, Shopify, Shopware, …) the fix block adds one plain sentence on
  where the change is made ("WooCommerce: Design → Customizer → Zusätzliches CSS"). Texts live with the templates; unknown
  system → no sentence. Never claims the step is exact for the owner's theme.

## AI suggestions (FX-4)

- Rules for when Claude writes a suggestion stay as D-3. An AI suggestion has the same before/after view (code only) and is
  marked "KI-Vorschlag – vor Einsatz prüfen".
- **FX-4a** The user may refine an AI suggestion with a short instruction (max 200 characters, e.g. "kürzer", "förmlicher").
  Counts against the AI budget (D-4) and a per-scan cap of 5 refinements; never for findings that have a template.

## Check after fixing (FX-5, replaced by E1-4)

- For our own test shop this is now E1-4 in `13-fix-apply.md` (re-scan + comparison from `14-scan-compare.md`). For any
  other shop the owner downloads the JSON report, changes the shop and compares a new scan with it (F9, E2-1).

## Implementation state (2026-11-28)

- Done: `rules.Fix{After, Template, Preview, WhereDe}`; snippet patches in `backend/internal/fixes/patch.go` (only the first
  opening tag changes); templates with parameters for A1, A2 (img + SVG), A3, A6; "Nachher" code for A1, A2, A3, A4
  (`skipped-level`, `multi-h1`), A6. Visual preview (FX-1c) for A1 (`style` color) and A3 (`label` inserted before the
  field): `crawler.Capture` applies the declarative previews (whitelisted CSS properties, label text as JSON data) after
  the first screenshot and takes an "after" screenshot of the same size (counts against RP-4); max `worker.MaxPreviews` = 15.
  API: `fix.after`, `fix.template`, `fix.whereDe`, `hasAfterCrop`, `GET …/findings/{fid}/after.jpg`. Report: before/after
  crops side by side, "Nachher:" code. App: parameter fields, live check (FX-2c: contrast, alt, label, lang), −/+ markers,
  "Angepassten Vorschlag kopieren", reset; `lib/fix_template.dart` mirrors `fixes.Fill`; parity table `testdata/fill-cases.json`.
  FX-3 texts for WooCommerce, Shopify, Shopware in `fixes/where.go`, set by the worker.
- Applying a fix to the source, verifying and undoing it: `13-fix-apply.md` (E1, 2026-12-17).
- Open: FX-1d views for A2 (screen-reader text), A4 (outline), A5, R1/R2/R5 template text; R6 (rule not built yet);
  "als Datei speichern" (FX-2e); FX-4 (needs the AI fallback); FX-5 (Later).

## Acceptance

- `FX-1` For each rule A1–A7, R6: a test shop finding shows a non-empty before/after; A1 and A3 previews on Radwerk change visibly.
- `FX-2` Go/Dart fill parity test green; changing A1 `suggestedFg` to a failing colour shows "reicht nicht".
- `FX-2e` No request to the API while editing parameters (widget test with a counting fake client).
- Report HTML still passes A1–A7 with the before/after blocks (RP-A2, RP-A3).
