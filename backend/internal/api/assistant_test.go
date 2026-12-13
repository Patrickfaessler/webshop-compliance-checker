package api

import (
	"strings"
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

// Spec: AI-4c, RP-12 — a report downloaded while the hints are running is not cached; a later download contains them.
func TestReportNotCachedWhileAIRunning(t *testing.T) {
	e := newEnv(10, 10)
	p := &fakePrinter{out: []byte("%PDF-1.7 printed")}
	e.srv.PDF = p
	e.st.Create(scan.Scan{ID: "x", Status: scan.Done, AIAssistant: true,
		AI: &assistant.Report{Status: assistant.StatusRunning, NoteDe: assistant.NoteRunning}})

	if body := e.do("GET", "/api/scans/x/report.html", "").Body.String(); !strings.Contains(body, assistant.NoteRunning) {
		t.Fatal("running report does not say the hints are being made")
	}
	e.do("GET", "/api/scans/x/report.pdf", "")

	e.st.Update("x", func(sc *scan.Scan) {
		sc.AI = &assistant.Report{Status: assistant.StatusDone, Checks: []assistant.CheckStatus{{Check: assistant.CheckA3, Checked: 1}},
			Hints: []assistant.Hint{{Check: assistant.CheckA3, Text: "Feld Hinweis-Test", Verdict: assistant.VerdictMismatch, Quote: "Feld Hinweis-Test"}}}
	})
	body := e.do("GET", "/api/scans/x/report.html", "").Body.String()
	if strings.Contains(body, assistant.NoteRunning) || !strings.Contains(body, "Feld Hinweis-Test") {
		t.Error("HTML after the hints are done is the stale running version")
	}
	e.do("GET", "/api/scans/x/report.pdf", "")
	if p.calls != 2 || !strings.Contains(string(p.got), "Feld Hinweis-Test") {
		t.Errorf("PDF after the hints are done: calls=%d, hints printed=%v", p.calls, strings.Contains(string(p.got), "Feld Hinweis-Test"))
	}
	e.do("GET", "/api/scans/x/report.pdf", "")
	if p.calls != 2 {
		t.Errorf("finished report printed again: calls=%d", p.calls)
	}
}
