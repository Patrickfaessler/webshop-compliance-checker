package assistant

import (
	"sync"
	"time"
)

// DailyBudget allows Limit calls per calendar day (UTC) for the whole server (AI-4d).
type DailyBudget struct {
	Limit int
	Now   func() time.Time // nil = time.Now

	mu   sync.Mutex
	day  string
	used int
}

// Take implements Budget.
func (b *DailyBudget) Take() bool {
	now := time.Now
	if b.Now != nil {
		now = b.Now
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if d := now().UTC().Format("2006-01-02"); d != b.day {
		b.day, b.used = d, 0
	}
	if b.used >= b.Limit {
		return false
	}
	b.used++
	return true
}
