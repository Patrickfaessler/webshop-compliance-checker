// Package scan holds the scan model and its storage. No user data exists (ADR-1).
// Spec: specs/07-architecture.md (data model), F11 (30-day expiry).
package scan

import (
	"crypto/rand"
	"encoding/base64"
	"net/url"
	"strings"
	"sync"
	"time"

	"compliancechecker/internal/assistant"
	"compliancechecker/internal/rules"
)

// DisclaimerDe must appear on report, detail view and PDF (N3, specs/01-legal-scope.md).
const DisclaimerDe = "Automatische Prüfungen erfassen nur einen Teil möglicher Probleme und ersetzen keine Rechtsberatung. Geprüft wurde auf EU-Ebene; nationale Zusatzpflichten sind nicht enthalten."

// Retention is how long a scan stays readable after it was created (F11, N4, ADR-6: in memory only).
const Retention = time.Hour

type Status string

const (
	Queued     Status = "queued"
	Running    Status = "running"
	Done       Status = "done"
	Incomplete Status = "incomplete"
	Failed     Status = "failed"
	Blocked    Status = "blocked" // the site does not allow a scan (C-6a, C-6e, C-BOT); ErrorDe says why
)

type RuleResult struct {
	RuleID        string
	State         rules.State
	DecidedBy     rules.DecidedBy
	PagesAffected int
	NoteDe        string            // A5-7
	Info          *rules.InfoReport // information checks (S-5, I1); memory only, not in the PostgreSQL store
}

type Finding struct {
	ID        string
	RuleID    string
	Severity  rules.Severity
	URL       string
	Selector  string
	Snippet   string
	Evidence  string
	Sub       string // sub-rule, e.g. "skipped-level"
	SummaryDe string
	// Fix and ExplanationDe come from the rule (F8). Not persisted by the PostgreSQL store.
	Fix           *rules.Fix
	ExplanationDe string
	// Position and Box locate the element on the page screenshot (specs/11-report.md RP-3).
	// Position is "" when the page was not captured. Not persisted by the PostgreSQL store.
	Position string
	Box      *Box
	AfterBox *Box // FX-1c: the element on Shot.AfterImage; nil = no visual preview
	// Group is the ID of the group leader when the same element was found on several pages (RP-14); "" = alone.
	Group string
}

// Box is a rectangle in CSS px of a page screenshot.
type Box struct {
	X, Y, Width, Height float64
}

// Shot is the screenshot of one page with findings (RP-1, RP-2). Kept in memory with the scan only (ADR-6, ADR-7).
type Shot struct {
	URL           string
	Image         []byte // JPEG
	Width         int    // CSS px
	Height        int
	ViewportWidth int
	Truncated     bool   // page was longer than the height limit
	AfterImage    []byte // FX-1c: the page with the fix previews applied (same size); nil = none
}

type Scan struct {
	ID             string
	Host           string
	TargetKey      string // scheme://host/path of the start URL, the key of the cooldown (C-RL)
	StartURL       string
	Areas          []string
	Status         Status
	PagesDone      int
	PagesTotal     int
	Score          *int // nil = not computable
	ErrorDe        string
	PreviousScanID string
	RuleResults    []RuleResult
	Findings       []Finding
	Shots          []Shot // screenshots for the visual report (RP-1); memory only
	// A5 keyboard probe (specs/rules/A5-keyboard.md): mode, Tab limit and the pages that got a keyboard result.
	KeyboardAllPages   bool
	KeyboardMaxPresses int
	KeyboardPages      []string
	// AI assistant (specs/13-ai-assistant.md): requested for this scan (AI-4a) and its hints (AI-3b); memory only.
	AIAssistant bool
	AI          *assistant.Report
	// What the crawl found out about the site (C-6). Memory only, not in the PostgreSQL store.
	ShopSystem  string   // "" = unknown (C-6f)
	IsShop      bool     // shop signals found (C-6d)
	ScannedHost string   // host actually scanned after a same-site redirect (C-6e); "" = Host
	NotesDe     []string // German hints about the crawl, shown at the top of the report
	CreatedAt   time.Time
	FinishedAt  time.Time
	ExpiresAt   time.Time
}

// NewID returns a random 128-bit URL-safe id (F11).
func NewID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Store keeps scans: in memory by default (ADR-6), PostgreSQL optionally (ADR-5).
type Store interface {
	Create(s Scan) error
	Get(id string) (Scan, bool)
	// Update applies fn to the stored scan; false if it does not exist.
	Update(id string, fn func(*Scan)) bool
	// LatestForTarget returns the newest non-failed scan with this TargetKey created at or after since (C-RL).
	LatestForTarget(key string, since time.Time) (Scan, bool)
}

// MemoryStore is an in-memory Store used until PostgreSQL is wired in and by tests.
type MemoryStore struct {
	mu    sync.Mutex
	Now   func() time.Time
	scans map[string]Scan
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{Now: time.Now, scans: map[string]Scan{}}
}

func (m *MemoryStore) Create(s Scan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scans[s.ID] = s
	return nil
}

func (m *MemoryStore) Get(id string) (Scan, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scans[id]
	if !ok {
		return Scan{}, false
	}
	if !s.ExpiresAt.IsZero() && !m.Now().Before(s.ExpiresAt) {
		delete(m.scans, id)
		return Scan{}, false
	}
	return s, true
}

func (m *MemoryStore) Update(id string, fn func(*Scan)) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scans[id]
	if !ok {
		return false
	}
	fn(&s)
	m.scans[id] = s
	return true
}

// Purge removes expired scans from memory and returns how many were removed (N4, ADR-6).
func (m *MemoryStore) Purge() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	now, n := m.Now(), 0
	for id, s := range m.scans {
		if !s.ExpiresAt.IsZero() && !now.Before(s.ExpiresAt) {
			delete(m.scans, id)
			n++
		}
	}
	return n
}

func (m *MemoryStore) LatestForTarget(key string, since time.Time) (Scan, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var best Scan
	found := false
	for _, s := range m.scans {
		if s.TargetKey != key || s.Status == Failed || s.CreatedAt.Before(since) {
			continue
		}
		if !found || s.CreatedAt.After(best.CreatedAt) {
			best, found = s, true
		}
	}
	return best, found
}

// TargetKey normalises a start URL for the cooldown (C-RL): lower-case scheme and host, path with a
// trailing slash trimmed (empty path = "/"), query and fragment dropped. Several shops can share one
// host, so the key includes the path.
func TargetKey(u *url.URL) string {
	p := strings.TrimSuffix(u.EscapedPath(), "/")
	if p == "" {
		p = "/"
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + p
}
