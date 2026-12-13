package i1

import (
	"context"
	"strings"
	"testing"

	"compliancechecker/internal/rules"
)

const startHTML = `<html lang="de"><body><main><h1>Teehaus</h1></main>
<footer><a href="/agb">AGB</a> <a href="/impressum">Impressum</a></footer></body></html>`

func site(robots string, status int) *rules.Site {
	return &rules.Site{IsShop: true, Files: rules.SiteFiles{Fetched: true, RobotsStatus: status, RobotsTxt: robots, TDMRepStatus: 404}}
}

func pages(agb string) []rules.Page {
	return []rules.Page{
		{URL: "https://tee.example/", HTML: startHTML},
		{URL: "https://tee.example/produkt/gruentee", HTML: `<html lang="de"><body><h1>Grüntee</h1></body></html>`},
		{URL: "https://tee.example/agb", HTML: `<html lang="de"><body><main><h1>AGB</h1><p>` + agb + `</p></main></body></html>`},
	}
}

func run(t *testing.T, in rules.Input) rules.Result {
	t.Helper()
	res, err := New().Check(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func row(t *testing.T, res rules.Result, label string) rules.InfoRow {
	t.Helper()
	for _, r := range res.Info.Rows {
		if r.LabelDe == label {
			return r
		}
	}
	t.Fatalf("row %q missing: %+v", label, res.Info.Rows)
	return rules.InfoRow{}
}

// Spec: I1-6, I1-7 — no robots.txt: default allowed, state info (never failed).
func TestNoReservation(t *testing.T) {
	res := run(t, rules.Input{Pages: pages("Es gilt österreichisches Recht."), Site: site("", 404)})
	if res.State != rules.Info || !strings.HasPrefix(res.NoteDe, "Kein Vorbehalt") {
		t.Fatalf("state=%s note=%q", res.State, res.NoteDe)
	}
	if r := row(t, res, "robots.txt"); !strings.Contains(r.ValueDe, "alles erlaubt") {
		t.Errorf("robots row = %+v", r)
	}
	if r := row(t, res, "KI-Training"); !strings.HasPrefix(r.ValueDe, "erlaubt: GPTBot") {
		t.Errorf("training row = %+v", r)
	}
	if len(res.Info.Codes) != 2 || !strings.Contains(res.Info.Codes[0].Code, "User-agent: GPTBot") {
		t.Errorf("codes = %+v", res.Info.Codes)
	}
}

// Spec: I1-1, I1-6 — all training bots blocked: machine-readable reservation, with the quoted line.
func TestAllTrainingBlocked(t *testing.T) {
	robots := "User-agent: GPTBot\nUser-agent: ClaudeBot\nUser-agent: Google-Extended\nUser-agent: Applebot-Extended\n" +
		"User-agent: CCBot\nUser-agent: meta-externalagent\nUser-agent: Bytespider\nUser-agent: Amazonbot\nDisallow: /\n\n" +
		"User-agent: *\nDisallow: /konto/\n"
	res := run(t, rules.Input{Pages: pages(""), Site: site(robots, 200)})
	if !strings.HasPrefix(res.NoteDe, "Maschinenlesbarer Vorbehalt") {
		t.Fatalf("note = %q", res.NoteDe)
	}
	r := row(t, res, "KI-Training")
	if !strings.HasPrefix(r.ValueDe, "gesperrt: GPTBot") || strings.Contains(r.ValueDe, "erlaubt:") {
		t.Errorf("training row = %+v", r)
	}
	if !strings.Contains(r.QuoteDe, "User-agent: GPTBot → Disallow: /") {
		t.Errorf("quote = %q", r.QuoteDe)
	}
	if s := row(t, res, "KI-Suche"); !strings.HasPrefix(s.ValueDe, "erlaubt:") {
		t.Errorf("AI search should stay allowed: %+v", s)
	}
}

// Spec: I1-6 — only some training bots blocked: uneinheitlich; a partial block is "teilweise gesperrt".
func TestInconsistentAndPartial(t *testing.T) {
	robots := "User-agent: GPTBot\nDisallow: /\n\nUser-agent: CCBot\nDisallow: /produkt/\n"
	res := run(t, rules.Input{Pages: pages(""), Site: site(robots, 200)})
	if !strings.HasPrefix(res.NoteDe, "Uneinheitlich: 1 von 8") {
		t.Fatalf("note = %q", res.NoteDe)
	}
	if r := row(t, res, "KI-Training"); !strings.Contains(r.ValueDe, "teilweise gesperrt: CCBot") {
		t.Errorf("training row = %+v", r)
	}
}

// Spec: I1-2, I1-3 — Content-Usage train-ai=n and TDMRep are machine-readable for all bots.
func TestContentUsageAndTDMRep(t *testing.T) {
	res := run(t, rules.Input{Pages: pages(""), Site: site("User-agent: *\nContent-Usage: train-ai=n\n", 200)})
	if !strings.HasPrefix(res.NoteDe, "Maschinenlesbarer") || !strings.Contains(row(t, res, "Content-Usage (IETF-Entwurf)").ValueDe, "train-ai=n") {
		t.Errorf("content-usage: note=%q", res.NoteDe)
	}
	s := site("", 404)
	s.Files.TDMRepStatus, s.Files.TDMRep = 200, `[{"location": "/*", "tdm-reservation": 1, "tdm-policy": "https://tee.example/lizenz"}]`
	res = run(t, rules.Input{Pages: pages(""), Site: s})
	r := row(t, res, "TDM-Vorbehalt (TDMRep)")
	if r.ValueDe != "Vorbehalt erklärt" || !strings.Contains(r.QuoteDe, "lizenz") || !strings.HasPrefix(res.NoteDe, "Maschinenlesbarer") {
		t.Errorf("tdmrep row = %+v, note = %q", r, res.NoteDe)
	}
	p := pages("")
	p[0].Headers = map[string]string{"tdm-reservation": "1"}
	if res := run(t, rules.Input{Pages: p, Site: site("", 404)}); row(t, res, "TDM-Vorbehalt (TDMRep)").ValueDe != "Vorbehalt erklärt" {
		t.Error("tdm-reservation header not read")
	}
}

// Spec: I1-5 — a reservation sentence in the terms is quoted; without reservation word it is only a candidate.
func TestTextReservation(t *testing.T) {
	res := run(t, rules.Input{Pages: pages("Die Nutzung unserer Inhalte für Text und Data Mining nach § 44b UrhG ist untersagt. Es gilt deutsches Recht."), Site: site("", 404)})
	r := row(t, res, "Vorbehalt in AGB/Impressum")
	if !strings.HasPrefix(r.ValueDe, "gefunden") || !strings.Contains(r.QuoteDe, "§ 44b UrhG ist untersagt") {
		t.Errorf("row = %+v", r)
	}
	if !strings.HasPrefix(res.NoteDe, "Nur ein Text-Vorbehalt") || res.DecidedBy != rules.DecidedDictionary {
		t.Errorf("note = %q by %s", res.NoteDe, res.DecidedBy)
	}
	res = run(t, rules.Input{Pages: pages("Wir setzen künstliche Intelligenz im Kundenservice ein."), Site: site("", 404)})
	if r := row(t, res, "Vorbehalt in AGB/Impressum"); !strings.HasPrefix(r.ValueDe, "möglicher Vorbehalt") || !strings.HasPrefix(res.NoteDe, "Kein Vorbehalt") {
		t.Errorf("candidate row = %+v note = %q", r, res.NoteDe)
	}
}

// Spec: I1-4, llms.txt — non-standard noai and llms.txt are only reported.
func TestNoAIAndLLMsTxt(t *testing.T) {
	p := pages("")
	p[0].HTML = strings.Replace(p[0].HTML, "<body>", `<head><meta name="robots" content="index, noai, noimageai"></head><body>`, 1)
	s := site("", 404)
	s.Files.LLMsTxt = true
	res := run(t, rules.Input{Pages: p, Site: s})
	if r := row(t, res, "noai / noimageai"); !strings.HasPrefix(r.ValueDe, "noai, noimageai") {
		t.Errorf("noai row = %+v", r)
	}
	if r := row(t, res, "llms.txt"); !strings.HasPrefix(r.ValueDe, "vorhanden") {
		t.Errorf("llms row = %+v", r)
	}
	if !strings.HasPrefix(res.NoteDe, "Kein Vorbehalt") {
		t.Errorf("noai is not a reservation: %q", res.NoteDe)
	}
}

// Spec: I1 result mapping — unreachable robots.txt and no site files.
func TestUnreachableAndNoFiles(t *testing.T) {
	res := run(t, rules.Input{Pages: pages(""), Site: site("", 503)})
	if r := row(t, res, "robots.txt"); !strings.Contains(r.ValueDe, "nicht erreichbar") {
		t.Errorf("robots row = %+v", r)
	}
	if res := run(t, rules.Input{Pages: pages("")}); res.State != rules.NotAssessable {
		t.Errorf("without site files: %s", res.State)
	}
}

// Spec: AI-4e (specs/13-ai-assistant.md) — only a clear "kein Vorbehalt" allows sending content to the AI.
func TestReservationForAssistant(t *testing.T) {
	for _, c := range []struct {
		name string
		res  rules.Result
		want string
	}{
		{"none", rules.Result{State: rules.Info, NoteDe: summaryDe(SumNone, 0, 0)}, ReservationNone},
		{"machine", rules.Result{State: rules.Info, NoteDe: summaryDe(SumMachine, 4, 4)}, ReservationReserved},
		{"text only", rules.Result{State: rules.Info, NoteDe: summaryDe(SumTextOnly, 0, 4)}, ReservationReserved},
		{"not assessable", rules.Result{State: rules.NotAssessable}, ReservationUnknown},
		{"error", rules.Result{}, ReservationUnknown},
	} {
		if got := Reservation(c.res); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		name string
		in   rules.Input
		want string
	}{
		{"clear none", rules.Input{Pages: pages("Es gilt deutsches Recht."), Site: site("", 404)}, ReservationNone},
		{"candidate sentence", rules.Input{Pages: pages("Wir setzen künstliche Intelligenz im Kundenservice ein."), Site: site("", 404)}, ReservationUnknown},
		{"robots.txt unreachable", rules.Input{Pages: pages(""), Site: site("", 503)}, ReservationUnknown},
	} {
		if got := Reservation(run(t, c.in)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
