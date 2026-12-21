package gmail

import (
	json "encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2027/core"
)

func TestHistoryMetadataThroughServer(t *testing.T) {
	t.Parallel()
	const from = "Buyer <buyer@example.invalid>"
	padded := func(size int) headerValueWire {
		const target = "a@example.net"
		return headerValueWire(strings.Repeat(" ", size-len(target)) + target)
	}
	for _, tc := range []struct {
		name     string
		extra    headerNameWire
		value    headerValueWire
		wantErr  error
		wantBulk bool
		change   func(*messageHeaderWire)
	}{
		{name: "incident recipient list", extra: "To", value: headerValueWire(strings.Repeat("a@example.net, ", 279) + "recipient@domain.org")},
		{name: "empty destination", extra: "To"},
		{name: "malformed carbon copy", extra: "cC", value: "invalid"},
		{name: "blind copy", extra: "Bcc", value: "private@example.net"},
		{name: "reply address", extra: "Reply-To", value: "desk@example.net"},
		{name: "malformed reply address", extra: "Reply-To", value: "invalid"},
		{name: "parent reference", extra: "Message-ID", value: "<parent@example.net>"},
		{name: "unknown extension", extra: "X-Envelope", value: "unchanged"},
		{name: "below recipient byte limit", extra: "To", value: padded(4095)},
		{name: "at recipient byte limit", extra: "To", value: padded(4096)},
		{name: "above recipient byte limit", extra: "To", value: padded(4097)},
		{name: "below recipient count", extra: "Cc", value: headerValueWire(recipientListFixture(24))},
		{name: "at recipient count", extra: "Cc", value: headerValueWire(recipientListFixture(25))},
		{name: "above recipient count", extra: "Cc", value: headerValueWire(recipientListFixture(26))},
		{name: "empty bulk marker", extra: "List-ID", value: " "},
		{name: "mixed case list", extra: "LiSt-Id", value: "list", wantBulk: true},
		{name: "unsubscribe", extra: "List-Unsubscribe", value: "<mailto:stop@example.net>", wantBulk: true},
		{name: "list posting", extra: "List-Post", value: "NO", wantBulk: true},
		{name: "bulk priority", extra: "Precedence", value: " BULK ", wantBulk: true},
		{name: "duplicate author", extra: "from", value: from, wantErr: core.ErrGmailResponse},
		{name: "duplicate subject", extra: "SUBJECT", value: "spoofed", wantErr: core.ErrGmailResponse},
		{name: "wrong message", change: func(w *messageHeaderWire) { w.ID = "other" }, wantErr: core.ErrGmailBinding},
		{name: "wrong thread", change: func(w *messageHeaderWire) { w.Thread = "other" }, wantErr: core.ErrGmailBinding},
		{name: "missing message", change: func(w *messageHeaderWire) { w.ID = "" }, wantErr: core.ErrGmailBinding},
		{name: "missing thread", change: func(w *messageHeaderWire) { w.Thread = "" }, wantErr: core.ErrGmailBinding},
		{name: "draft", change: func(w *messageHeaderWire) { w.Labels = append(w.Labels, labelDraft) }, wantErr: core.ErrGmailBinding},
		{name: "zero date", change: func(w *messageHeaderWire) { w.Date = "0" }, wantErr: core.ErrGmailResponse},
		{name: "noncanonical date", change: func(w *messageHeaderWire) { w.Date = "01" }, wantErr: core.ErrGmailResponse},
		{name: "date before epoch", change: func(w *messageHeaderWire) { w.Date = "-1" }, wantErr: core.ErrGmailResponse},
		{name: "first millisecond", change: func(w *messageHeaderWire) { w.Date = "1" }},
		{name: "last whole millisecond", change: func(w *messageHeaderWire) { w.Date = "9223372036854" }},
		{name: "before last millisecond", change: func(w *messageHeaderWire) { w.Date = "9223372036853" }},
		{name: "millisecond overflow", change: func(w *messageHeaderWire) { w.Date = "9223372036855" }, wantErr: core.ErrGmailResponse},
		{name: "below header limit", change: func(w *messageHeaderWire) { w.Payload.Headers = append(w.Payload.Headers, make([]headerWire, 28)...) }},
		{name: "at header limit", change: func(w *messageHeaderWire) { w.Payload.Headers = append(w.Payload.Headers, make([]headerWire, 29)...) }},
		{name: "above header limit before filtering", change: func(w *messageHeaderWire) { w.Payload.Headers = append(w.Payload.Headers, make([]headerWire, 30)...) }, wantErr: core.ErrGmailResponse},
		{name: "below label limit", change: func(w *messageHeaderWire) { w.Labels = append(w.Labels, make([]labelWire, 253)...) }},
		{name: "at label limit", change: func(w *messageHeaderWire) { w.Labels = append(w.Labels, make([]labelWire, 254)...) }},
		{name: "above label limit", change: func(w *messageHeaderWire) { w.Labels = append(w.Labels, make([]labelWire, 255)...) }, wantErr: core.ErrGmailResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			refresh := fixtureRefresh(t)
			wire := messageHeaderWire{ID: fixtureMessage, Thread: fixtureThread, Date: "1795708800000", Labels: []labelWire{labelInbox, labelUnread},
				Payload: metadataWire{Headers: []headerWire{{Name: "From", Value: from}, {Name: "Subject", Value: "Tender update"}, {Name: tc.extra, Value: tc.value}}}}
			if tc.change != nil {
				tc.change(&wire)
			}
			raw, err := json.Marshal(wire)
			if err != nil {
				t.Fatal(err)
			}
			server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
				if workspaceOAuthFixture(t, r, w, grantedTokenFixture()) {
					return
				}
				q := r.URL.Query()
				if r.Method != http.MethodGet || r.URL.Path != "/gmail/v1/users/me/messages/"+string(fixtureMessage) || q.Get("format") != "metadata" ||
					q.Get("fields") != "id,threadId,internalDate,labelIds,payload(headers(name,value))" ||
					!slices.Equal(q["metadataHeaders"], []string{"From", "Subject", "List-ID", "List-Unsubscribe", "List-Post", "Precedence"}) {
					t.Errorf("history request = %s %s, want GET with only sender, subject, bulk markers and envelope", r.Method, r.URL.RequestURI())
				}
				nativeFixtureWrite(t, w, http.StatusOK, raw)
			})
			access := nativeFixtureAccess(t, server, refresh)
			got, err := server.ReadHistoryMetadata().Execute(t.Context(), MessageReadRequest{Access: access, Policy: refresh.Policy, Thread: fixtureThread, Message: fixtureMessage})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("history error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				if got.Thread != "" || got.Header.ID != "" || got.InboxCandidate != nil {
					t.Fatalf("partial history on error = %+v", got)
				}
				return
			}
			h := got.Header
			if got.Validate() != nil || got.Thread != fixtureThread || h.ID != fixtureMessage || h.Subject != "Tender update" || !h.Unread || h.Sent || h.Sender.String() != "buyer@example.invalid" || h.SenderName != "Buyer" ||
				(got.InboxCandidate == nil) != tc.wantBulk || got.Reply != nil || got.Snippet != "" || len(got.ReplyTo)+len(h.Recipients.To)+len(h.Recipients.Cc)+len(h.Recipients.Bcc) != 0 {
				t.Fatalf("history = %+v, want bound unread buyer message without reply data, bulk=%t", got, tc.wantBulk)
			}
		})
	}
}

// FuzzGmailHistoryMetadata checks that unsolicited reply fields never change
// the observed message, even when they would invalidate a reply.
func FuzzGmailHistoryMetadata(f *testing.F) {
	f.Add("To", "buyer@example.net", false)
	f.Add("cC", strings.Repeat("a@example.net, ", 279)+"recipient@domain.org", true)
	f.Add("Reply-To", "bad\r\nFrom: other@example.net", false)
	f.Add("Message-ID", "<parent@example.net>", true)
	f.Add("Bcc", "", false)
	f.Fuzz(func(t *testing.T, name, value string, bulk bool) {
		if len(name) > 128 || len(value) > 8192 {
			return
		}
		switch strings.ToLower(name) {
		case "from", "subject", "list-id", "list-unsubscribe", "list-post", "precedence":
			return
		}
		mailbox, err := core.ParseOAuthEmail("owner@example.com")
		if err != nil {
			t.Fatal(err)
		}
		request := MessageReadRequest{Access: Access{mailbox: mailbox}, Thread: fixtureThread, Message: fixtureMessage}
		wire := messageHeaderWire{ID: fixtureMessage, Thread: fixtureThread, Date: "1795708800000", Labels: []labelWire{labelInbox},
			Payload: metadataWire{Headers: []headerWire{
				{Name: "From", Value: "Buyer <buyer@example.invalid>"},
				{Name: headerNameWire(name), Value: headerValueWire(value)},
				{Name: "Subject", Value: "Status"},
			}},
		}
		if bulk {
			wire.Payload.Headers = append(wire.Payload.Headers, headerWire{Name: "List-ID", Value: "list"})
		}
		got, err := wire.historyMetadata(request)
		h := got.Header
		if err != nil || got.Validate() != nil || got.Thread != fixtureThread || h.ID != fixtureMessage || h.Subject != "Status" || h.Sender.String() != "buyer@example.invalid" ||
			(got.InboxCandidate == nil) != bulk || got.Reply != nil || len(got.ReplyTo)+len(h.Recipients.To)+len(h.Recipients.Cc)+len(h.Recipients.Bcc) != 0 {
			t.Fatalf("history with unsolicited header = %+v, %v, want bound buyer message, bulk=%t", got, err, bulk)
		}
	})
}
