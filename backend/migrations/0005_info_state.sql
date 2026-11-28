-- 0005: information checks (I-rules, S-5) end with state 'info' (specs/04-scoring.md, specs/rules/I1-ai-bot-preferences.md).
ALTER TABLE rule_results DROP CONSTRAINT IF EXISTS rule_results_state_check;
ALTER TABLE rule_results ADD CONSTRAINT rule_results_state_check
    CHECK (state IN ('passed', 'failed', 'not_applicable', 'not_assessable', 'info'));
