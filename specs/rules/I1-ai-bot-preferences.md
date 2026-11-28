# I1 AI and bot usage preferences (robots.txt, TDM reservation)

- **Status:** implemented 2026-11-28 (`backend/internal/rules/i1`, deterministic; Claude fallback for I1-5 not yet: candidates are shown as "möglicher Vorbehalt")
- **legal-checked:** **no, verify first** (see "Legal background" and `open-questions.md`)
- **Area:** information (`I`): not an obligation of the shop, so never `failed` and never in the score (S-5)
- **Severity:** notice (shown, weight 0)
- **Basis:** Directive (EU) 2019/790 (DSM Directive) Art. 4(3) and recital 18; Regulation (EU) 2024/1689 (AI Act) Art. 53(1)(c);
  GPAI Code of Practice, copyright chapter (final 10 July 2025); RFC 9309 (Robots Exclusion Protocol);
  W3C TDMRep community report; IETF aipref drafts (`draft-ietf-aipref-vocab`, `draft-ietf-aipref-attach`, not RFCs)
- **applies_when:** every scan (it only reads files the crawler fetches anyway, plus at most two small extra files)
- **ai_fallback:** yes (only: is a natural-language clause in the terms/legal notice a TDM reservation?)

## Why

Shop owners ask "Dürfen KI-Bots meine Texte und Produktbilder nutzen, und habe ich das irgendwo geregelt?"
The tool answers what the shop **currently signals** to crawlers, and what that means by default. It does **not**
recommend blocking or allowing: blocking training bots protects content, blocking search or agent bots can also make
the shop invisible in AI search and shopping assistants. The owner decides.

## Legal background (team knowledge, to be checked)

- **Default = allowed.** Under DSM Art. 4 text and data mining of lawfully accessible content is permitted unless the
  rightholder has **reserved** it "in an appropriate manner, such as machine-readable means" (Art. 4(3), recital 18).
  No reservation → mining, including for AI training, is allowed. robots.txt without a matching group also means "allowed".
- **GPAI providers must respect reservations** (AI Act Art. 53(1)(c), applicable since 2 August 2025). The Code of
  Practice commits signatories to crawlers that obey robots.txt, and to best efforts for other machine-readable protocols.
- **Natural language is uncertain.** LG Hamburg (27.09.2024, 310 O 227/23, LAION) considered a plain-language reservation in
  terms of use possibly sufficient; OLG Hamburg (10.12.2025, 5 U 104/24) did not accept it in that case (the rightholder
  must prove machine readability at the time of use). Appeal to the BGH admitted; decision pending. So a reservation that
  exists **only** in the terms text is reported as "rechtlich unsicher".
- **Agents are a grey zone.** Bots that fetch a page for a single user request (e.g. `ChatGPT-User`, `Claude-User`,
  `Perplexity-User`) are not TDM in the usual sense, and some operators say they may not follow robots.txt for such
  requests. The report lists them separately and does not promise they obey.

## Input

- `robots.txt` (already fetched by the crawler, C-1), raw text kept for this rule.
- `/.well-known/tdmrep.json` (one extra GET, SSRF-safe fetcher, ≤ 64 KiB).
- `/llms.txt` presence only (one extra HEAD/GET; informational, **not** a reservation).
- Start page and legal pages: HTTP headers (`X-Robots-Tag`, `tdm-reservation`, `tdm-policy`, `Content-Usage`),
  `<meta name="robots">`, `<meta name="tdm-reservation">`, `<meta name="tdm-policy">`.
- Content text of the terms and legal notice pages found by `legal.FindLinked` (same as R1/R5).

## Logic

1. **I1-1 robots.txt per bot.** Parse groups per RFC 9309 (longest match, `Allow` wins ties). For each token of the
   **pinned bot list** (`backend/internal/lexicon/aibots.go`, version + date in the file) compute the state for `/` and
   for a sample product URL: `erlaubt`, `teilweise gesperrt`, `gesperrt`. A bot without its own group falls back to `*`.
   The list groups bots by purpose:
   - training: `GPTBot`, `ClaudeBot`, `Google-Extended`, `Applebot-Extended`, `CCBot`, `meta-externalagent`, `Bytespider`, …
   - AI search: `OAI-SearchBot`, `Claude-SearchBot`, `PerplexityBot`, …
   - user-triggered agents: `ChatGPT-User`, `Claude-User`, `Perplexity-User`, …
   - classic search (reference only): `Googlebot`, `Bingbot`.
2. **I1-2 Content-Usage (aipref draft).** Record `Content-Usage:` lines in robots.txt and the `Content-Usage` HTTP header
   verbatim with their vocabulary keys (`train-ai`, `search`, …). Shown with the note that the standard is a draft.
3. **I1-3 TDMRep.** `tdmrep.json` rules matching the start path, or `tdm-reservation: 1` in a header or meta tag →
   machine-readable reservation; `tdm-policy` URL is listed.
4. **I1-4 Meta/header opt-outs.** `noai`, `noimageai` in `robots` meta or `X-Robots-Tag` are recorded as
   "nicht standardisiert" (some crawlers honour them, no legal weight known).
5. **I1-5 Natural-language reservation.** Search the terms/legal-notice content text with the lexicon
   (`Text und Data Mining`, `Text- und Data-Mining`, `§ 44b UrhG`, `Art. 4 Abs. 3`, `Nutzungsvorbehalt`, `KI-Training`,
   `text and data mining`, `machine learning`, `AI training`, …). A hit is a **candidate**; the sentence around it is the
   evidence. Deterministic acceptance only if the sentence also has a reservation verb (`vorbehalten`, `untersagt`,
   `nicht gestattet`, `reserve`, `prohibit`, `opt out`). Otherwise → Claude fallback (D-2): "Is this sentence a
   reservation of text and data mining? Quote it." No quote → not counted (D-5).
6. **I1-6 Summary.** Combine into one of: `kein Vorbehalt` (default allowed), `maschinenlesbarer Vorbehalt`
   (robots.txt blocks at least one training bot, or TDMRep, or Content-Usage `train-ai=n`), `nur Text-Vorbehalt`
   (only I1-5), `uneinheitlich` (e.g. terms reserve TDM but robots.txt allows all training bots, or training bots blocked
   but AI search allowed: the latter is a normal choice and only explained, not marked as a problem).

## Result mapping

| Situation | State |
| --- | --- |
| robots.txt and pages read | `info` (new state, S-5) with the summary of I1-6 |
| robots.txt not reachable (timeout, 5xx) | `info`, "robots.txt nicht erreichbar – Bots behandeln das unterschiedlich" |
| robots.txt 404 | `info`, "kein robots.txt – alles erlaubt" |
| scan blocked by robots.txt for our own bot (C-BOT) | `not_assessable` for content rules, I1 still `info` |

## Output (no finding)

I1 reports no finding (it is not a problem). The rule result carries `NoteDe` (the I1-6 summary) and an information table
(`rules.InfoReport`): rows per bot group (state lists, the deciding robots.txt line quoted), Content-Usage, TDMRep,
noai/noimageai (only if present), terms sentence (quoted), llms.txt, bot-list version; plus the copyable examples below.
Shown in the block "Hinweise (keine Pflicht)" of the app, HTML/PDF report and JSON (`ruleResults[].info`).
Area `legal` (runs when the legal area is chosen).

## Explanation (German, plain language)

`explanation_de`: "Ob KI-Firmen Ihre Inhalte zum Training nutzen dürfen, regeln Sie selbst. Ohne einen ausdrücklichen,
maschinenlesbaren Vorbehalt ist das Auslesen nach EU-Recht grundsätzlich erlaubt. Hier sehen Sie, was Ihre Seite den
bekannten Bots derzeit mitteilt. Wenn Sie Such- oder Assistenz-Bots sperren, kann Ihr Shop in KI-Suchen seltener auftauchen."

## Fix templates

Not a defect, so no fix. The finding offers **copyable examples** (FX-2 parameters: which bot groups to block):
- robots.txt block for the selected training bots (`User-agent: GPTBot` / `Disallow: /` …).
- `Content-Usage: train-ai=n` line, marked "Entwurf (IETF), noch kaum ausgewertet".
- `tdmrep.json` example with `tdm-reservation: 1`.
- Note: "Ein Satz in den AGB allein ist rechtlich unsicher (OLG Hamburg 2025, BGH-Entscheidung ausstehend)."

## Acceptance (sub-requirements)

- `I1-1` … `I1-6` as above; each with unit tests on fixed robots.txt/tdmrep/HTML fixtures.
- `I1-7` I1 never changes the score and never appears as `failed` (S-5).
- `I1-8` The pinned bot list carries a version and date; the report prints it ("Bot-Liste Stand …").
- Unit tests per summary value (`kein Vorbehalt`, `maschinenlesbar`, `nur Text`, `uneinheitlich`) with robots.txt/TDMRep/
  header/terms fixtures (`i1_test.go`); the corpus format has no robots.txt, so I1 is not in the corpus. The test shops expect
  `info` (e2e, no robots.txt there).
- `robots.txt` groups are matched per RFC 9309 (equal or prefix product token, groups of one token merged;
  `internal/robotstxt`, shared with the crawler).
- Algorithm share (D-7) measured separately for I1-5.
