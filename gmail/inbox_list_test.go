package gmail

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"github.com/deliri/primitive/v2026/temporal"
)

func TestGmailInboxMessagesOnePageThroughServer(t *testing.T) {
	t.Parallel()
	const cursor PageToken = "opaque+&=next"
	var calls atomic.Int32
	server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
		if workspaceOAuthFixture(t, r, w, grantedTokenFixture()) {
			return
		}
		query := r.URL.Query()
		if r.URL.Path != "/gmail/v1/users/me/messages" || r.Method != http.MethodGet ||
			r.Header.Get("X-Fixture-Provider") != "gmail.googleapis.com" ||
			r.Header.Get("Authorization") != "Bearer "+fixtureToken ||
			!slices.Equal(query["labelIds"], []string{"INBOX"}) || query.Get("maxResults") != "25" ||
			query.Get("fields") != "messages(id,threadId),nextPageToken" ||
			query.Get("q") != "after:1795708799 before:1796918401" || query.Has("includeSpamTrash") {
			t.Error("list escaped its exact read-only INBOX provider request")
		}
		switch calls.Add(1) {
		case 1:
			if query.Has("pageToken") {
				t.Error("first page sent a continuation")
			}
			nativeFixtureWrite(t, w, http.StatusOK, []byte(`{"messages":[{"id":"first","threadId":"thread_b"},{"id":"second","threadId":"thread_a"}],"nextPageToken":"opaque+&=next","resultSizeEstimate":2000}`))
		case 2, 3:
			if !slices.Equal(query["pageToken"], []string{string(cursor)}) {
				t.Error("continuation was not delivered as one opaque value")
			}
			if calls.Load() == 2 {
				nativeFixtureWrite(t, w, http.StatusServiceUnavailable, []byte(`{"details":"private-provider-value"}`))
				return
			}
			nativeFixtureWrite(t, w, http.StatusOK, []byte(`{"nextPageToken":"last"}`))
		case 4:
			if query.Get("pageToken") != "last" {
				t.Error("empty page continuation was lost")
			}
			nativeFixtureWrite(t, w, http.StatusOK, []byte(`{"resultSizeEstimate":0}`))
		default:
			t.Error("list issued an extra provider request")
			w.WriteHeader(http.StatusNotFound)
		}
	})
	request := inboxListFixture(t, server)
	first, err := server.ListInboxMessages().Execute(t.Context(), request)
	want := []MessageReference{{Thread: "thread_b", Message: "first"}, {Thread: "thread_a", Message: "second"}}
	if err != nil || first.Next != cursor || !slices.Equal(first.Messages, want) || calls.Load() != 1 {
		t.Fatalf("first page = (%+v, %v, %d calls), want exact ordered coordinates", first, err, calls.Load())
	}
	request.After = first.Next
	failed, err := server.ListInboxMessages().Execute(t.Context(), request)
	var status exchange.StatusError
	if !errors.Is(err, core.ErrGmailResponse) || !errors.As(err, &status) || strings.Contains(err.Error(), "private-provider-value") ||
		failed.Messages != nil || failed.Next != "" || calls.Load() != 2 {
		t.Fatalf("failed page = (%+v, %v, %d calls), want typed refusal with no partial progress", failed, err, calls.Load())
	}
	if code, err := status.Status().Int(); err != nil || code != http.StatusServiceUnavailable {
		t.Fatalf("provider status = (%d, %v), want 503", code, err)
	}
	empty, err := server.ListInboxMessages().Execute(t.Context(), request)
	if err != nil || len(empty.Messages) != 0 || empty.Next != "last" || calls.Load() != 3 {
		t.Fatalf("empty continuation page = (%+v, %v, %d calls)", empty, err, calls.Load())
	}
	request.After = empty.Next
	last, err := server.ListInboxMessages().Execute(t.Context(), request)
	if err != nil || len(last.Messages) != 0 || last.Next != "" || calls.Load() != 4 {
		t.Fatalf("last page = (%+v, %v, %d calls)", last, err, calls.Load())
	}
}

func TestGmailInboxMessagesProviderRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name string
		body []byte
		want int
	}{
		{name: "exactly 25", body: inboxListExtentFixture(t, 25), want: 25},
		{name: "one over limit", body: inboxListExtentFixture(t, 26)},
		{name: "bad JSON", body: []byte(`{"messages":[`)},
		{name: "bad shape", body: []byte(`{"messages":"private-bad-shape"}`)},
		{name: "missing thread after valid ref", body: []byte(`{"messages":[{"id":"first","threadId":"thread"},{"id":"second"}],"nextPageToken":"progress"}`)},
		{name: "invalid message", body: []byte(`{"messages":[{"id":"not/a/path","threadId":"thread"}]}`)},
		{name: "duplicate message", body: []byte(`{"messages":[{"id":"first","threadId":"thread"},{"id":"first","threadId":"other"}]}`)},
		{name: "invalid token", body: []byte(`{"nextPageToken":"white space"}`)},
		{name: "immediate token replay", body: []byte(`{"nextPageToken":"retained"}`)},
		{name: "over body limit", body: []byte(strings.Repeat(" ", responseMaximumBytes+1))},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
				if workspaceOAuthFixture(t, r, w, grantedTokenFixture()) {
					return
				}
				nativeFixtureWrite(t, w, http.StatusOK, row.body)
			})
			request := inboxListFixture(t, server)
			request.After = "retained"
			page, err := server.ListInboxMessages().Execute(t.Context(), request)
			if row.want == 0 {
				if !errors.Is(err, core.ErrGmailResponse) || page.Messages != nil || page.Next != "" ||
					strings.Contains(err.Error(), "private-bad-shape") {
					t.Fatalf("invalid response returned (%+v, %v), want zero page and typed error", page, err)
				}
				return
			}
			if err != nil || len(page.Messages) != row.want || page.Messages[24].Message != "m24" || page.Next != "" {
				t.Fatalf("bounded page = (%+v, %v), want 25 ordered references", page, err)
			}
		})
	}
}

func TestGmailInboxMessagesInvalidRequestNeverLists(t *testing.T) {
	t.Parallel()
	var providerCalls atomic.Int32
	server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
		if workspaceOAuthFixture(t, r, w, grantedTokenFixture()) {
			return
		}
		providerCalls.Add(1)
		nativeFixtureWrite(t, w, http.StatusOK, []byte(`{}`))
	})
	request := inboxListFixture(t, server)
	for _, row := range []struct {
		name string
		edit func(*InboxMessageListRequest)
	}{
		{name: "missing from", edit: func(r *InboxMessageListRequest) { r.From = temporal.Instant{} }},
		{name: "missing before", edit: func(r *InboxMessageListRequest) { r.Before = temporal.Instant{} }},
		{name: "empty range", edit: func(r *InboxMessageListRequest) { r.Before = r.From }},
		{name: "reversed range", edit: func(r *InboxMessageListRequest) { r.Before, r.From = r.From, r.Before }},
		{name: "over 14 days by a nanosecond", edit: func(r *InboxMessageListRequest) {
			at, err := r.Before.Nanoseconds()
			if err != nil {
				t.Fatal(err)
			}
			r.Before = temporal.InstantFromNanoseconds(at + 1)
		}},
		{name: "endpoint too early for epoch query", edit: func(r *InboxMessageListRequest) {
			r.From, r.Before = temporal.InstantFromNanoseconds(0), temporal.InstantFromNanoseconds(int64(time.Hour))
		}},
		{name: "invalid token", edit: func(r *InboxMessageListRequest) { r.After = "bad\ntoken" }},
		{name: "zero access", edit: func(r *InboxMessageListRequest) { r.Access = Access{} }},
		{name: "origin redirects allowed", edit: func(r *InboxMessageListRequest) { r.Policy.Redirect = exchange.RedirectPolicy{} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			refusal := request
			row.edit(&refusal)
			page, err := server.ListInboxMessages().Execute(t.Context(), refusal)
			if !errors.Is(err, core.ErrGmailContract) || page.Messages != nil || page.Next != "" || providerCalls.Load() != 0 {
				t.Fatalf("invalid request = (%+v, %v, %d calls), want refusal before transport", page, err, providerCalls.Load())
			}
		})
	}
}

func TestGmailInboxMessageReferencesRequireExactMetadataWindow(t *testing.T) {
	t.Parallel()
	const bound = int64(1795708800500000000)
	refs := []struct {
		id    MessageID
		at    int64
		label labelWire
	}{
		{id: "earlier", at: bound - 1000000, label: "INBOX"},
		{id: "start", at: bound, label: "INBOX"},
		{id: "archived", at: bound, label: "UNREAD"},
		{id: "end", at: bound + int64(14*24*time.Hour), label: "INBOX"},
	}
	var metadataReads atomic.Int32
	server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gmail/v1/users/me/messages":
			var wire messageListWire
			for _, ref := range refs {
				wire.Messages = append(wire.Messages, messageReferenceWire{ID: ref.id, Thread: fixtureThread})
			}
			nativeFixtureWrite(t, w, http.StatusOK, encodeFixture(t, wire))
			return
		default:
			if workspaceOAuthFixture(t, r, w, grantedTokenFixture()) {
				return
			}
		}
		for _, ref := range refs {
			if r.URL.Path != "/gmail/v1/users/me/messages/"+string(ref.id) {
				continue
			}
			metadataReads.Add(1)
			query := r.URL.Query()
			if query.Get("format") != "metadata" || !strings.Contains(query.Get("fields"), "internalDate,labelIds") ||
				strings.Contains(query.Get("fields"), "body") {
				t.Error("verification escaped the existing exact metadata request")
			}
			head := messageHeaderWire{ID: ref.id, Thread: fixtureThread, Date: internalDateWire(fmt.Sprint(ref.at / 1000000)),
				Labels: []labelWire{ref.label}, Payload: metadataWire{Headers: []headerWire{{Name: "From", Value: "sender@example.invalid"}}}}
			nativeFixtureWrite(t, w, http.StatusOK, encodeFixture(t, head))
			return
		}
		t.Error("unexpected provider operation")
		w.WriteHeader(http.StatusNotFound)
	})
	request := inboxListFixture(t, server)
	page, err := server.ListInboxMessages().Execute(t.Context(), request)
	if err != nil || len(page.Messages) != len(refs) || metadataReads.Load() != 0 {
		t.Fatalf("candidate list = (%+v, %v), want references without metadata calls", page, err)
	}
	var eligible []MessageID
	for i, ref := range page.Messages {
		got, err := server.ReadMessageMetadata().Execute(t.Context(), MessageReadRequest{
			Access: request.Access, Policy: request.Policy, Thread: ref.Thread, Message: ref.Message,
		})
		if err != nil || got.Header.At != temporal.InstantFromNanoseconds(refs[i].at) {
			t.Fatalf("candidate %d exact metadata date was lost, error = %v", i, err)
		}
		_, fromErr := got.Header.At.Since(request.From)
		before, beforeErr := request.Before.Since(got.Header.At)
		if got.InboxCandidate != nil && fromErr == nil && beforeErr == nil && !before.IsZero() {
			eligible = append(eligible, got.Header.ID)
		}
	}
	if !slices.Equal(eligible, []MessageID{"start"}) || metadataReads.Load() != int32(len(refs)) {
		t.Fatalf("exact metadata filter = %v, want only the inclusive lower endpoint with INBOX", eligible)
	}
}

func inboxListFixture(t *testing.T, server Server) InboxMessageListRequest {
	t.Helper()
	refresh := fixtureRefresh(t)
	return InboxMessageListRequest{
		Access: nativeFixtureAccess(t, server, refresh), Policy: refresh.Policy,
		From: temporal.InstantFromNanoseconds(1795708800500000000), Before: temporal.InstantFromNanoseconds(1796918400500000000),
	}
}

func inboxListExtentFixture(t testing.TB, n int) []byte {
	t.Helper()
	var wire messageListWire
	for i := range n {
		wire.Messages = append(wire.Messages, messageReferenceWire{ID: MessageID(fmt.Sprintf("m%d", i)), Thread: fixtureThread})
	}
	return encodeFixture(t, wire)
}
