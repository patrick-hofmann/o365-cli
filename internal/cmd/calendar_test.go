package cmd

import (
	"testing"
	"time"

	"github.com/patrick-hofmann/o365-cli/v2/internal/calendar"
)

func TestEventDayKeepsAllDayDateWestOfUTC(t *testing.T) {
	orig := time.Local
	time.Local = time.FixedZone("PST", -8*3600)
	defer func() { time.Local = orig }()

	start := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	if got := eventDay(calendar.Event{Start: start, IsAllDay: true}).Format("2006-01-02"); got != "2026-12-15" {
		t.Errorf("all-day: got %s, want 2026-12-15", got)
	}
	if got := eventDay(calendar.Event{Start: start}).Format("2006-01-02"); got != "2026-12-14" {
		t.Errorf("timed: got %s, want 2026-12-14", got)
	}
}
