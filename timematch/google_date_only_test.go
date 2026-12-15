package timematch

import (
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

func civilDate(t testing.TB, text string) temporal.CivilDate {
	t.Helper()
	date, err := temporal.ParseCivilDate(text)
	if err != nil {
		t.Fatalf("ParseCivilDate(%q) error = %v, want nil", text, err)
	}
	return date
}

// dateOnly is a one-calendar-day reminder that does not block time.
func dateOnly(t testing.TB, summary, start, end string, blocking EventBlocking) EventIntent {
	t.Helper()
	owned := intent(t, "primary", summary, "2026-11-02T15:00:00Z", "2026-11-02T16:00:00Z")
	owned.Interval = temporal.IntervalBounds{}
	owned.Days = EventDays{Start: civilDate(t, start), End: civilDate(t, end)}
	owned.Blocking = blocking
	return owned
}

func shapedFields() string { return googleOwnedDetailsFields + googleOwnedShapeFields }

// The exact create document for an all-day free reminder: Google's start.date,
// exclusive end.date and transparency "transparent", with the owned identity,
// sendUpdates=none and no attendees.
func TestGoogleDateOnlyFreeEventWritesExactFields(t *testing.T) {
	t.Parallel()
	calendar := &googleCalendar{events: map[string]string{}}
	client, fixture := newNative(t, calendar.serve)
	owned := dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventFree)
	got, err := client.PutEvent(t.Context(), eventWrite(t, oauthConnection(t, ProviderGoogle), owned))
	if err != nil || got.Ref != (EventRef{ID: owned.ID, Provider: ProviderGoogle, Calendar: owned.Calendar, Resource: eventIDFixture}) {
		t.Fatalf("PutEvent(date-only free) = (%+v, %v), want owned receipt", got, err)
	}
	requests := fixture.record()
	if len(requests) != 1 || requests[0].method != http.MethodPost {
		t.Fatalf("requests = %d, want exactly one insert", len(requests))
	}
	want := `{"id":"` + eventIDFixture + `","summary":"Bid closes","start":{"date":"2026-12-04"},"end":{"date":"2026-12-05"},"transparency":"transparent","extendedProperties":{"private":{"timematchEventId":"` + eventIDFixture + `"}}}`
	if string(requests[0].body) != want {
		t.Fatalf("insert body =\n%s\nwant\n%s", requests[0].body, want)
	}
	if requests[0].query != (url.Values{"sendUpdates": {"none"}, "fields": {shapedFields()}}).Encode() {
		t.Fatalf("insert query = %q, want sendUpdates=none and the date/transparency mask", requests[0].query)
	}
}

// A busy all-day block and a free timed reminder are the other two shapes.
func TestGoogleShapesProjectBlockingAndDates(t *testing.T) {
	t.Parallel()
	busyDay := dateOnly(t, "Hold", "2026-12-04", "2026-12-07", EventBusy)
	freeTimed := intent(t, "primary", "Closes 2pm", "2026-12-04T22:00:00Z", "2026-12-04T22:30:00Z")
	freeTimed.Blocking = EventFree
	for _, tc := range []struct {
		start string
		end   string
		trans string
		owned EventIntent
	}{
		{owned: busyDay, start: `{"date":"2026-12-04"}`, end: `{"date":"2026-12-07"}`, trans: "opaque"},
		{owned: freeTimed, start: `{"dateTime":"2026-12-04T22:00:00Z"}`, end: `{"dateTime":"2026-12-04T22:30:00Z"}`, trans: "transparent"},
	} {
		calendar := &googleCalendar{events: map[string]string{}}
		client, fixture := newNative(t, calendar.serve)
		if _, err := client.PutEvent(t.Context(), eventWrite(t, oauthConnection(t, ProviderGoogle), tc.owned)); err != nil {
			t.Fatalf("PutEvent(%s) error = %v, want nil", tc.owned.Summary, err)
		}
		body := string(fixture.record()[0].body)
		if !strings.Contains(body, `"start":`+tc.start+`,"end":`+tc.end+`,"transparency":"`+tc.trans+`"`) {
			t.Fatalf("insert body = %s, want start %s end %s transparency %s", body, tc.start, tc.end, tc.trans)
		}
	}
}

// Counterexample: the original timed busy event keeps its exact v527 bytes and
// response mask. The same assertion passes against unmodified origin/main.
func TestGoogleTimedBusyEventKeepsOriginalBytes(t *testing.T) {
	t.Parallel()
	calendar := &googleCalendar{events: map[string]string{}}
	client, fixture := newNative(t, calendar.serve)
	owned := intent(t, "primary", "Visit", "2026-11-02T15:00:00Z", "2026-11-02T16:00:00Z")
	if _, err := client.PutEvent(t.Context(), eventWrite(t, oauthConnection(t, ProviderGoogle), owned)); err != nil {
		t.Fatalf("PutEvent(timed busy) error = %v, want nil", err)
	}
	want := `{"id":"` + eventIDFixture + `","summary":"Visit","start":{"dateTime":"2026-11-02T15:00:00Z"},"end":{"dateTime":"2026-11-02T16:00:00Z"},"transparency":"opaque","extendedProperties":{"private":{"timematchEventId":"` + eventIDFixture + `"}}}`
	request := fixture.record()[0]
	if string(request.body) != want || request.query != "fields=id%2Cetag%2Cstatus%2Csummary%2Clocation%2Cstart%2FdateTime%2Cend%2FdateTime%2CextendedProperties%2Fprivate&sendUpdates=none" {
		t.Fatalf("timed busy insert = ?%s\n%s\nwant original\n%s", request.query, request.body, want)
	}
}

// A retry after an unknown outcome, and a plain repeat, both converge on the
// one stored event. The stored document never changes after the first insert.
func TestGoogleDateOnlyRetryWritesNothingNew(t *testing.T) {
	t.Parallel()
	calendar := &googleCalendar{events: map[string]string{}, fail: func(_ string, attempt int, w http.ResponseWriter) bool {
		if attempt == 1 {
			cutConnection(w)
			return true
		}
		return false
	}}
	client, fixture := newNative(t, calendar.serve)
	write := eventWrite(t, oauthConnection(t, ProviderGoogle), dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventFree))
	_, first := client.PutEvent(t.Context(), write)
	stored := calendar.events[eventIDFixture]
	second, secondErr := client.PutEvent(t.Context(), write)
	third, thirdErr := client.PutEvent(t.Context(), write)
	if !errors.Is(first, core.ErrTimeMatchIndeterminate) || secondErr != nil || thirdErr != nil || second.Ref.Resource != eventIDFixture || third != second {
		t.Fatalf("retries = (%v) (%+v, %v) (%+v, %v), want unknown then two verified receipts", first, second, secondErr, third, thirdErr)
	}
	if len(calendar.events) != 1 || calendar.events[eventIDFixture] != stored || calendar.inserts != 3 {
		t.Fatalf("events = %d inserts = %d changed %t, want one unchanged event", len(calendar.events), calendar.inserts, calendar.events[eventIDFixture] != stored)
	}
	for _, request := range fixture.record() {
		if strings.Contains(string(request.body), "attendees") || request.method == http.MethodPatch || request.method == http.MethodPut || request.method == http.MethodDelete {
			t.Fatalf("retry sent %s %s, want only insert attempts and guarded reads", request.method, request.body)
		}
	}
}

// Every refusal is a contract error before any HTTP request.
func TestGoogleDateOnlyRefusalsBeforeHTTP(t *testing.T) {
	t.Parallel()
	if _, err := temporal.ParseCivilDate("2026-02-30"); err == nil {
		t.Fatal(`ParseCivilDate("2026-02-30") = nil, want impossible date refused`)
	}
	if _, err := civilDate(t, "9999-12-31").AddDays(1); err == nil {
		t.Fatal("9999-12-31 + 1 day = nil, want the four-digit date bound refused")
	}
	mixed := dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventFree)
	mixed.Interval = window(t, "2026-12-04T15:00:00Z", "2026-12-04T16:00:00Z")
	startOnly := dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventFree)
	startOnly.Days.End = temporal.CivilDate{}
	endOnly := dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventFree)
	endOnly.Days.Start = temporal.CivilDate{}
	pastBound := dateOnly(t, "Bid closes", "9999-12-31", "9999-12-31", EventFree)
	pastBound.Days.End = temporal.CivilDate{}
	unknownBlocking := intent(t, "primary", "Visit", "2026-11-02T15:00:00Z", "2026-11-02T16:00:00Z")
	unknownBlocking.Blocking = EventFree + 1
	cases := []struct {
		connection *Connection
		name       string
		owned      EventIntent
	}{
		{name: "end before start", owned: dateOnly(t, "Bid closes", "2026-12-05", "2026-12-04", EventFree)},
		{name: "end equal to start is an empty day span", owned: dateOnly(t, "Bid closes", "2026-12-04", "2026-12-04", EventFree)},
		{name: "date-only start with no end date", owned: startOnly},
		{name: "date-only end with no start date", owned: endOnly},
		{name: "multi-day span past the last representable date", owned: pastBound},
		{name: "all-day dates with timed instants", owned: mixed},
		{name: "unknown blocking value", owned: unknownBlocking},
		{name: "date-only on Microsoft", owned: dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventBusy), connection: new(oauthConnection(t, ProviderMicrosoft))},
		{name: "free on Microsoft", owned: func() EventIntent {
			o := intent(t, "primary", "Visit", "2026-11-02T15:00:00Z", "2026-11-02T16:00:00Z")
			o.Blocking = EventFree
			return o
		}(), connection: new(oauthConnection(t, ProviderMicrosoft))},
		{name: "date-only on Apple", owned: dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventFree), connection: new(appleConnection(t))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, fixture := newNative(t, func(w http.ResponseWriter, _ *http.Request, _ []byte) { writeJSON(w, 200, `{}`) })
			connection := oauthConnection(t, ProviderGoogle)
			if tc.connection != nil {
				connection = *tc.connection
			}
			receipt, err := client.PutEvent(t.Context(), eventWrite(t, connection, tc.owned))
			ref := EventRef{ID: tc.owned.ID, Provider: connection.Provider, Calendar: tc.owned.Calendar, Resource: eventIDFixture}
			_, updateErr := client.UpdateEvent(t.Context(), EventUpdate{Connection: connection, Ref: ref, Intent: tc.owned, ObservedAt: at(t, "2026-11-02T09:00:00Z"), Policy: fixturePolicy(t)})
			if !errors.Is(err, core.ErrTimeMatchContract) || !errors.Is(updateErr, core.ErrTimeMatchContract) || receipt != (EventReceipt{}) || len(fixture.record()) != 0 {
				t.Fatalf("Put/Update = (%+v, %v)/(%v) requests %d, want contract refusals before HTTP", receipt, err, updateErr, len(fixture.record()))
			}
		})
	}
	multiDay := dateOnly(t, "Away", "2026-12-04", "2027-01-04", EventBusy)
	if err := multiDay.Validate(); err != nil {
		t.Fatalf("31-day all-day span Validate() = %v, want admitted (no event-length bound exists)", err)
	}
}

// The readback decides: a provider document with another shape, other dates
// or other transparency is a conflict, never a receipt.
func TestGoogleDateOnlyReadbackRefusesOtherShapes(t *testing.T) {
	t.Parallel()
	owned := dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventFree)
	ref := EventRef{ID: owned.ID, Provider: ProviderGoogle, Calendar: owned.Calendar, Resource: eventIDFixture}
	base := `"id":"` + eventIDFixture + `","status":"confirmed","summary":"Bid closes","extendedProperties":{"private":{"timematchEventId":"` + eventIDFixture + `"}}`
	for _, tc := range []struct {
		want error
		name string
		when string
	}{
		{name: "exact", when: `"start":{"date":"2026-12-04"},"end":{"date":"2026-12-05"},"transparency":"transparent"`},
		{name: "date on one side, instant on the other", when: `"start":{"date":"2026-12-04"},"end":{"dateTime":"2026-12-05T00:00:00Z"},"transparency":"transparent"`, want: core.ErrTimeMatchConflict},
		{name: "both date and instant", when: `"start":{"date":"2026-12-04","dateTime":"2026-12-04T00:00:00Z"},"end":{"date":"2026-12-05"},"transparency":"transparent"`, want: core.ErrTimeMatchConflict},
		{name: "moved a day", when: `"start":{"date":"2026-12-05"},"end":{"date":"2026-12-06"},"transparency":"transparent"`, want: core.ErrTimeMatchConflict},
		{name: "marked busy", when: `"start":{"date":"2026-12-04"},"end":{"date":"2026-12-05"},"transparency":"opaque"`, want: core.ErrTimeMatchConflict},
		{name: "transparency omitted means busy", when: `"start":{"date":"2026-12-04"},"end":{"date":"2026-12-05"}`, want: core.ErrTimeMatchConflict},
		{name: "timed instead of all-day", when: `"start":{"dateTime":"2026-12-04T00:00:00Z"},"end":{"dateTime":"2026-12-05T00:00:00Z"},"transparency":"transparent"`, want: core.ErrTimeMatchConflict},
	} {
		receipt, err := verifyGoogle([]byte(`{`+base+`,`+tc.when+`}`), owned, ref)
		if !errors.Is(err, tc.want) || (tc.want == nil) != (receipt.Ref == ref) {
			t.Fatalf("%s: verifyGoogle = (%+v, %v), want %v", tc.name, receipt, err, tc.want)
		}
	}
	timed := intent(t, "primary", "Visit", "2026-11-02T15:00:00Z", "2026-11-02T16:00:00Z")
	mixedTimed := `{"id":"` + eventIDFixture + `","status":"confirmed","summary":"Visit","extendedProperties":{"private":{"timematchEventId":"` + eventIDFixture + `"}},"start":{"dateTime":"2026-11-02T15:00:00Z","date":"2026-11-02"},"end":{"dateTime":"2026-11-02T16:00:00Z"}}`
	if _, err := verifyGoogle([]byte(mixedTimed), timed, ref); !errors.Is(err, core.ErrTimeMatchConflict) {
		t.Fatalf("timed intent with an all-day date = %v, want conflict", err)
	}
}

// A moved deadline is patched to its new dates; a cancelled one is removed and
// a repeat cancel sends no second DELETE.
func TestGoogleDateOnlyUpdateAndDelete(t *testing.T) {
	t.Parallel()
	calendar := &googleCalendar{events: map[string]string{}}
	client, fixture := newNative(t, calendar.serve)
	connection := oauthConnection(t, ProviderGoogle)
	created, err := client.PutEvent(t.Context(), eventWrite(t, connection, dateOnly(t, "Bid closes", "2026-12-04", "2026-12-05", EventFree)))
	if err != nil {
		t.Fatalf("PutEvent() error = %v, want nil", err)
	}
	moved := dateOnly(t, "Bid closes (extended)", "2026-12-07", "2026-12-08", EventFree)
	updated, err := client.UpdateEvent(t.Context(), EventUpdate{Connection: connection, Ref: created.Ref, Intent: moved, ObservedAt: at(t, "2026-11-02T09:00:00Z"), Policy: fixturePolicy(t)})
	patch := fixture.record()[len(fixture.record())-1]
	wantPatch := `{"summary":"Bid closes (extended)","start":{"date":"2026-12-07"},"end":{"date":"2026-12-08"},"transparency":"transparent"}`
	if err != nil || updated.Ref != created.Ref || patch.method != http.MethodPatch || string(patch.body) != wantPatch || patch.query != (url.Values{"sendUpdates": {"none"}, "fields": {shapedFields()}}).Encode() || patch.header.Get("If-Match") == "" {
		t.Fatalf("UpdateEvent() = (%+v, %v) via %s ?%s %s, want guarded PATCH %s", updated, err, patch.method, patch.query, patch.body, wantPatch)
	}
	var stored struct {
		googleEventBody
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(calendar.events[eventIDFixture]), &stored); err != nil || stored.Start.Date != "2026-12-07" || stored.End.Date != "2026-12-08" || stored.Start.DateTime != "" || stored.Transparency != "transparent" || stored.ExtendedProperties == nil || stored.ExtendedProperties.Private.EventID != eventIDFixture {
		t.Fatalf("stored after move = %s (%v), want new dates, free and owned marker kept", calendar.events[eventIDFixture], err)
	}
	if _, err := client.PutEvent(t.Context(), eventWrite(t, connection, moved)); err != nil || len(calendar.events) != 1 {
		t.Fatalf("PutEvent(moved) replay = %v events %d, want the moved event verified, nothing new", err, len(calendar.events))
	}
	first, firstErr := client.DeleteEvent(t.Context(), EventDelete{Connection: connection, Ref: created.Ref, Policy: fixturePolicy(t)})
	before := len(fixture.record())
	second, secondErr := client.DeleteEvent(t.Context(), EventDelete{Connection: connection, Ref: created.Ref, Policy: fixturePolicy(t)})
	for _, request := range fixture.record()[before:] {
		if request.method == http.MethodDelete {
			t.Fatal("repeat cancel sent a second DELETE, want reads only")
		}
	}
	if firstErr != nil || first != Deleted || len(calendar.events) != 0 || second != DeleteInvalid || !errors.Is(secondErr, core.ErrTimeMatchIndeterminate) {
		t.Fatalf("DeleteEvent twice = (%v, %v), (%v, %v) events %d, want Deleted, gone, then no second DELETE", first, firstErr, second, secondErr, len(calendar.events))
	}
}

// Changing between timed and all-day is not an update: the provider keeps the
// other time field under PATCH, so the result is refused, never a receipt.
func TestGoogleShapeChangeUpdateIsNeverAReceipt(t *testing.T) {
	t.Parallel()
	calendar := &googleCalendar{events: map[string]string{}}
	client, _ := newNative(t, calendar.serve)
	connection := oauthConnection(t, ProviderGoogle)
	created, err := client.PutEvent(t.Context(), eventWrite(t, connection, dateOnly(t, "Task", "2026-12-04", "2026-12-05", EventFree)))
	if err != nil {
		t.Fatalf("PutEvent() error = %v, want nil", err)
	}
	timed := intent(t, "primary", "Task", "2026-12-04T17:00:00Z", "2026-12-04T18:00:00Z")
	receipt, err := client.UpdateEvent(t.Context(), EventUpdate{Connection: connection, Ref: created.Ref, Intent: timed, ObservedAt: at(t, "2026-11-02T09:00:00Z"), Policy: fixturePolicy(t)})
	if !errors.Is(err, core.ErrTimeMatchConflict) || receipt != (EventReceipt{}) {
		t.Fatalf("all-day to timed update = (%+v, %v), want conflict and no receipt", receipt, err)
	}
}

// Fuzz the new intent ingress: admission matches the oracle, and every
// admitted date-only intent projects to exactly its dates and transparency and
// verifies against its own projection.
func FuzzGoogleDateOnlyIntent(f *testing.F) {
	f.Add("2026-12-04", "2026-12-05", uint8(1), false)
	f.Add("2026-12-05", "2026-12-04", uint8(0), false)
	f.Add("2026-12-04", "2026-12-04", uint8(1), false)
	f.Add("2026-02-30", "2026-03-01", uint8(0), false)
	f.Add("9999-12-30", "9999-12-31", uint8(2), true)
	f.Add("0000-01-01", "9999-12-31", uint8(0), true)
	f.Fuzz(func(t *testing.T, startText, endText string, blocking uint8, timed bool) {
		owned := intent(t, "primary", "Bid", "2026-11-02T15:00:00Z", "2026-11-02T16:00:00Z")
		if !timed {
			owned.Interval = temporal.IntervalBounds{}
		}
		start, startErr := temporal.ParseCivilDate(startText)
		end, endErr := temporal.ParseCivilDate(endText)
		owned.Days = EventDays{Start: start, End: end}
		owned.Blocking = EventBlocking(blocking)
		bothParse := startErr == nil && endErr == nil
		dated := owned.Days != (EventDays{})
		wantValid := blocking <= 1 && (!dated && timed || dated && !timed && bothParse && startText < endText)
		err := owned.Validate()
		if (err == nil) != wantValid || err != nil && !errors.Is(err, core.ErrTimeMatchContract) {
			t.Fatalf("Validate(%q, %q, %d, timed %t) = %v, want valid %t", startText, endText, blocking, timed, err, wantValid)
		}
		if !wantValid || !dated {
			return
		}
		body, err := googleEvent(owned, nil)
		if err != nil {
			t.Fatalf("googleEvent() error = %v, want nil", err)
		}
		var wire googleEventBody
		if err := json.Unmarshal(body, &wire); err != nil || wire.Start != (googleEventTime{Date: startText}) || wire.End != (googleEventTime{Date: endText}) || (wire.Transparency == googleTransparent) != (owned.Blocking == EventFree) || strings.Contains(string(body), "attendees") {
			t.Fatalf("projection = %s (%v), want exact dates and transparency", body, err)
		}
		ref := EventRef{ID: owned.ID, Provider: ProviderGoogle, Calendar: owned.Calendar, Resource: eventIDFixture}
		if receipt, err := verifyGoogle([]byte(strings.TrimSuffix(string(body), "}")+`,"status":"confirmed"}`), owned, ref); err != nil || receipt.Ref != ref {
			t.Fatalf("own projection verify = (%+v, %v), want receipt", receipt, err)
		}
	})
}

// Fuzz the new provider ingress: a receipt is issued for a date-only free
// intent only when the provider document carries exactly its dates, no
// instant and transparency "transparent".
func FuzzGoogleDateOnlyObservation(f *testing.F) {
	exact := `{"id":"` + eventIDFixture + `","status":"confirmed","summary":"Bid","extendedProperties":{"private":{"timematchEventId":"` + eventIDFixture + `"}},"start":{"date":"2026-12-04"},"end":{"date":"2026-12-05"},"transparency":"transparent"}`
	f.Add([]byte(exact))
	f.Add([]byte(strings.Replace(exact, `"transparent"`, `"opaque"`, 1)))
	f.Add([]byte(strings.Replace(exact, `{"date":"2026-12-05"}`, `{"dateTime":"2026-12-05T00:00:00Z"}`, 1)))
	f.Add([]byte(strings.Replace(exact, `"2026-12-04"`, `"2026-12-04","dateTime":"2026-12-04T00:00:00Z"`, 1)))
	f.Add([]byte(`{"id":"` + eventIDFixture + `"}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		owned := dateOnly(t, "Bid", "2026-12-04", "2026-12-05", EventFree)
		ref := EventRef{ID: owned.ID, Provider: ProviderGoogle, Calendar: owned.Calendar, Resource: eventIDFixture}
		receipt, err := verifyGoogle(append([]byte(nil), raw...), owned, ref)
		if err != nil {
			if receipt != (EventReceipt{}) {
				t.Fatalf("refusal carried receipt %+v", receipt)
			}
			return
		}
		observed, decodeErr := decodeJSON[googleEventObservation](append([]byte(nil), raw...))
		if decodeErr != nil || receipt.Ref != ref || observed.startDate != "2026-12-04" || observed.endDate != "2026-12-05" || observed.start != "" || observed.end != "" || observed.transparency != googleTransparent || observed.status == "cancelled" {
			t.Fatalf("receipt for %s = %+v observed %+v (%v), want only the exact free all-day event", raw, receipt, observed, decodeErr)
		}
	})
}
