// Package assistant is the AI assistant: hints on what fixed rules cannot judge. It never changes rule results,
// findings or the score (AI-3). Spec: specs/13-ai-assistant.md.
package assistant

// Checks (AI-1).
const (
	CheckA2 = "AI-A2"
	CheckA3 = "AI-A3"
	CheckA7 = "AI-A7"
	CheckR1 = "AI-R1"
	CheckR2 = "AI-R2"
	CheckR5 = "AI-R5"
)

// Verdicts (AI-2a).
const (
	VerdictOK       = "ok"
	VerdictDoubtful = "doubtful"
	VerdictMismatch = "mismatch"
)

// Report statuses.
const (
	StatusRunning = "running" // the scan is finished, the hints are still being made (AI-4c)
	StatusDone    = "done"
	StatusSkipped = "skipped"
	StatusError   = "error"
)

// Caps per scan (AI-1c).
const (
	MaxItems      = 20
	MaxPageChars  = 4000
	MaxImageSide  = 512
	PromptVersion = "v1"
)

// Item is one thing the model is asked about.
type Item struct {
	ID       string // "a2-1", "r1-1"
	Check    string
	PageURL  string
	Selector string
	Snippet  string            // opening tag of the element (A2), for the RP-3a match of the crop (AI-5c)
	RawAlt   string            // the alt attribute as in the page (A2), matched exactly on the re-rendered page (AI-5c)
	Text     string            // what is judged: alt text, label, accessible name, page text
	Context  map[string]string // extra facts, e.g. "type", "name", "href", "title"
	Image    []byte            // JPEG for AI-A2
}

// Hint is one answer that passed the evidence check (AI-2b).
type Hint struct {
	Check         string
	ItemID        string
	PageURL       string
	Selector      string
	Text          string
	Verdict       string
	Quote         string
	ReasonDe      string
	SuggestionDe  string
	Missing       []string
	Model         string
	PromptVersion string
}

// CheckStatus is what happened to one check.
type CheckStatus struct {
	Check      string
	Checked    int    // items with a usable answer: a hint or an answer dropped for its quote (AI-2e)
	Beyond     int    // items over the cap, not sent (AI-1c)
	NotChecked int    // no picture, no answer for the item (AI-2e) or out of time (AI-4c)
	Unquoted   int    // answers dropped because their quote is not in the sent text (AI-2b)
	SkippedDe  string // why the check did not run, e.g. no legal-notice page (AI-1a)
	Error      bool   // invalid answer twice or call failed (AI-T5)
}

// Report is the assistant's whole output for a scan (AI-3b).
type Report struct {
	Status string
	NoteDe string
	Hints  []Hint
	Checks []CheckStatus
}

// ImageFunc returns the JPEG of the element on the page, at most MaxImageSide px long side; nil = none.
type ImageFunc func(pageURL, selector string) []byte

// Budget is the global daily call budget (AI-4d). Take reports whether one more call is allowed.
type Budget interface {
	Take() bool
}

// Options configure a run.
type Options struct {
	Images             ImageFunc
	Budget             Budget   // nil = unlimited
	Areas              []string // the scan's areas (AI-1d); nil = all
	Reserved           bool     // the site reserves text and data mining: send nothing (AI-4e)
	ReservationUnknown bool     // I1 could not decide: send nothing either (AI-4e, unknown → do not send)
}

// German notes.
const (
	NoteNoKey    = "KI-Assistent ist auf diesem Server nicht eingerichtet."
	NoteReserved = "KI-Auswertung wegen Nutzungsvorbehalt nicht verwendet."
	// NoteReservationUnknown: I1 could not decide (AI-4e).
	NoteReservationUnknown = "KI-Auswertung nicht verwendet, weil ein Nutzungsvorbehalt nicht ausgeschlossen werden konnte."
	NoteRunning            = "KI-Hinweise werden erstellt …"
	NoteInterrupted        = "KI-Hinweise wurden nicht fertig, weil der Server neu gestartet wurde."
	NoteBudget             = "KI-Kontingent für heute aufgebraucht."
	DisclaimerDe           = "KI-Hinweis – kann falsch sein, bitte selbst prüfen."
)
