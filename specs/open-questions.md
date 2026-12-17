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

- [ ] **ADR-8 (E1):** supervisor OK for static HTML (Werkstatt shop) instead of WooCommerce as the fix target?
- [ ] **E1 public demo:** may anyone apply fixes to the Werkstatt shop within the rate limit (reset nightly), or only with a demo token?
- [ ] **E1/E2 owners:** who builds which part? Proposal: Fässler adapter + comparison core + CLI/CI, Kahraman apply/verify UI and comparison view (fits section 10 of the outline).
- [ ] **E2-1c:** is treating every v1 report as not comparable acceptable, or should v1 findings get a best-effort comparison (with exit code 2)?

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

## W7: decisions after field test 1 (decided 2026-11-30)
All nine questions were decided, eight as recommended: D1 viewport 1280×900 (C-9); D2 obey robots.txt now (C-10a),
owner check C-10b fully specified but postponed (it would only see an empty cart); D3 changed: legal rules stay de/en
only, French dropped, R1 scope = EU minimum (01-legal-scope); D4 A1 pseudo-element overlap (A1 logic 6, A1-6); D5
Escape before trap (A5-10); D6 weak-focus hint (A5-12); D7 new rule A7; D8 R2 5/6 → not_assessable (R2-10); D9 notes
(C-6g, A1 logotypes, A6 helper documents). Decision list: Claude Docs "W7 – Decisions needed after field test 1".
