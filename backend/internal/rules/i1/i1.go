// Package i1 implements the information check I1 "AI and bot usage preferences"
// (specs/rules/I1-ai-bot-preferences.md). Deterministic; a terms sentence that names TDM without a reservation word
// is shown as "möglicher Vorbehalt" until the Claude fallback exists (I1-5). Never failed, never scored (S-5).
package i1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/legal"
	"compliancechecker/internal/lexicon"
	"compliancechecker/internal/robotstxt"
	"compliancechecker/internal/rules"
)

// Rule is I1.
type Rule struct{}

// New returns I1.
func New() Rule { return Rule{} }

// Meta implements rules.Rule.
func (Rule) Meta() rules.Meta {
	return rules.Meta{
		ID:         "I1",
		Name:       "AI and bot usage preferences",
		NameDe:     "KI-Bots und Nutzungsvorbehalt (Hinweis)",
		Area:       "legal",
		Severity:   rules.Notice,
		AIFallback: true,
		SummaryDe:  "Was Ihre Seite KI-Bots zur Nutzung Ihrer Inhalte mitteilt.",
		ExplanationDe: "Ob KI-Firmen Ihre Inhalte zum Training nutzen dürfen, regeln Sie selbst. Ohne einen ausdrücklichen, " +
			"maschinenlesbaren Vorbehalt ist das Auslesen nach EU-Recht grundsätzlich erlaubt. Hier sehen Sie, was Ihre Seite " +
			"den bekannten Bots derzeit mitteilt. Wenn Sie Such- oder Assistenz-Bots sperren, kann Ihr Shop in KI-Suchen seltener auftauchen.",
	}
}

// Summary values (I1-6).
const (
	SumNone         = "kein Vorbehalt"
	SumMachine      = "maschinenlesbarer Vorbehalt"
	SumTextOnly     = "nur Text-Vorbehalt"
	SumInconsistent = "uneinheitlich"
)

// Bot states (I1-1).
const (
	stAllowed = "erlaubt"
	stPartial = "teilweise gesperrt"
	stBlocked = "gesperrt"
)

type botResult struct {
	bot   lexicon.AIBot
	state string
	quote string
}

// Check implements rules.Rule.
func (Rule) Check(_ context.Context, in rules.Input) (rules.Result, error) {
	if len(in.Pages) == 0 || in.Site == nil || !in.Site.Files.Fetched {
		return rules.Result{State: rules.NotAssessable, DecidedBy: rules.DecidedStructural,
			NoteDe: "Die Dateien der Website (robots.txt) konnten nicht gelesen werden."}, nil
	}
	files := in.Site.Files
	start := in.Pages[0]
	rep := &rules.InfoReport{}
	row := func(label, value, quote string) {
		rep.Rows = append(rep.Rows, rules.InfoRow{LabelDe: label, ValueDe: value, QuoteDe: quote})
	}

	// I1-1 robots.txt per bot
	robotsDe, robots := robotsState(files)
	row("robots.txt", robotsDe, "")
	var bots []botResult
	paths := samplePaths(in.Pages)
	for _, b := range lexicon.AIBots {
		bots = append(bots, judgeBot(robots, b, paths))
	}
	for _, g := range []struct {
		p     lexicon.BotPurpose
		label string
	}{
		{lexicon.BotTraining, "KI-Training"},
		{lexicon.BotAISearch, "KI-Suche"},
		{lexicon.BotAgent, "KI-Assistenten (Abruf für einzelne Nutzer)"},
		{lexicon.BotSearch, "Suchmaschinen (zum Vergleich)"},
	} {
		value, quote := groupLine(bots, g.p)
		if g.p == lexicon.BotAgent {
			value += " – solche Abrufe halten sich nicht immer an die robots.txt."
		}
		row(g.label, value, quote)
	}

	// I1-2 Content-Usage (IETF aipref draft)
	var usage []string
	if robots != nil {
		usage = append(usage, robots.ContentUsage...)
	}
	if v := start.Headers["content-usage"]; v != "" {
		usage = append(usage, v)
	}
	trainNo := false
	for _, u := range usage {
		if contentUsageTrainNo(u) {
			trainNo = true
		}
	}
	if len(usage) > 0 {
		row("Content-Usage (IETF-Entwurf)", strings.Join(usage, "; ")+" – Entwurf, wird noch kaum ausgewertet", "")
	} else {
		row("Content-Usage (IETF-Entwurf)", "keine Angabe", "")
	}

	// I1-3 TDMRep
	tdm, tdmQuote := tdmReservation(files, start)
	switch {
	case tdm:
		row("TDM-Vorbehalt (TDMRep)", "Vorbehalt erklärt", tdmQuote)
	case files.TDMRepStatus == 200 || tdmQuote != "":
		row("TDM-Vorbehalt (TDMRep)", "Angabe vorhanden, aber kein Vorbehalt", tdmQuote)
	default:
		row("TDM-Vorbehalt (TDMRep)", "keine Angabe", "")
	}

	// I1-4 noai / noimageai
	if v := noAI(start); v != "" {
		row("noai / noimageai", v+" – nicht standardisiert, nur manche Bots beachten das", "")
	}

	// I1-5 natural-language reservation in terms or legal notice
	sentence, candidate, decided := textReservation(in)
	switch {
	case sentence != "":
		row("Vorbehalt in AGB/Impressum", "gefunden – rechtlich unsicher, wenn er nur im Text steht", sentence)
	case candidate != "":
		row("Vorbehalt in AGB/Impressum", textCandidate, candidate)
	default:
		row("Vorbehalt in AGB/Impressum", "keiner gefunden", "")
	}

	// llms.txt (information only)
	if files.LLMsTxt {
		row("llms.txt", "vorhanden (eine Inhaltsübersicht für KI, kein Vorbehalt)", "")
	} else {
		row("llms.txt", "nicht vorhanden", "")
	}
	row("Bot-Liste Stand", lexicon.AIBotsVersion, "") // I1-8

	// I1-6 summary
	training := 0
	blocked := 0
	for _, b := range bots {
		if b.bot.Purpose == lexicon.BotTraining {
			training++
			if b.state == stBlocked {
				blocked++
			}
		}
	}
	global := tdm || trainNo
	sum := SumNone
	switch {
	case global || (blocked > 0 && blocked == training):
		sum = SumMachine
	case blocked > 0:
		sum = SumInconsistent
	case sentence != "":
		sum = SumTextOnly
	}
	rep.Codes = examples()
	by := rules.DecidedStructural
	if decided {
		by = rules.DecidedDictionary
	}
	return rules.Result{State: rules.Info, DecidedBy: by, NoteDe: summaryDe(sum, blocked, training), Info: rep}, nil
}

// Row values that leave the reservation open (AI-4e: not a clear "kein Vorbehalt").
const (
	robotsUnreachable = "nicht erreichbar – Bots behandeln das unterschiedlich"
	textCandidate     = "möglicher Vorbehalt, bitte selbst prüfen"
)

// Reservation values for the AI assistant (specs/13-ai-assistant.md AI-4e).
const (
	ReservationNone     = "none"     // I1 says clearly "kein Vorbehalt": content may be sent
	ReservationReserved = "reserved" // a reservation in any form
	ReservationUnknown  = "unknown"  // I1 could not decide (e.g. robots.txt not fetched): treat as reserved
)

// Reservation reads an I1 result for the AI assistant. Only a clear "kein Vorbehalt" allows sending (AI-4e).
func Reservation(res rules.Result) string {
	switch {
	case res.State != rules.Info:
		return ReservationUnknown
	case res.NoteDe != summaryDe(SumNone, 0, 0):
		return ReservationReserved
	}
	if res.Info != nil {
		for _, r := range res.Info.Rows {
			if r.ValueDe == textCandidate || r.ValueDe == robotsUnreachable {
				return ReservationUnknown // a possible text reservation or an unread robots.txt is no clear "kein Vorbehalt"
			}
		}
	}
	return ReservationNone
}

func summaryDe(sum string, blocked, training int) string {
	switch sum {
	case SumMachine:
		return "Maschinenlesbarer Vorbehalt: Ihre Seite schließt KI-Training aus."
	case SumInconsistent:
		return fmt.Sprintf("Uneinheitlich: %d von %d bekannten Trainings-Bots sind gesperrt, die übrigen dürfen Ihre Inhalte auslesen.", blocked, training)
	case SumTextOnly:
		return "Nur ein Text-Vorbehalt: Er steht in Ihren Texten, aber nicht maschinenlesbar. Ob das genügt, ist rechtlich offen."
	default:
		return "Kein Vorbehalt: KI-Bots dürfen Ihre Inhalte nach EU-Recht grundsätzlich auslesen, auch für das Training."
	}
}

// robotsState describes the robots.txt and parses it (nil = none or unreachable).
func robotsState(f rules.SiteFiles) (string, *robotstxt.File) {
	switch {
	case f.RobotsStatus == 200:
		return "vorhanden", robotstxt.Parse(f.RobotsTxt)
	case f.RobotsStatus >= 400 && f.RobotsStatus < 500:
		return "nicht vorhanden – alles erlaubt", nil
	default:
		return robotsUnreachable, nil
	}
}

// samplePaths are "/" and the paths of the crawled pages (I1-1: start and a sample product URL).
func samplePaths(pages []rules.Page) []string {
	seen := map[string]bool{"/": true}
	out := []string{"/"}
	for _, p := range pages {
		u, err := url.Parse(p.URL)
		if err != nil || u.Scheme == "file" {
			continue
		}
		if ru := u.RequestURI(); !seen[ru] {
			seen[ru] = true
			out = append(out, ru)
		}
	}
	return out
}

func judgeBot(f *robotstxt.File, b lexicon.AIBot, paths []string) botResult {
	r := botResult{bot: b, state: stAllowed}
	if f == nil {
		return r
	}
	g := f.For(b.Token)
	allowed := 0
	var deciding *robotstxt.Rule
	for _, p := range paths {
		ok, rule := g.Decide(p)
		if ok {
			allowed++
		} else if deciding == nil {
			deciding = rule
		}
	}
	switch {
	case allowed == 0:
		r.state = stBlocked
	case allowed < len(paths):
		r.state = stPartial
	}
	if deciding != nil {
		agent := b.Token
		if !g.Explicit {
			agent = "*"
		}
		r.quote = "User-agent: " + agent + " → " + deciding.Line
	}
	return r
}

// groupLine lists the bots of one purpose by state, e.g. "gesperrt: GPTBot, CCBot; erlaubt: ClaudeBot".
func groupLine(bots []botResult, p lexicon.BotPurpose) (string, string) {
	byState := map[string][]string{}
	var quotes []string
	for _, b := range bots {
		if b.bot.Purpose != p {
			continue
		}
		byState[b.state] = append(byState[b.state], b.bot.Token)
		if b.quote != "" && len(quotes) < 3 {
			quotes = append(quotes, b.quote)
		}
	}
	var parts []string
	for _, st := range []string{stBlocked, stPartial, stAllowed} {
		if len(byState[st]) > 0 {
			parts = append(parts, st+": "+strings.Join(byState[st], ", "))
		}
	}
	return strings.Join(parts, "; "), strings.Join(quotes, "\n")
}

var trainNoRe = regexp.MustCompile(`(?i)\btrain[a-z-]*\s*=\s*n\b`)

// contentUsageTrainNo reports a training opt-out in a Content-Usage value (I1-2), e.g. "train-ai=n" or "/ train-ai=n".
func contentUsageTrainNo(v string) bool { return trainNoRe.MatchString(v) }

type tdmRule struct {
	Location    string `json:"location"`
	Reservation int    `json:"tdm-reservation"`
	Policy      string `json:"tdm-policy"`
}

// tdmReservation reads TDMRep (I1-3): tdmrep.json rules for the start path, the tdm-reservation header or meta.
func tdmReservation(f rules.SiteFiles, start rules.Page) (bool, string) {
	if f.TDMRepStatus == 200 && f.TDMRep != "" {
		var rs []tdmRule
		if json.Unmarshal([]byte(f.TDMRep), &rs) == nil {
			for _, r := range rs {
				if locationCoversRoot(r.Location) {
					q := fmt.Sprintf(`tdmrep.json: "location": %q, "tdm-reservation": %d`, r.Location, r.Reservation)
					if r.Policy != "" {
						q += fmt.Sprintf(`, "tdm-policy": %q`, r.Policy)
					}
					return r.Reservation == 1, q
				}
			}
		}
	}
	if v := strings.TrimSpace(start.Headers["tdm-reservation"]); v != "" {
		return v == "1", "HTTP-Header tdm-reservation: " + v
	}
	if v, ok := metaContent(start, "tdm-reservation"); ok {
		return strings.TrimSpace(v) == "1", `<meta name="tdm-reservation" content="` + v + `">`
	}
	return false, ""
}

func locationCoversRoot(loc string) bool {
	loc = strings.TrimSpace(loc)
	return loc == "" || loc == "*" || loc == "/" || loc == "/*" || strings.HasPrefix("/", strings.TrimSuffix(loc, "*"))
}

func metaContent(p rules.Page, name string) (string, bool) {
	var val string
	found := false
	domutil.Walk(domutil.Parse(p.HTML), func(n *html.Node) bool {
		if found {
			return false
		}
		if domutil.IsElement(n, "meta") {
			if nm, _ := domutil.Attr(n, "name"); strings.EqualFold(strings.TrimSpace(nm), name) {
				val, _ = domutil.Attr(n, "content")
				found = true
			}
			return false
		}
		return true
	})
	return val, found
}

// noAI reads noai/noimageai from the robots meta tag and the X-Robots-Tag header (I1-4).
func noAI(p rules.Page) string {
	src := strings.ToLower(p.Headers["x-robots-tag"])
	if v, ok := metaContent(p, "robots"); ok {
		src += " " + strings.ToLower(v)
	}
	var out []string
	for _, w := range []string{"noai", "noimageai"} {
		if regexp.MustCompile(`\b` + w + `\b`).MatchString(src) {
			out = append(out, w)
		}
	}
	return strings.Join(out, ", ")
}

var sentenceEnd = regexp.MustCompile(`[.!?;]\s+`)

// textReservation searches the legal notice and the terms (I1-5). sentence = a TDM sentence with a reservation
// word (deterministic); candidate = a TDM sentence without one (for the AI fallback, shown as "möglich").
func textReservation(in rules.Input) (sentence, candidate string, decided bool) {
	for _, kind := range []lexicon.Kind{lexicon.Terms, lexicon.LegalNotice} {
		l := legal.FindLinked(in, kind)
		if !l.Loaded {
			continue
		}
		for _, s := range sentenceEnd.Split(legal.ContentText(*l.Page), -1) {
			ls := strings.ToLower(s)
			if !containsAny(ls, lexicon.TDMWords) {
				continue
			}
			decided = true
			if containsAny(ls, lexicon.ReserveWords) {
				return clip(s), "", true
			}
			if candidate == "" {
				candidate = clip(s)
			}
		}
	}
	return "", candidate, decided
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 300 {
		return string(r[:300]) + " …"
	}
	return s
}

// examples are the copyable snippets (I1 "Fix templates"): block training bots only, and a TDMRep file.
func examples() []rules.InfoCode {
	var b strings.Builder
	b.WriteString("# KI-Training ausschließen, Suche und Assistenten weiter erlauben\n")
	for _, bot := range lexicon.AIBots {
		if bot.Purpose == lexicon.BotTraining {
			b.WriteString("User-agent: " + bot.Token + "\n")
		}
	}
	b.WriteString("Disallow: /\n")
	return []rules.InfoCode{
		{TitleDe: "robots.txt: nur Trainings-Bots sperren", Code: b.String(),
			NoteDe: "Ob Sie sperren, entscheiden Sie selbst. Ein Satz in den AGB allein ist rechtlich unsicher (OLG Hamburg 2025, BGH-Entscheidung ausstehend)."},
		{TitleDe: "/.well-known/tdmrep.json: Vorbehalt für die ganze Website (W3C TDMRep)",
			Code:   "[\n  { \"location\": \"/*\", \"tdm-reservation\": 1 }\n]\n",
			NoteDe: "Optional mit \"tdm-policy\": Adresse Ihrer Lizenzbedingungen."},
	}
}
