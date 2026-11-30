# Test corpus

Spec: `specs/09-testing.md` (T-1, T-2).

Each case is a folder under `cases/` named `<rule>-<what>`:

```
cases/a6-missing-lang/
  index.html       the page(s) to scan
  expected.json    expected state per rule
```

## expected.json

```json
{
  "spec": ["A6-2"],
  "kind": "defect",
  "expect": { "A6": "failed" }
}
```

- `kind`: `defect` (planted defect) or `clean` (counter-example, must not be reported).
- `expect`: rule ID → `passed | failed | not_applicable | not_assessable`. Rules not listed are not checked for this case.
- Optional `llm`: fixture responses the fake LLM returns (for fallback tests).
- Optional `noteContains`: rule ID → text the rule's German note must contain.
- Optional `noteNotContains`: rule ID → text the rule's German note must not contain (a wrong note is a false alarm too).
- Optional `pending`: the work item that will fix the case (T-4e "red first"). A pending case that fails is only
  logged; a pending case that passes fails the test, so the marker is removed together with the fix.
- Optional `source`: where the case comes from, e.g. `fieldtest-1 W2` (plan
  `docs/superpowers/plans/2026-11-30-fieldtest-review-improvements.md`). Never a real shop name.

## Rules of the corpus

- Per rule ≥ 3 `defect` and ≥ 3 `clean` cases before the rule can be `verified`.
- A case documents **one** planted defect. Keep cases small.
- Also planned: WooCommerce test shop in Docker (M1) for checkout and cookie-state cases.
