package assistant

import (
	"testing"
	"time"
)

// Spec: AI-4d
func TestDailyBudget(t *testing.T) {
	now := time.Date(2026, 12, 1, 23, 0, 0, 0, time.UTC)
	b := &DailyBudget{Limit: 2, Now: func() time.Time { return now }}
	if !b.Take() || !b.Take() || b.Take() {
		t.Error("limit 2 not kept")
	}
	now = now.Add(2 * time.Hour)
	if !b.Take() {
		t.Error("budget not reset on the next day")
	}
}
