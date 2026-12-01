package assistant

import (
	"context"
	"embed"
	"encoding/json"
	"strings"

	"compliancechecker/internal/llm"
	"compliancechecker/internal/rules"
)

//go:embed prompts/*.txt
var promptFS embed.FS

// checks in run order, with the German reason when the base page is missing (AI-1a).
var checks = []struct {
	id, prompt, noPageDe string
	legal                bool
}{
	{CheckA2, "ai-a2", "", false},
	{CheckA3, "ai-a3", "", false},
	{CheckA7, "ai-a7", "", false},
	{CheckR1, "ai-r1", "Keine Impressumsseite gefunden.", true},
	{CheckR2, "ai-r2", "Keine Datenschutzerklärung gefunden.", true},
	{CheckR5, "ai-r5", "Keine AGB oder Widerrufsbelehrung gefunden.", true},
}

// Schema is the JSON schema of every answer (AI-2, D-4).
const Schema = `{"type":"object","required":["hints"],"properties":{"hints":{"type":"array","items":{"type":"object",` +
	`"required":["item","verdict","quote","reason_de"],"properties":{"item":{"type":"string"},` +
	`"verdict":{"type":"string","enum":["ok","doubtful","mismatch"]},"quote":{"type":"string"},` +
	`"reason_de":{"type":"string"},"suggestion_de":{"type":"string"},` +
	`"missing":{"type":"array","items":{"type":"string"}}}}}}}`

const maxReason = 200

// Run asks the model about the collected items and returns the hints. c == nil means no API key (AI-4b).
// It gets no rule results and returns a separate report, so results, findings and score stay as they are (AI-3a).
func Run(ctx context.Context, in rules.Input, c llm.Client, opt Options) Report {
	switch {
	case c == nil:
		return Report{Status: StatusSkipped, NoteDe: NoteNoKey}
	case opt.Reserved:
		return Report{Status: StatusSkipped, NoteDe: NoteReserved}
	}
	items, beyond := Collect(in, opt.Images)

	var rep Report
	ran, failed, budgetOut := 0, 0, false
	for _, ch := range checks {
		st := CheckStatus{Check: ch.id, Beyond: beyond[ch.id]}
		var send []Item
		for _, it := range items {
			if it.Check != ch.id {
				continue
			}
			if ch.id == CheckA2 && it.Image == nil {
				st.NotChecked++
				continue
			}
			send = append(send, it)
		}
		switch {
		case ch.legal && len(send) == 0:
			st.SkippedDe = ch.noPageDe
		case len(send) == 0:
		case budgetOut:
			st.SkippedDe = NoteBudget
		case ctx.Err() != nil: // AI-4c: out of time
			st.NotChecked += len(send)
		default:
			hints, sent, unquoted, ok, out := ask(ctx, c, opt.Budget, ch.id, ch.prompt, send)
			if out {
				budgetOut = true
				st.SkippedDe = NoteBudget
				break
			}
			ran++
			st.Sent, st.Unquoted = sent, unquoted
			if !ok {
				failed++
				st.Error = true
				break
			}
			rep.Hints = append(rep.Hints, hints...)
		}
		rep.Checks = append(rep.Checks, st)
	}

	switch {
	case ran == 0 && budgetOut:
		rep.Status = StatusSkipped
	case ran > 0 && failed == ran:
		rep.Status = StatusError
	default:
		rep.Status = StatusDone
	}
	if budgetOut {
		rep.NoteDe = NoteBudget
	}
	return rep
}

type dataItem struct {
	ID      string            `json:"id"`
	Text    string            `json:"text"`
	Context map[string]string `json:"context,omitempty"`
}

type modelAnswer struct {
	Item         string   `json:"item"`
	Verdict      string   `json:"verdict"`
	Quote        string   `json:"quote"`
	ReasonDe     string   `json:"reason_de"`
	SuggestionDe string   `json:"suggestion_de"`
	Missing      []string `json:"missing"`
}

// ask sends one check (AI-6a). Invalid JSON gets one retry (D-4). out = the daily budget stopped it before any answer.
func ask(ctx context.Context, c llm.Client, b Budget, check, prompt string, send []Item) (hints []Hint, sent, unquoted int, ok, out bool) {
	req := request(prompt, send)
	var (
		ans   []modelAnswer
		model string
	)
	for attempt := 0; attempt < 2 && !ok; attempt++ {
		if b != nil && !b.Take() {
			if attempt == 0 {
				return nil, 0, 0, false, true
			}
			break
		}
		resp, err := c.Complete(ctx, req)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			continue
		}
		ans, ok = parse(resp.Text)
		model = resp.Model
	}
	sent = len(send)
	if !ok {
		return nil, sent, 0, false, false
	}

	byID := map[string]Item{}
	for _, it := range send {
		byID[it.ID] = it
	}
	done := map[string]bool{}
	for _, a := range ans {
		it, known := byID[a.Item]
		if !known || done[a.Item] || !validVerdict(a.Verdict) {
			continue
		}
		q := collapse(a.Quote)
		if q == "" || !strings.Contains(collapse(it.Text), q) { // AI-2b, D-5
			unquoted++
			continue
		}
		done[a.Item] = true
		h := Hint{
			Check: check, ItemID: it.ID, PageURL: it.PageURL, Selector: it.Selector, Verdict: a.Verdict, Quote: q,
			ReasonDe: cut(collapse(a.ReasonDe), maxReason), Model: model, PromptVersion: req.PromptVersion,
		}
		if !strings.HasPrefix(check, "AI-R") {
			h.Text = it.Text
			if a.Verdict != VerdictOK {
				h.SuggestionDe = cut(collapse(a.SuggestionDe), maxReason)
			}
		} else if a.Verdict != VerdictOK {
			h.Missing = a.Missing
		}
		hints = append(hints, h)
	}
	return hints, sent, unquoted, true, false
}

func validVerdict(v string) bool {
	return v == VerdictOK || v == VerdictDoubtful || v == VerdictMismatch
}

// request builds the call: our instructions in System, page content as JSON data (AI-5b).
func request(prompt string, send []Item) llm.Request {
	common, _ := promptFS.ReadFile("prompts/common.txt")
	task, _ := promptFS.ReadFile("prompts/" + prompt + ".txt")
	d := struct {
		Items []dataItem `json:"items"`
	}{}
	req := llm.Request{
		PromptVersion: prompt + "/" + PromptVersion,
		System:        string(common) + "\n" + string(task),
		Schema:        Schema,
	}
	for _, it := range send {
		d.Items = append(d.Items, dataItem{ID: it.ID, Text: it.Text, Context: it.Context})
		if it.Image != nil {
			req.Images = append(req.Images, llm.Image{ID: it.ID, MediaType: "image/jpeg", Data: it.Image})
		}
	}
	data, _ := json.Marshal(d)
	req.Data = string(data)
	return req
}

// parse reads {"hints":[…]}, also inside a ```json fence.
func parse(text string) ([]modelAnswer, bool) {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "{"); i >= 0 {
		if j := strings.LastIndex(t, "}"); j > i {
			t = t[i : j+1]
		}
	}
	var out struct {
		Hints *[]modelAnswer `json:"hints"`
	}
	if err := json.Unmarshal([]byte(t), &out); err != nil || out.Hints == nil {
		return nil, false
	}
	return *out.Hints, true
}
