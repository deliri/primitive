package timematch

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"github.com/deliri/primitive/v2026/temporal"
)

// Listing and exact removal of events this package did not write, for a caller
// that matches old entries and removes them. Google only. The grant is the
// existing calendar.events.owned; events.list and events.delete both accept it:
// "See, create, change, and delete events on Google calendars you own."
// https://developers.google.com/workspace/calendar/api/auth
const (
	// events.list maxResults: "By default the value is 250 events. The page
	// size can never be larger than 2500 events." This package asks for 250.
	googleEventListPageSize = 250
	// Only identity, revision, title, time and blocking are read: never
	// attendees, descriptions, locations, attachments or private properties.
	googleEventListFields = "items(id,etag,status,summary,transparency,start/date,start/dateTime,end/date,end/dateTime),nextPageToken"
	// eventListWindowMaximum is a privacy bound on one listing window: one
	// leap year. A caller matches entries; it never sweeps a whole calendar.
	eventListWindowMaximum      = 366 * 24 * int64(temporal.NanosecondsPerHour)
	providerEventIDMaximumBytes = 1024
)

// ProviderEventID is an exact provider event identifier read from a listing.
// Unlike EventID it is not chosen by this package: visible ASCII, 1 to 1024
// bytes (Google recurring instances carry suffixes such as _20261204T150000Z).
type ProviderEventID struct{ value string }

func ParseProviderEventID(text string) (ProviderEventID, error) {
	id := ProviderEventID{value: text}
	if err := id.Validate(); err != nil {
		return ProviderEventID{}, err
	}
	return id, nil
}

func (i ProviderEventID) Validate() error {
	if len(i.value) > providerEventIDMaximumBytes || !visibleASCII([]byte(i.value)) {
		return core.ErrTimeMatchContract
	}
	return nil
}
func (i ProviderEventID) String() string { return i.value }

// EventRevision is the provider's strong entity tag for one listed event. A
// removal names it, so an event changed since it was matched is not removed.
type EventRevision struct{ value string }

func (r EventRevision) Validate() error {
	if !appleStrongETag(r.value) {
		return core.ErrTimeMatchContract
	}
	return nil
}

// EventTitle is a listed event's title exactly as stored. It may be empty.
type EventTitle struct{ value string }

func (t EventTitle) Validate() error {
	if len(t.value) > eventSummaryMaximumBytes || !utf8.ValidString(t.value) {
		return core.ErrTimeMatchContract
	}
	return nil
}
func (t EventTitle) String() string { return t.value }

// EventPageToken continues one listing. Its zero value is the first page in a
// request and "no further page" in a result.
type EventPageToken struct{ value string }

func (p EventPageToken) Validate() error {
	if p.value != "" && !visibleASCII([]byte(p.value)) {
		return core.ErrTimeMatchContract
	}
	return nil
}

// ListedEvent is one event overlapping the window. Exactly one of Interval
// (timed, possibly zero-length) and Days (date-only) is set.
type ListedEvent struct {
	ID       ProviderEventID
	Revision EventRevision
	Title    EventTitle
	Interval temporal.IntervalBounds
	Days     EventDays
	Blocking EventBlocking
}

func (e ListedEvent) Validate() error {
	when := e.Interval.Validate()
	if e.Days != (EventDays{}) {
		when = e.Days.Validate()
		if e.Interval != (temporal.IntervalBounds{}) {
			when = core.ErrTimeMatchContract
		}
	}
	return errors.Join(e.ID.Validate(), e.Revision.Validate(), e.Title.Validate(), e.Blocking.Validate(), when)
}

// EventListRequest reads one page of events whose time overlaps Window
// (Google timeMin bounds an event's end, timeMax its start, both exclusive).
// Recurring events are expanded, so each occurrence has its own ID.
type EventListRequest struct {
	Connection Connection
	Calendar   CalendarID
	Window     temporal.IntervalBounds
	Page       EventPageToken
	Policy     exchange.OperationPolicy
}

func (r EventListRequest) Validate() error {
	if err := errors.Join(r.Connection.Validate(), r.Calendar.Validate(), r.Page.Validate(), validatePolicy(r.Policy), positiveInterval(r.Window)); err != nil {
		return errors.Join(core.ErrTimeMatchContract, err)
	}
	start, end, _ := nanosecondBounds(r.Window)
	if r.Connection.Provider != ProviderGoogle || end-start > eventListWindowMaximum {
		return core.ErrTimeMatchContract
	}
	return nil
}

// EventPage holds at most 250 events and the token for the next page.
type EventPage struct {
	Events []ListedEvent
	Next   EventPageToken
}

func (p EventPage) Validate() error {
	if len(p.Events) > googleEventListPageSize {
		return core.ErrTimeMatchResponse
	}
	errs := []error{p.Next.Validate()}
	for _, event := range p.Events {
		errs = append(errs, event.Validate())
	}
	return errors.Join(errs...)
}

// EventRemoval deletes one exact event at its listed revision. It never sends
// notifications (sendUpdates=none).
type EventRemoval struct {
	Connection Connection
	Calendar   CalendarID
	ID         ProviderEventID
	Revision   EventRevision
	Policy     exchange.OperationPolicy
}

func (r EventRemoval) Validate() error {
	if err := errors.Join(r.Connection.Validate(), r.Calendar.Validate(), r.ID.Validate(), r.Revision.Validate(), validatePolicy(r.Policy)); err != nil {
		return errors.Join(core.ErrTimeMatchContract, err)
	}
	if r.Connection.Provider != ProviderGoogle {
		return core.ErrTimeMatchContract
	}
	return nil
}

// ListEvents reads one bounded page. A caller continues with Next until zero.
func (c Client) ListEvents(ctx context.Context, r EventListRequest) (EventPage, error) {
	if err := c.begin(ctx, r); err != nil {
		return EventPage{}, err
	}
	secrets, err := bearer(r.Connection.AccessToken)
	if err != nil {
		return EventPage{}, err
	}
	timeMin, minErr := r.Window.Start.RFC3339Nano()
	timeMax, maxErr := r.Window.End.RFC3339Nano()
	base, baseErr := googleEventURL(r.Calendar, "", false)
	if err := errors.Join(minErr, maxErr, baseErr); err != nil {
		return EventPage{}, errors.Join(core.ErrTimeMatchContract, err)
	}
	query := url.Values{}
	query.Set("timeMin", timeMin)
	query.Set("timeMax", timeMax)
	query.Set("singleEvents", "true")
	query.Set("maxResults", strconv.Itoa(googleEventListPageSize))
	query.Set("fields", googleEventListFields)
	if r.Page.value != "" {
		query.Set("pageToken", r.Page.value)
	}
	target, err := endpoint(base.String() + "?" + query.Encode())
	if err != nil {
		return EventPage{}, err
	}
	result, err := c.send(ctx, call{target: target, method: exchange.MethodGet, secrets: secrets, responseType: core.HTTPMediaTypeJSON(), policy: r.Policy, expected: http.StatusOK})
	if err != nil {
		return EventPage{}, readFailure(result, err)
	}
	defer clear(result.body)
	page, err := decodeJSON[googleEventListPage](result.body)
	if err != nil {
		return EventPage{}, err
	}
	// A provider repeating the request's own token is a loop, never progress.
	if page.page.Next.value != "" && page.page.Next == r.Page {
		return EventPage{}, core.ErrTimeMatchResponse
	}
	return page.page, nil
}

// RemoveEvent deletes one exact event if it still has the listed revision.
// Gone or not found is DeleteAlreadyAbsent; a changed event is a conflict.
func (c Client) RemoveEvent(ctx context.Context, r EventRemoval) (DeleteOutcome, error) {
	if err := c.begin(ctx, r); err != nil {
		return DeleteInvalid, err
	}
	secrets, err := bearer(r.Connection.AccessToken)
	if err != nil {
		return DeleteInvalid, err
	}
	target, err := googleEventURL(r.Calendar, r.ID.value, true)
	if err != nil {
		return DeleteInvalid, err
	}
	condition, err := header("If-Match", r.Revision.value)
	if err != nil {
		return DeleteInvalid, err
	}
	result, err := c.send(ctx, call{target: target, method: exchange.MethodDelete, headers: []exchange.Header{condition}, secrets: secrets, policy: r.Policy, expected: http.StatusNoContent})
	clear(result.body)
	switch {
	case err == nil:
		return Deleted, nil
	case result.status == http.StatusNotFound || result.status == http.StatusGone:
		return DeleteAlreadyAbsent, nil
	case result.status == http.StatusPreconditionFailed:
		return DeleteInvalid, errors.Join(core.ErrTimeMatchConflict, err)
	default:
		return DeleteInvalid, writeFailure(result, err)
	}
}

type googleEventListPage struct{ page EventPage }

func (googleEventListPage) timematchInternalFlow() {}

func (p *googleEventListPage) UnmarshalJSON(raw []byte) error {
	var document struct {
		Items []struct {
			ID           string          `json:"id"`
			ETag         string          `json:"etag"`
			Status       string          `json:"status"`
			Summary      string          `json:"summary"`
			Transparency string          `json:"transparency"`
			Start        googleEventTime `json:"start"`
			End          googleEventTime `json:"end"`
		} `json:"items"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := unmarshalExtensible(raw, &document); err != nil {
		return err
	}
	if document.Items == nil {
		return core.ErrTimeMatchResponse
	}
	page := EventPage{Events: make([]ListedEvent, 0, len(document.Items)), Next: EventPageToken{value: document.NextPageToken}}
	for _, item := range document.Items {
		// showDeleted defaults to false; a cancelled entry is not on the calendar.
		if item.Status == "cancelled" {
			continue
		}
		event := ListedEvent{ID: ProviderEventID{value: item.ID}, Revision: EventRevision{value: item.ETag}, Title: EventTitle{value: item.Summary}}
		switch item.Transparency {
		case "", "opaque":
			event.Blocking = EventBusy
		case googleTransparent:
			event.Blocking = EventFree
		default:
			return core.ErrTimeMatchResponse
		}
		switch {
		case item.Start.DateTime != "" && item.End.DateTime != "" && item.Start.Date == "" && item.End.Date == "":
			start, startErr := temporal.ParseRFC3339(item.Start.DateTime)
			end, endErr := temporal.ParseRFC3339(item.End.DateTime)
			if err := errors.Join(startErr, endErr); err != nil {
				return errors.Join(core.ErrTimeMatchResponse, err)
			}
			event.Interval = temporal.IntervalBounds{Start: start, End: end}
		case item.Start.Date != "" && item.End.Date != "" && item.Start.DateTime == "" && item.End.DateTime == "":
			start, startErr := temporal.ParseCivilDate(item.Start.Date)
			end, endErr := temporal.ParseCivilDate(item.End.Date)
			if err := errors.Join(startErr, endErr); err != nil {
				return errors.Join(core.ErrTimeMatchResponse, err)
			}
			event.Days = EventDays{Start: start, End: end}
		default:
			return core.ErrTimeMatchResponse
		}
		page.Events = append(page.Events, event)
	}
	*p = googleEventListPage{page: page}
	return nil
}

func (p googleEventListPage) Validate() error {
	if err := p.page.Validate(); err != nil {
		return errors.Join(core.ErrTimeMatchResponse, err)
	}
	return nil
}
