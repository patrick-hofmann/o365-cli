package calendar

import (
	"testing"
	"time"
)

func TestToGraphDateTimeOffsetTime(t *testing.T) {
	for _, in := range []string{"2026-12-15T08:00:00+01:00", "2026-12-15T09:00:00+02:00", "2026-12-15T07:00:00Z"} {
		ts, err := time.Parse(time.RFC3339, in)
		if err != nil {
			t.Fatal(err)
		}
		got := toGraphDateTime(ts)
		if got.TimeZone != "UTC" || got.DateTime != "2026-12-15T07:00:00" {
			t.Errorf("%s: got %+v, want 2026-12-15T07:00:00 UTC", in, got)
		}
	}
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no tzdata")
	}
	got := toGraphDateTime(time.Date(2026, 12, 15, 8, 0, 0, 0, berlin))
	if got.TimeZone != "Europe/Berlin" || got.DateTime != "2026-12-15T08:00:00" {
		t.Errorf("IANA zone: got %+v", got)
	}
}

func TestToGraphDateAllDayKeepsLocalDay(t *testing.T) {
	east := time.FixedZone("CET", 3600)
	for _, ts := range []time.Time{time.Date(2026, 12, 15, 0, 0, 0, 0, east), time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)} {
		got := toGraphDate(ts)
		if got.TimeZone != "UTC" || got.DateTime != "2026-12-15T00:00:00" {
			t.Errorf("%v: got %+v, want 2026-12-15T00:00:00 UTC", ts, got)
		}
	}
}
