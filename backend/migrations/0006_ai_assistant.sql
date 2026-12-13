-- 0006: AI assistant switch and hints per scan (specs/13-ai-assistant.md AI-3b, AI-4a).
ALTER TABLE scans ADD COLUMN ai_assistant boolean NOT NULL DEFAULT false;
ALTER TABLE scans ADD COLUMN ai jsonb;
