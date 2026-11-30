# Open questions

## To decide

- [ ] **Product name** (candidates below).
- [ ] Who reviews the legal rules R1–R7 and `01-legal-scope.md`? (needed before any rule is `verified`)
- [ ] Claude budget: who pays API costs during the Praktikum, what daily call cap (D-4)?
- [ ] Is R7 (withdrawal function, CRD Art. 11a) applicable as described? Verify the text and application date of Directive (EU) 2023/2673.
- [ ] Abuse protection beyond rate limits (CAPTCHA / proof of work) needed for a public demo?
- [ ] Which additional EU languages after German and English?
- [ ] PDF library choice (M5).
- [ ] **I1 legal check:** verify DSM Art. 4(3)/recital 18, AI Act Art. 53(1)(c) and the final GPAI Code of Practice wording on EUR-Lex/AI Office; follow the BGH appeal in LAION (OLG Hamburg 10.12.2025, 5 U 104/24) on natural-language reservations.
- [ ] **I1 bot list:** which AI crawler tokens to pin, who updates the list and how often? Do user-triggered agents (`ChatGPT-User`, `Claude-User`, …) obey robots.txt?
- [ ] **I1 aipref:** report `Content-Usage` already (draft, almost unused) or wait for an RFC?
- [ ] **C-BOT:** if a site reserves TDM (I1-3/I1-5), do we also switch off the Claude fallback for that site? Proposal: yes, those rules become `not_assessable` ("KI-Auswertung wegen Nutzungsvorbehalt nicht verwendet").
- [ ] **T-4:** who keeps the private shop list, and may results be shown anonymised in the final presentation?
- [ ] **FX-1c:** is a visual "Nachher" preview worth the extra capture time, or code diff only for the MVP?
- [ ] **A5 on real shops (field test 2026-11-28):** `unreachable` was reported for the buttons of a Shopify consent
  banner and for app-store images in a footer. False alarm (banner hidden or removed after load, images inside links
  that are reachable) or real? Decide after the T-4c review; if false, A5 skips elements inside a C-6b overlay and
  checks the link around an image instead of the image.
- [ ] **C-7d:** which language and region do we scan by default when the form has no choice: `de-DE`, or the language
  of the start URL's country domain?

## Name ideas (brainstorm)

Criteria: short, pronounceable in German and English, hints at "check" or "shop", domain probably free.
Availability of domains and trademarks is **not** checked.

| Name | Idea |
| --- | --- |
| **Lupe** | German "magnifying glass"; short, friendly, works for both accessibility and legal checks |
| **CartCheck** | plain: check the cart/shop; obvious in English |
| **Shopwacht** | "shop watch"; German, trustworthy, slightly old-fashioned |
| **Konform** | "compliant"; but risks implying a compliance promise (conflicts with S-3) |
| **Prüfstand** | "test bench"; solid, German-only |
| **Kassensturz** | "cash count"; known Swiss TV show, avoid |
| **Shopsicht** | "shop view/insight"; |
| **ClearCart** | clear (transparent, accessible) + cart |
| **HaveIBeenChecked** | nod to the no-account lookup idea; too long and derivative |
| **Barrierefrei.shop** | descriptive; narrow (accessibility only) |

Suggestion: **Lupe** or **CartCheck**. Pick one, then replace "working title" in the specs and `README.md`.

## A1: pseudo-element backgrounds (2026-11-30, fieldtest-1 W4)
axe gives up (`incomplete`, `pseudoContent`) on every text whose ancestor has a `::before`/`::after` with a
background, even when that pseudo-element is a small bar far from the text. One field-test shop was not assessable on
all 50 pages for this reason. Options: (a) keep `not_assessable` + note (current); (b) own check whether the
pseudo-element's box overlaps the text and, if not, re-run axe with `ignorePseudo` for those nodes; (c) `ignorePseudo`
everywhere (rejected: buttons drawing their background with `::before` become false alarms). Recommendation: (b),
measured on the corpus first.

## robots.txt and cart/checkout (2026-11-30, fieldtest-1 W6)
8 of 15 reviewed shops disallow `/cart`, `/warenkorb`, `/checkout` for all bots. The crawler obeys robots.txt (C-1),
so the cart and first checkout step — where most form-label and contrast defects of shops sit — are never checked;
the report now says so. Options: (a) keep obeying (current, polite, legally safest); (b) load only the cart and the
first checkout step despite `Disallow` when the shop owner starts the scan, read-only, at most 2 pages (the user asks
for a check of their own shop, robots.txt is aimed at indexing); (c) let the user confirm ownership (e.g. a meta tag)
and then ignore robots.txt. Recommendation: (c) later, (a) until then.
