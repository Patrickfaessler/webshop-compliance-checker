# A3 Form labels

- **Status:** verified (2026-11-05): corpus 3 defect + 3 clean, recall 3/3, 0 false alarms; axe label rules plus DOM check for placeholder-only fields (A3-2), because axe itself accepts a placeholder as a name. Code: `backend/internal/rules/a3`. Fix templates implemented and tested (2026-11-21, A3-F; code in `backend/internal/fixes` and the rule). ·  **legal-checked:** n/a · **Area:** accessibility · **Severity:** critical
- **Basis:** WCAG 2.1 SC 1.3.1, 3.3.2, 4.1.2 (EN 301 549 clause 9.1.3.1, 9.3.3.2, 9.4.1.2)
- **applies_when:** page has `input`, `select`, or `textarea` (excluding `hidden`, `submit`, `button`)
- **ai_fallback:** no

## Logic
1. axe-core `label`, `select-name`, `aria-input-field-name`.
2. Accessible name from `<label for>`, wrapping label, `aria-label` or `aria-labelledby`. `placeholder` alone is not enough.
3. Fields inside `<template>` are not judged (not part of the document). Fields that are only hidden until a click
   (collapsed filter box, closed dialog) **are** judged: they need a label once shown (C-8, fieldtest-1 W1).

## Result mapping
passed / failed / not_applicable.

## Finding
URL, selector, snippet (input tag), `type`, `name`.

## Explanation (German)
Dieses Eingabefeld hat keine Beschriftung, die ein Screenreader vorlesen kann. Nutzer wissen nicht, was sie eintragen sollen.

## Fix templates
Text: `Gib dem Feld eine sichtbare Beschriftung.` Code: `<label for="{{id}}">{{labelText}}</label>`, placed before the field.
- `labelText` from `placeholder`, else `Suche` for `type="search"`, else from `name` (capitalised, `_`/`-` as spaces) if the name contains a word of at least 3 letters (names like `q` or `s_q_x` say nothing), else `Beschriftung` with note `Beschriftungstext bitte anpassen.`
- `id` from the field; if it has none, from `name` (only if no element on the page has that id yet, and never for `radio`/`checkbox`, whose name is shared by the group), else `feld-{{n}}` (n counts such fields per page from 1); then a second code line `id="{{id}}" am Feld ergänzen`.
- `radio`/`checkbox`: `labelText` from `value` if present; note `Optionsgruppen zusätzlich mit <fieldset> und <legend> beschriften.`
- Field snippet not readable (e.g. cut off by axe): no code; note `Beschriftung mit <label for="…"> und der id des Feldes ergänzen.`

## Acceptance
- A3-1: input without label fails; with `<label for>` passes.
- A3-2: placeholder-only fails.
- A3-3: `aria-label` passes.
- A3-F: every finding carries a fix (origin `template`, non-empty German text); page values in the code are HTML-escaped.
