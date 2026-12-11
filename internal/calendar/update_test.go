package calendar

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type captureTransport struct{ body []byte }

func (c *captureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.body, _ = io.ReadAll(r.Body)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"x"}`)), Header: http.Header{}}, nil
}

func TestUpdateEventAllDaySendsUTCMidnight(t *testing.T) {
	tr := &captureTransport{}
	c := NewClient("token")
	c.HttpClient = &http.Client{Transport: tr}
	east := time.FixedZone("CET", 3600)
	start, end := time.Date(2026, 12, 20, 0, 0, 0, 0, east), time.Date(2026, 12, 21, 0, 0, 0, 0, east)

	if _, err := c.UpdateEvent("id", UpdateEventOptions{Start: &start, End: &end, IsAllDay: true}); err != nil {
		t.Fatal(err)
	}
	var got map[string]GraphDateTimeTimeZone
	_ = json.Unmarshal(tr.body, &got)
	if got["start"].DateTime != "2026-12-20T00:00:00" || got["end"].DateTime != "2026-12-21T00:00:00" || got["start"].TimeZone != "UTC" {
		t.Errorf("got %s, want UTC midnight of 2026-12-20/21", tr.body)
	}
}

// An all-day event read back in the mailbox zone keeps its day when resent as the unchanged boundary.
func TestAllDayBoundaryFromMailboxZoneKeepsDay(t *testing.T) {
	end := parseGraphDateTime(GraphDateTimeTimeZone{DateTime: "2026-12-21T00:00:00.0000000", TimeZone: "W. Europe Standard Time"})
	if got := toGraphDate(end); got.DateTime != "2026-12-21T00:00:00" || got.TimeZone != "UTC" {
		t.Errorf("got %+v, want UTC midnight of 2026-12-21", got)
	}
}
