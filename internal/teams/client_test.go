package teams

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type fakeGraph map[string]string

func (f fakeGraph) RoundTrip(r *http.Request) (*http.Response, error) {
	query, _ := url.QueryUnescape(r.URL.RawQuery)
	body, ok := f[r.URL.Path+"?"+query]
	if !ok {
		body, ok = f[r.URL.Path]
	}
	status := http.StatusOK
	if !ok {
		status, body = http.StatusNotFound, "{}"
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func newFake(f fakeGraph) *Client {
	c := NewClient("token")
	c.HttpClient.Transport = f
	return c
}

func TestHTMLToText(t *testing.T) {
	got := HTMLToText(`<p>Hi &amp; hello<br>next&nbsp;line</p><div><at id="0">Anna</at></div>`)
	if want := "Hi & hello\nnext line\nAnna"; got != want {
		t.Errorf("HTMLToText = %q, want %q", got, want)
	}
}

func TestListChatsAndMessages(t *testing.T) {
	c := newFake(fakeGraph{
		"/v1.0/me/chats": `{"value":[{"id":"19:a","topic":null,"chatType":"oneOnOne","members":[{"displayName":"Anna"},{"displayName":"Ben"}],"lastMessagePreview":{"createdDateTime":"2026-11-27T10:00:00Z"}}]}`,
		"/v1.0/me/chats/19:a/messages": `{"value":[
			{"id":"2","messageType":"message","createdDateTime":"2026-11-27T10:00:00Z","from":{"user":{"displayName":"Anna"}},"body":{"contentType":"html","content":"<p>Hallo</p><attachment id=\"x\"></attachment>"},"attachments":[{"name":"a.pdf"}]},
			{"id":"1","messageType":"systemEventMessage","createdDateTime":"2026-11-27T09:00:00Z","from":null,"body":{"contentType":"html","content":"<systemEventMessage/>"}}]}`,
	})
	chats, err := c.ListChats(5)
	if err != nil || len(chats) != 1 || strings.Join(chats[0].Members, ",") != "Anna,Ben" || chats[0].LastMessageTime == nil {
		t.Fatalf("ListChats = %+v, %v", chats, err)
	}
	msgs, err := c.ListMessages("19:a", 5)
	if err != nil || len(msgs) != 1 || msgs[0].Sender != "Anna" || msgs[0].Text != "Hallo" || strings.Join(msgs[0].Attachments, ",") != "a.pdf" {
		t.Fatalf("ListMessages = %+v, %v", msgs, err)
	}
}

func TestListChannelMessages(t *testing.T) {
	c := newFake(fakeGraph{
		"/v1.0/teams/t1/channels/19:c@thread.tacv2/messages": `{"value":[
			{"id":"2","messageType":"message","createdDateTime":"2026-11-27T10:00:00Z","from":{"user":{"displayName":"Anna"}},"body":{"contentType":"html","content":"<p>Release&nbsp;today</p>"},"replies":[{"id":"3"},{"id":"4"}]},
			{"id":"1","messageType":"systemEventMessage","createdDateTime":"2026-11-27T09:00:00Z","body":{"contentType":"html","content":"<systemEventMessage/>"}}]}`,
	})
	msgs, err := c.ListChannelMessages("t1", "19:c@thread.tacv2", 5)
	if err != nil || len(msgs) != 1 || msgs[0].Sender != "Anna" || msgs[0].Text != "Release today" || msgs[0].Replies != 2 {
		t.Fatalf("ListChannelMessages = %+v, %v", msgs, err)
	}
}

type recorder struct{ method, path, body string }

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(req.Body)
	r.method, r.path, r.body = req.Method, req.URL.EscapedPath(), string(b)
	return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(`{"id":"171","webUrl":"https://teams.microsoft.com/l/message/171"}`)), Header: http.Header{}}, nil
}

func TestSendMessage(t *testing.T) {
	for _, tc := range []struct{ chat, team, channel, path string }{
		{"19:a@thread.v2", "", "", "/v1.0/chats/19:a@thread.v2/messages"},
		{"", "t/1", "19:c@thread.tacv2", "/v1.0/teams/t%2F1/channels/19:c@thread.tacv2/messages"},
	} {
		rec := &recorder{}
		c := NewClient("token")
		c.HttpClient.Transport = rec
		sent, err := c.SendMessage(tc.chat, tc.team, tc.channel, "<b>hi</b> & bye")
		if err != nil {
			t.Fatal(err)
		}
		if rec.method != "POST" || rec.path != tc.path {
			t.Errorf("request = %s %s, want POST %s", rec.method, rec.path, tc.path)
		}
		var got struct {
			Body struct{ ContentType, Content string }
		}
		if err := json.Unmarshal([]byte(rec.body), &got); err != nil || got.Body.ContentType != "text" || got.Body.Content != "<b>hi</b> & bye" {
			t.Errorf("body = %s, want the text unchanged with contentType text", rec.body)
		}
		if sent.ID != "171" || sent.WebURL != "https://teams.microsoft.com/l/message/171" {
			t.Errorf("sent = %+v", sent)
		}
	}
}

func TestOneOnOneChat(t *testing.T) {
	rec := &recorder{}
	c := NewClient("token")
	c.HttpClient.Transport = rec
	id, err := c.OneOnOneChat("me@example.com", "you@example.com")
	if err != nil || id != "171" {
		t.Fatalf("id, err = %q, %v", id, err)
	}
	if rec.method != "POST" || rec.path != "/v1.0/chats" {
		t.Errorf("request = %s %s, want POST /v1.0/chats", rec.method, rec.path)
	}
	for _, want := range []string{`"chatType":"oneOnOne"`, `users('me@example.com')`, `users('you@example.com')`} {
		if !strings.Contains(rec.body, want) {
			t.Errorf("body %s lacks %s", rec.body, want)
		}
	}
	if _, err := newFake(fakeGraph{}).OneOnOneChat("me@example.com", "nobody@example.com"); err == nil || !strings.Contains(err.Error(), "nothing was sent") {
		t.Errorf("unknown user: err = %v, want an error saying nothing was sent", err)
	}
}

func TestPresence(t *testing.T) {
	c := newFake(fakeGraph{
		"/v1.0/users/anna@example.com": `{"id":"A1","displayName":"Anna","mail":"anna@example.com"}`,
		"/v1.0/users?$filter=mail eq 'dora@example.com'&$select=id,displayName,mail": `{"value":[{"id":"d4","displayName":"Dora"}]}`,
		"/v1.0/users": `{"value":[]}`,
		"/v1.0/chats/19:g@thread.v2/members": `{"value":[
			{"userId":"a1","displayName":"Anna","email":"anna@example.com"},
			{"userId":"b2","displayName":"Ben","email":"ben@example.com"},
			{"userId":null,"displayName":"Guest","email":null},
			{"userId":"c3","displayName":"Cleo","email":"cleo@example.com"}]}`,
		"/v1.0/communications/getPresencesByUserId": `{"value":[
			{"id":"a1","availability":"Busy","activity":"InACall"},
			{"id":"b2","availability":"Offline","activity":"Offline"},
			{"id":"d4","availability":"Away","activity":"Away"}]}`,
	})
	byMail, err := c.UserPresence([]string{"dora@example.com"})
	if err != nil || len(byMail) != 1 || byMail[0].Name != "Dora" || byMail[0].Availability != "Away" {
		t.Fatalf("UserPresence by mail differing from the UPN = %+v, %v", byMail, err)
	}
	single, err := c.UserPresence([]string{"anna@example.com"})
	if err != nil || len(single) != 1 || single[0].Name != "Anna" || single[0].Availability != "Busy" || single[0].Activity != "InACall" || single[0].Error != "" {
		t.Fatalf("UserPresence = %+v, %v", single, err)
	}
	partial, err := c.UserPresence([]string{"anna@example.com", "nobody@example.com"})
	if err != nil || len(partial) != 2 || partial[0].Availability != "Busy" || partial[1].Availability != "Unknown" || partial[1].Error == "" {
		t.Fatalf("UserPresence with an unknown user = %+v, %v", partial, err)
	}
	group, err := c.ChatPresence("19:g@thread.v2")
	if err != nil || len(group) != 4 {
		t.Fatalf("ChatPresence = %+v, %v", group, err)
	}
	for i, want := range []struct {
		availability string
		failed       bool
	}{{"Busy", false}, {"Offline", false}, {"Unknown", true}, {"Unknown", true}} {
		if group[i].Availability != want.availability || (group[i].Error != "") != want.failed {
			t.Errorf("member %d = %+v, want availability %s, error %v", i, group[i], want.availability, want.failed)
		}
	}
}

func TestCallStatus(t *testing.T) {
	ev := func(id, typ, call, at string) string {
		return `{"id":"` + id + `","messageType":"systemEventMessage","createdDateTime":"` + at + `","eventDetail":{"@odata.type":"#microsoft.graph.` + typ + `","callId":"` + call + `"}}`
	}
	msg := `{"id":"m","messageType":"message","createdDateTime":"2026-12-16T09:30:00Z","eventDetail":null}`
	start, end := "callStartedEventMessageDetail", "callEndedEventMessageDetail"
	for _, tc := range []struct {
		name, page1, page2, status, call string
		limit                            int
		complete                         bool
	}{
		// Consecutive calls: B started after A ended; the end of A must not end B.
		{"second call running", ev("4", start, "B", "2026-12-16T09:00:00Z") + "," + ev("3", end, "A", "2026-12-16T08:30:00Z"), ev("2", start, "A", "2026-12-16T08:00:00Z"), "possibly_active", "B", 10, true},
		// A's end is posted late, after B started; B is still the newest call.
		{"late end of older call", ev("4", end, "A", "2026-12-16T09:05:00Z") + "," + ev("3", start, "B", "2026-12-16T09:00:00Z"), ev("2", start, "A", "2026-12-16T08:00:00Z"), "possibly_active", "B", 10, true},
		// A's start lies beyond --limit; its late end must still not end the running call B.
		{"late end, older start cut", ev("4", end, "A", "2026-12-16T09:05:00Z") + "," + ev("3", start, "B", "2026-12-16T09:00:00Z"), ev("2", start, "A", "2026-12-16T08:00:00Z"), "possibly_active", "B", 2, false},
		// B's start was never posted; B ended after the complete call A, so B is the newest call.
		{"newer call without start", ev("4", end, "B", "2026-12-16T10:00:00Z") + "," + ev("3", end, "A", "2026-12-16T08:30:00Z"), ev("2", start, "A", "2026-12-16T08:00:00Z"), "ended", "B", 10, true},
		// The end lands on page one, its start on page two.
		{"ended across pages", msg + "," + ev("3", end, "A", "2026-12-16T08:30:00Z"), ev("2", start, "A", "2026-12-16T08:00:00Z"), "ended", "A", 10, true},
		// Out of order: the end was posted before its start.
		{"end posted early", ev("3", start, "A", "2026-12-16T08:31:00Z"), ev("2", end, "A", "2026-12-16T08:30:00Z"), "ended", "A", 10, true},
		// Missing start: an end alone still ends the call.
		{"start missing", ev("3", end, "A", "2026-12-16T08:30:00Z"), msg, "ended", "A", 10, true},
		{"no call, full history", msg, msg, "none", "", 10, true},
		{"no call, history cut", msg, msg, "unknown", "", 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newFake(fakeGraph{
				"/v1.0/me/chats/19:a/messages":       `{"value":[` + tc.page1 + `],"@odata.nextLink":"https://graph.microsoft.com/v1.0/me/chats/19:a/messages/page2"}`,
				"/v1.0/me/chats/19:a/messages/page2": `{"value":[` + tc.page2 + `]}`,
			})
			s, err := c.CallStatus("19:a", tc.limit)
			if err != nil || s.Status != tc.status || s.CallID != tc.call || s.HistoryComplete != tc.complete || s.Confirmed || s.Participants != nil {
				t.Fatalf("CallStatus = %+v, %v; want status %s, call %q, complete %v", s, err, tc.status, tc.call, tc.complete)
			}
			if tc.status == "ended" && (s.EndedAt == nil || s.EvidenceTime != s.EndedAt) {
				t.Errorf("ended without end time as evidence: %+v", s)
			}
		})
	}
}
