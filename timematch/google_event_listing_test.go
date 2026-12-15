package timematch

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

// googleEventsDouble is one owned calendar as Google's events.list and
// events.delete document it: pages of maxResults, nextPageToken, 410 for an
// already deleted event, 412 for a stale If-Match and 403 for a calendar the
// grant does not own. Items carry attendees and descriptions that a correct
// client never asks for and never returns.
type googleEventsDouble struct {
	mutex     sync.Mutex
	items     []string
	etags     map[string]string
	deleted   map[string]bool
	owned     string
	pageItems int
	nextToken func(page int) string
	deletes   int
}

func (d *googleEventsDouble) serve(w http.ResponseWriter, r *http.Request, _ []byte) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	prefix := "/calendar/v3/calendars/" + url.PathEscape(d.owned) + "/events"
	if !strings.HasPrefix(r.URL.EscapedPath(), prefix) {
		writeJSON(w, http.StatusForbidden, `{"error":{"code":403,"message":"Forbidden"}}`)
		return
	}
	if r.Method == http.MethodDelete {
		d.deletes++
		id, _ := url.PathUnescape(strings.TrimPrefix(r.URL.EscapedPath(), prefix+"/"))
		switch {
		case d.deleted[id]:
			writeJSON(w, http.StatusGone, `{"error":{"code":410,"message":"Resource has been deleted"}}`)
		case d.etags[id] == "":
			writeJSON(w, http.StatusNotFound, `{"error":{"code":404,"message":"Not Found"}}`)
		case r.Header.Get("If-Match") != d.etags[id]:
			writeJSON(w, http.StatusPreconditionFailed, `{"error":{"code":412,"message":"Precondition Failed"}}`)
		default:
			d.deleted[id] = true
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	page := 0
	if token := r.URL.Query().Get("pageToken"); token != "" {
		page, _ = strconv.Atoi(strings.TrimPrefix(token, "page"))
	}
	size := d.pageItems
	if size == 0 {
		size = googleEventListPageSize
	}
	start := min(page*size, len(d.items))
	end := min(start+size, len(d.items))
	next := ""
	if end < len(d.items) {
		next = "page" + strconv.Itoa(page+1)
	}
	if d.nextToken != nil {
		next = d.nextToken(page)
	}
	body := `{"kind":"calendar#events","items":[` + strings.Join(d.items[start:end], ",") + `]`
	if next != "" {
		body += `,"nextPageToken":"` + next + `"`
	}
	writeJSON(w, http.StatusOK, body+`}`)
}

func listedItem(id, summary, when, transparency string) string {
	item := `{"kind":"calendar#event","id":"` + id + `","etag":"\"` + id + `-1\"","status":"confirmed","description":"` + privateMarker + `","attendees":[{"email":"buyer@example.com"}],"location":"Room 4"`
	if summary != "" {
		item += `,"summary":"` + summary + `"`
	}
	if transparency != "" {
		item += `,"transparency":"` + transparency + `"`
	}
	return item + `,` + when + `}`
}

func newEventsDouble(t *testing.T, items ...string) (Client, *provider, *googleEventsDouble) {
	t.Helper()
	double := &googleEventsDouble{items: items, etags: map[string]string{}, deleted: map[string]bool{}, owned: "primary"}
	for _, item := range items {
		var parsed struct {
			ID   string `json:"id"`
			ETag string `json:"etag"`
		}
		if err := json.Unmarshal([]byte(item), &parsed); err == nil {
			double.etags[parsed.ID] = parsed.ETag
		}
	}
	client, requests := newNative(t, double.serve)
	return client, requests, double
}

func listRequest(t testing.TB, start, end string) EventListRequest {
	t.Helper()
	return EventListRequest{Connection: oauthConnection(t, ProviderGoogle), Calendar: calendarID(t, "primary"), Window: window(t, start, end), Policy: fixturePolicy(t)}
}

func timedWhen(start, end string) string {
	return `"start":{"dateTime":"` + start + `","timeZone":"America/Toronto"},"end":{"dateTime":"` + end + `","timeZone":"America/Toronto"}`
}

func datedWhen(start, end string) string {
	return `"start":{"date":"` + start + `"},"end":{"date":"` + end + `"}`
}

// A caller loop over every page. Returns the events and the request count.
func listAll(t *testing.T, client Client, request EventListRequest) ([]ListedEvent, error) {
	t.Helper()
	var events []ListedEvent
	for range 100 {
		page, err := client.ListEvents(t.Context(), request)
		if err != nil {
			return nil, err
		}
		events = append(events, page.Events...)
		if page.Next == (EventPageToken{}) {
			return events, nil
		}
		request.Page = page.Next
	}
	t.Fatal("listing did not end within 100 pages")
	return nil, nil
}

func TestGoogleListEventsReadsOnlyMatchFields(t *testing.T) {
	t.Parallel()
	client, requests, _ := newEventsDouble(t,
		listedItem("bid0001", "Bid closes: North Van", datedWhen("2026-12-04", "2026-12-05"), ""),
		listedItem("meet_20261204T150000Z", "Site visit", timedWhen("2026-12-04T10:00:00-05:00", "2026-12-04T11:00:00-05:00"), "opaque"),
		listedItem("untitled01", "", timedWhen("2026-12-04T14:00:00-05:00", "2026-12-04T14:00:00-05:00"), "transparent"),
	)
	page, err := client.ListEvents(t.Context(), listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z"))
	if err != nil || len(page.Events) != 3 || page.Next != (EventPageToken{}) {
		t.Fatalf("ListEvents() = (%+v, %v), want 3 events and no next page", page, err)
	}
	dated, timed, untitled := page.Events[0], page.Events[1], page.Events[2]
	if dated.ID.String() != "bid0001" || dated.Title.String() != "Bid closes: North Van" || dated.Days != (EventDays{Start: civilDate(t, "2026-12-04"), End: civilDate(t, "2026-12-05")}) || dated.Interval != (temporal.IntervalBounds{}) || dated.Blocking != EventBusy || dated.Revision.value != `"bid0001-1"` {
		t.Fatalf("date-only event = %+v, want exact dates, title, busy by default", dated)
	}
	if timed.ID.String() != "meet_20261204T150000Z" || timed.Interval != window(t, "2026-12-04T15:00:00Z", "2026-12-04T16:00:00Z") || timed.Days != (EventDays{}) || timed.Blocking != EventBusy {
		t.Fatalf("timed event = %+v, want the exact instants beside the date-only one", timed)
	}
	if untitled.Title.String() != "" || untitled.Blocking != EventFree || untitled.Interval != window(t, "2026-12-04T19:00:00Z", "2026-12-04T19:00:00Z") {
		t.Fatalf("untitled zero-length free event = %+v, want empty title, free, zero length", untitled)
	}
	query, err := url.ParseQuery(requests.record()[0].query)
	if err != nil || query.Get("fields") != googleEventListFields || query.Get("singleEvents") != "true" || query.Get("maxResults") != "250" || query.Get("timeMin") != "2026-12-01T00:00:00Z" || query.Get("timeMax") != "2026-12-31T00:00:00Z" || query.Has("pageToken") || len(query) != 5 {
		t.Fatalf("list query = %v (%v), want exact bounded field-masked window", query, err)
	}
	for _, forbidden := range []string{"attendees", "description", "location", "extendedProperties", "attachments"} {
		if strings.Contains(query.Get("fields"), forbidden) {
			t.Fatalf("fields mask asks for %s", forbidden)
		}
	}
}

func TestGoogleListEventsPaginationBoundaries(t *testing.T) {
	t.Parallel()
	items := func(count int) []string {
		out := make([]string, count)
		for i := range out {
			out[i] = listedItem(fmt.Sprintf("event%05d", i), "Deadline", datedWhen("2026-12-04", "2026-12-05"), "")
		}
		return out
	}
	for _, tc := range []struct {
		want          error
		next          func(int) string
		name          string
		count         int
		pages         int
		pageItems     int
		wantRequested int
	}{
		{name: "empty window", count: 0, wantRequested: 1},
		{name: "exactly one full page", count: 250, wantRequested: 1},
		{name: "one past a full page", count: 251, wantRequested: 2},
		{name: "two full pages and one", count: 501, wantRequested: 3},
		{name: "provider page above the requested size", count: 251, pageItems: 251, want: core.ErrTimeMatchResponse, wantRequested: 1},
		{name: "provider repeats the same token", count: 3, pageItems: 1, next: func(int) string { return "page1" }, want: core.ErrTimeMatchResponse, wantRequested: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, requests, double := newEventsDouble(t, items(tc.count)...)
			double.pageItems = tc.pageItems
			double.nextToken = tc.next
			events, err := listAll(t, client, listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z"))
			if !errors.Is(err, tc.want) || tc.want == nil && len(events) != tc.count || len(requests.record()) != tc.wantRequested {
				t.Fatalf("listAll = %d events, %v after %d requests, want %d, %v after %d", len(events), err, len(requests.record()), tc.count, tc.want, tc.wantRequested)
			}
			seen := map[string]bool{}
			for _, event := range events {
				if seen[event.ID.String()] {
					t.Fatalf("event %s listed twice", event.ID)
				}
				seen[event.ID.String()] = true
			}
		})
	}
}

func TestGoogleListEventsRefusals(t *testing.T) {
	t.Parallel()
	bound := listRequest(t, "2026-01-01T00:00:00Z", "2027-01-02T00:00:00Z")
	if err := bound.Validate(); err != nil {
		t.Fatalf("366-day window Validate() = %v, want admitted", err)
	}
	pastBound := listRequest(t, "2026-01-01T00:00:00Z", "2027-01-02T00:00:01Z")
	empty := listRequest(t, "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z")
	microsoft := listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z")
	microsoft.Connection = oauthConnection(t, ProviderMicrosoft)
	apple := listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z")
	apple.Connection = appleConnection(t)
	badToken := listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z")
	badToken.Page = EventPageToken{value: "page 2"}
	for name, request := range map[string]EventListRequest{"window past the 366-day bound": pastBound, "empty window": empty, "Microsoft": microsoft, "Apple": apple, "page token with a space": badToken} {
		client, requests, _ := newEventsDouble(t)
		page, err := client.ListEvents(t.Context(), request)
		if !errors.Is(err, core.ErrTimeMatchContract) || page.Events != nil || len(requests.record()) != 0 {
			t.Fatalf("%s: ListEvents = (%+v, %v) after %d requests, want contract refusal before HTTP", name, page, err, len(requests.record()))
		}
	}
	for _, tc := range []struct{ name, item string }{
		{name: "date on one side, instant on the other", item: listedItem("mixed01", "x", `"start":{"date":"2026-12-04"},"end":{"dateTime":"2026-12-05T00:00:00Z"}`, "")},
		{name: "start with both a date and an instant", item: listedItem("both01", "x", `"start":{"date":"2026-12-04","dateTime":"2026-12-04T00:00:00Z"},"end":{"dateTime":"2026-12-05T00:00:00Z"}`, "")},
		{name: "reversed all-day dates", item: listedItem("rev01", "x", datedWhen("2026-12-05", "2026-12-04"), "")},
		{name: "reversed instants", item: listedItem("rev02", "x", timedWhen("2026-12-05T00:00:00Z", "2026-12-04T00:00:00Z"), "")},
		{name: "unknown transparency", item: listedItem("tr01", "x", datedWhen("2026-12-04", "2026-12-05"), "maybe")},
		{name: "missing id", item: strings.Replace(listedItem("x", "x", datedWhen("2026-12-04", "2026-12-05"), ""), `"id":"x",`, ``, 1)},
		{name: "weak revision", item: strings.Replace(listedItem("weak01", "x", datedWhen("2026-12-04", "2026-12-05"), ""), `"etag":"\"weak01-1\""`, `"etag":"W/\"weak01-1\""`, 1)},
		{name: "no time", item: `{"id":"none01","etag":"\"a\"","status":"confirmed"}`},
	} {
		client, _, _ := newEventsDouble(t, tc.item)
		page, err := client.ListEvents(t.Context(), listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z"))
		if !errors.Is(err, core.ErrTimeMatchResponse) || page.Events != nil {
			t.Fatalf("%s: ListEvents = (%+v, %v), want response refusal and no events", tc.name, page, err)
		}
	}
	cancelled := strings.Replace(listedItem("gone01", "x", datedWhen("2026-12-04", "2026-12-05"), ""), `"status":"confirmed"`, `"status":"cancelled"`, 1)
	client, _, _ := newEventsDouble(t, cancelled)
	if page, err := client.ListEvents(t.Context(), listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z")); err != nil || len(page.Events) != 0 {
		t.Fatalf("cancelled entry = (%+v, %v), want it skipped", page, err)
	}
}

// Counterexample: a calendar the grant does not own is refused by the
// provider and yields a typed refusal with no events, for listing and removal.
func TestGoogleListAndRemoveRefuseNonOwnedCalendar(t *testing.T) {
	t.Parallel()
	client, requests, _ := newEventsDouble(t, listedItem("bid0001", "Bid", datedWhen("2026-12-04", "2026-12-05"), ""))
	foreign := listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z")
	foreign.Calendar = calendarID(t, "colleague@example.com")
	page, err := client.ListEvents(t.Context(), foreign)
	if !errors.Is(err, core.ErrTimeMatchResponse) || errors.Is(err, core.ErrTimeMatchConsent) || page.Events != nil {
		t.Fatalf("ListEvents(non-owned) = (%+v, %v), want response refusal and nothing", page, err)
	}
	outcome, err := client.RemoveEvent(t.Context(), EventRemoval{Connection: oauthConnection(t, ProviderGoogle), Calendar: calendarID(t, "colleague@example.com"), ID: ProviderEventID{value: "bid0001"}, Revision: EventRevision{value: `"bid0001-1"`}, Policy: fixturePolicy(t)})
	if outcome != DeleteInvalid || !errors.Is(err, core.ErrTimeMatchResponse) || len(requests.record()) != 2 {
		t.Fatalf("RemoveEvent(non-owned) = (%v, %v) after %d requests, want refusal after one request each", outcome, err, len(requests.record()))
	}
}

func TestGoogleRemoveEventByExactID(t *testing.T) {
	t.Parallel()
	client, requests, double := newEventsDouble(t,
		listedItem("meet_20261204T150000Z", "Site visit", timedWhen("2026-12-04T10:00:00-05:00", "2026-12-04T11:00:00-05:00"), ""),
		listedItem("keep01", "Site visit", timedWhen("2026-12-04T10:00:00-05:00", "2026-12-04T11:00:00-05:00"), ""),
	)
	page, err := client.ListEvents(t.Context(), listRequest(t, "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z"))
	if err != nil || len(page.Events) != 2 {
		t.Fatalf("ListEvents() = (%+v, %v), want 2", page, err)
	}
	target := page.Events[0]
	removal := EventRemoval{Connection: oauthConnection(t, ProviderGoogle), Calendar: calendarID(t, "primary"), ID: target.ID, Revision: target.Revision, Policy: fixturePolicy(t)}
	first, firstErr := client.RemoveEvent(t.Context(), removal)
	call := requests.record()[1]
	if first != Deleted || firstErr != nil || call.method != http.MethodDelete || call.query != "sendUpdates=none" || call.header.Get("If-Match") != `"meet_20261204T150000Z-1"` || !strings.HasSuffix(call.path, "/events/meet_20261204T150000Z") {
		t.Fatalf("RemoveEvent() = (%v, %v) via %s %s?%s If-Match %q, want one guarded silent DELETE", first, firstErr, call.method, call.path, call.query, call.header.Get("If-Match"))
	}
	if !double.deleted["meet_20261204T150000Z"] || double.deleted["keep01"] {
		t.Fatalf("deleted = %v, want only the exact ID", double.deleted)
	}
	// A replayed removal of a deleted ID is a typed outcome after one request:
	// no retry, no error storm.
	for range 3 {
		before := double.deletes
		replay, err := client.RemoveEvent(t.Context(), removal)
		if replay != DeleteAlreadyAbsent || err != nil || double.deletes != before+1 {
			t.Fatalf("replayed RemoveEvent = (%v, %v) after %d requests, want DeleteAlreadyAbsent after exactly one", replay, err, double.deletes-before)
		}
	}
	never := removal
	never.ID = ProviderEventID{value: "never01"}
	if outcome, err := client.RemoveEvent(t.Context(), never); outcome != DeleteAlreadyAbsent || err != nil {
		t.Fatalf("RemoveEvent(unknown ID) = (%v, %v), want DeleteAlreadyAbsent", outcome, err)
	}
	stale := removal
	stale.ID = ProviderEventID{value: "keep01"}
	stale.Revision = EventRevision{value: `"keep01-0"`}
	if outcome, err := client.RemoveEvent(t.Context(), stale); outcome != DeleteInvalid || !errors.Is(err, core.ErrTimeMatchConflict) || double.deleted["keep01"] {
		t.Fatalf("RemoveEvent(changed since listing) = (%v, %v), want conflict and the event kept", outcome, err)
	}
	for name, bad := range map[string]EventRemoval{
		"empty ID":           func() EventRemoval { r := removal; r.ID = ProviderEventID{}; return r }(),
		"ID with a slash":    func() EventRemoval { r := removal; r.ID = ProviderEventID{value: "a/b c"}; return r }(),
		"weak revision":      func() EventRemoval { r := removal; r.Revision = EventRevision{value: `W/"x"`}; return r }(),
		"Microsoft provider": func() EventRemoval { r := removal; r.Connection = oauthConnection(t, ProviderMicrosoft); return r }(),
	} {
		before := len(requests.record())
		if outcome, err := client.RemoveEvent(t.Context(), bad); outcome != DeleteInvalid || !errors.Is(err, core.ErrTimeMatchContract) || len(requests.record()) != before {
			t.Fatalf("%s: RemoveEvent = (%v, %v), want contract refusal before HTTP", name, outcome, err)
		}
	}
}

func TestProviderEventIDBoundary(t *testing.T) {
	t.Parallel()
	if _, err := ParseProviderEventID(strings.Repeat("a", 1024)); err != nil {
		t.Fatalf("1024-byte ID = %v, want admitted", err)
	}
	for _, text := range []string{"", strings.Repeat("a", 1025), "a b", "é", "a\x00"} {
		if _, err := ParseProviderEventID(text); !errors.Is(err, core.ErrTimeMatchContract) {
			t.Fatalf("ParseProviderEventID(%q) = %v, want contract refusal", text, err)
		}
	}
}

// Fuzz the new provider page ingress: every admitted page is bounded and each
// event is exactly timed or date-only with a strong revision.
func FuzzGoogleEventListPage(f *testing.F) {
	f.Add([]byte(`{"items":[` + listedItem("a1", "Bid", datedWhen("2026-12-04", "2026-12-05"), "") + `]}`))
	f.Add([]byte(`{"items":[` + listedItem("a1", "", timedWhen("2026-12-04T10:00:00Z", "2026-12-04T10:00:00Z"), "transparent") + `],"nextPageToken":"p1"}`))
	f.Add([]byte(`{"items":[]}`))
	f.Add([]byte(`{"items":[{"id":"a","etag":"\"e\"","start":{"date":"2026-12-04"},"end":{"dateTime":"2026-12-04T00:00:00Z"}}]}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		page, err := decodeJSON[googleEventListPage](append([]byte(nil), raw...))
		if err != nil {
			if !errors.Is(err, core.ErrTimeMatchResponse) {
				t.Fatalf("refusal %v, want response error", err)
			}
			return
		}
		if len(page.page.Events) > googleEventListPageSize || page.page.Validate() != nil {
			t.Fatalf("admitted page %+v is not valid and bounded", page.page)
		}
		for _, event := range page.page.Events {
			timed := event.Interval != (temporal.IntervalBounds{})
			dated := event.Days != (EventDays{})
			if timed == dated || !appleStrongETag(event.Revision.value) || event.ID.Validate() != nil {
				t.Fatalf("admitted event %+v, want exactly one time form, a strong revision and a valid ID", event)
			}
		}
	})
}
