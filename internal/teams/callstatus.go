package teams

import (
	"fmt"
	"net/url"
	"time"
)

// CallStatus is what a chat's message history says about its newest call.
// Confirmed is always false: history shows posted events, not the live call, so Status is inferred.
type CallStatus struct {
	ChatID string `json:"chatId"`
	// Status is "ended", "possibly_active" (a start without a matching end), "none" (the whole history has no call)
	// or "unknown" (no call event in the scanned messages, but older history was not read).
	Status       string     `json:"status"`
	Confirmed    bool       `json:"confirmed"`
	CallID       string     `json:"callId,omitempty"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	EndedAt      *time.Time `json:"endedAt,omitempty"`
	EvidenceTime *time.Time `json:"evidenceTime,omitempty"`
	Scanned      int        `json:"scanned"`
	// HistoryComplete is true when the scan reached the chat's first message.
	HistoryComplete bool   `json:"historyComplete"`
	Reason          string `json:"reason"`
	// Participants is always null: the history holds no live roster, so an empty list would claim an empty call.
	Participants []string `json:"participants"`
}

type callEvent struct {
	ID              string    `json:"id"`
	MessageType     string    `json:"messageType"`
	CreatedDateTime time.Time `json:"createdDateTime"`
	EventDetail     *struct {
		Type   string `json:"@odata.type"`
		CallID string `json:"callId"`
	} `json:"eventDetail"`
}

const (
	callStarted = "#microsoft.graph.callStartedEventMessageDetail"
	callEnded   = "#microsoft.graph.callEndedEventMessageDetail"
)

// CallStatus reads the newest limit messages of a chat and infers the state of its newest call
// from the call start and end system events, matched by callId across pages.
func (c *Client) CallStatus(chatID string, limit int) (*CallStatus, error) {
	raw, err := list[callEvent](c, fmt.Sprintf("/me/chats/%s/messages?$orderby=createdDateTime%%20desc&$top=%d", url.PathEscape(chatID), pageSize(limit)), limit)
	if err != nil {
		return nil, err
	}
	return inferCallStatus(chatID, raw, len(raw) < limit), nil
}

// inferCallStatus takes events newest first; complete says whether they reach the start of the chat.
func inferCallStatus(chatID string, events []callEvent, complete bool) *CallStatus {
	s := &CallStatus{ChatID: chatID, Scanned: len(events), HistoryComplete: complete}
	started, ended := map[string]time.Time{}, map[string]time.Time{}
	var found bool
	for i := range events {
		e := &events[i]
		if e.EventDetail == nil || (e.EventDetail.Type != callStarted && e.EventDetail.Type != callEnded) {
			continue
		}
		found = true
		m := started
		if e.EventDetail.Type == callEnded {
			m = ended
		}
		if _, seen := m[e.EventDetail.CallID]; !seen {
			m[e.EventDetail.CallID] = e.CreatedDateTime
		}
	}
	if !found {
		if complete {
			s.Status, s.Reason = "none", "the chat history has no call start or end event"
		} else {
			s.Status, s.Reason = "unknown", fmt.Sprintf("no call event in the newest %d messages; raise --limit to read older history", len(events))
		}
		return s
	}
	// A call is ranked by its start, so a late end of an older call cannot end a newer one. A call whose start is
	// not in the scan (beyond --limit or never posted) is ranked by its end, but only while every scanned start has
	// its end: its late end must not outrank the unmatched start of a possibly running call.
	open := false
	for id := range started {
		if _, ok := ended[id]; !ok {
			open = true
		}
	}
	var newestAt time.Time
	picked := false
	pick := func(id string, at time.Time) {
		if !picked || at.After(newestAt) {
			s.CallID, newestAt, picked = id, at, true
		}
	}
	for id, at := range started {
		pick(id, at)
	}
	for id, at := range ended {
		if _, ok := started[id]; !ok && !open {
			pick(id, at)
		}
	}
	if t, ok := started[s.CallID]; ok {
		s.StartedAt = &t
	}
	if t, ok := ended[s.CallID]; ok {
		// An end with the same callId wins even when it was posted before its start (out-of-order events).
		s.Status, s.EndedAt, s.EvidenceTime = "ended", &t, &t
		s.Reason = "the newest call has an end event"
		return s
	}
	s.Status, s.EvidenceTime = "possibly_active", s.StartedAt
	s.Reason = "the newest call has a start event but no end event yet; Graph may post the end late or not at all, so this cannot confirm a live call"
	return s
}
