package calendar

import (
	"testing"
	"time"
)

func TestToGraphDateTimeSendsUTC(t *testing.T) {
	cases := map[string]time.Time{
		"offset": mustParse(t, "2026-12-15T08:00:00+01:00"),
		"utc":    mustParse(t, "2026-12-15T07:00:00Z"),
		"local":  time.Date(2026, 12, 15, 8, 0, 0, 0, time.FixedZone("CET", 3600)),
	}
	for name, in := range cases {
		got := toGraphDateTime(in)
		if got.DateTime != "2026-12-15T07:00:00" || got.TimeZone != "UTC" {
			t.Errorf("%s: got %+v, want 2026-12-15T07:00:00 UTC", name, got)
		}
	}
}

func mustParse(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
