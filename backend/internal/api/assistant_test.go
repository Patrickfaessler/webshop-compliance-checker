package api

import (
	"testing"

	"compliancechecker/internal/assistant"
	"compliancechecker/internal/scan"
)

// Spec: AI-4a, AI-4b — the config tells the app whether to offer the switch; without a key the switch is ignored.
func TestAIAssistantSwitch(t *testing.T) {
	e := newEnv(10, 10)
	var cfg map[string]bool
	decode(t, e.do("GET", "/api/config", ""), &cfg)
	if cfg["aiAssistant"] {
		t.Error("config offers the AI assistant without a key")
	}
	var st scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/a/","aiAssistant":true}`), &st)
	if sc, _ := e.st.Get(st.ID); sc.AIAssistant || st.AIAssistant {
		t.Error("switch kept without a key")
	}

	e = newEnv(10, 10)
	e.srv.AIAvailable = true
	decode(t, e.do("GET", "/api/config", ""), &cfg)
	if !cfg["aiAssistant"] {
		t.Error("config hides the AI assistant with a key")
	}
	var off, on, again scanStatus
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/"}`), &off)
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/","aiAssistant":true}`), &on)
	decode(t, e.do("POST", "/api/scans", `{"url":"https://shop.example/","aiAssistant":true}`), &again)
	if sc, _ := e.st.Get(on.ID); !sc.AIAssistant || !on.AIAssistant || off.AIAssistant {
		t.Error("switch not stored")
	}
	if off.ID == on.ID || on.ID != again.ID {
		t.Error("cooldown must separate scans with and without the assistant (C-RL)")
	}
}

// Spec: AI-3b — the finished status carries the hints with German labels.
func TestStatusCarriesAIHints(t *testing.T) {
	e := newEnv(10, 10)
	e.st.Create(scan.Scan{ID: "x", Status: scan.Done, AIAssistant: true, AI: &assistant.Report{Status: assistant.StatusDone,
		Hints: []assistant.Hint{{Check: assistant.CheckA3, Text: "Feld 2", Verdict: assistant.VerdictMismatch, Quote: "Feld 2"}}}})
	var st scanStatus
	decode(t, e.do("GET", "/api/scans/x", ""), &st)
	if st.AI == nil || len(st.AI.Hints) != 1 || st.AI.Hints[0].VerdictDe != "passt nicht" || st.AI.DisclaimerDe != assistant.DisclaimerDe {
		t.Errorf("status AI = %+v", st.AI)
	}
}
