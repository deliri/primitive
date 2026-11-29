package gmail

import (
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func TestGmailExactMetadataRefusesInvalidSnippetField(t *testing.T) {
	t.Parallel()
	const raw = `{"id":"message_b","threadId":"thread_a","internalDate":"1795708800000","snippet":{"unexpected":"synthetic"},"payload":{"headers":[{"name":"From","value":"sender@example.invalid"}]}}`
	server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
		nativeFixtureWrite(t, w, http.StatusOK, []byte(raw))
	})
	got, err := server.ReadMessageMetadata().Execute(t.Context(), MessageReadRequest{
		Access: fixtureAccess(t), Policy: fixturePolicy(t), Thread: fixtureThread, Message: fixtureMessage,
	})
	if !errors.Is(err, core.ErrGmailResponse) || got.Thread != "" {
		t.Fatal("non-text snippet must produce a typed refusal with no metadata")
	}
}

func TestGmailExactMetadataReturnsBoundedSnippet(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name string
		raw  snippetWire
		want MessageSnippet
	}{
		{name: "entities and whitespace", raw: " \tHello &amp;\r\n &#x1F600;&nbsp;&nbsp;ready&#9;now   ", want: "Hello & 😀 ready now"},
		{name: "removed controls", raw: "first\x00&rlm;\u202esecond", want: "firstsecond"},
		{name: "plain angle brackets", raw: " &lt;example&gt; ", want: "<example>"},
		{name: "normalizes before bounding", raw: snippetWire(strings.Repeat("&amp;", 160) + "x"), want: MessageSnippet(strings.Repeat("&", 160))},
		{name: "ascii one over", raw: snippetWire(strings.Repeat("a", 161)), want: MessageSnippet(strings.Repeat("a", 160))},
		{name: "unicode exact byte bound", raw: snippetWire(strings.Repeat("😀", 160)), want: MessageSnippet(strings.Repeat("😀", 160))},
		{name: "unicode one over", raw: snippetWire(strings.Repeat("😀", 161)), want: MessageSnippet(strings.Repeat("😀", 160))},
		{name: "truncation trims separator", raw: snippetWire(strings.Repeat("a", 159) + " last"), want: MessageSnippet(strings.Repeat("a", 159))},
		{name: "whitespace only", raw: " \t&nbsp;\n "},
		{name: "empty"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			wire := messageMetadataWire{
				messageHeaderWire: messageHeaderWire{
					ID: fixtureMessage, Thread: fixtureThread, Date: "1795708800000", Labels: []labelWire{labelInbox},
					Payload: metadataWire{Headers: []headerWire{
						{Name: "From", Value: "=?utf-8?q?=C3=89lodie_Example?= <sender@example.invalid>"},
						{Name: "To", Value: fixtureMailbox},
						{Name: "Message-ID", Value: "<parent@example.invalid>"},
					}},
				},
				Snippet: row.raw,
			}
			raw := encodeFixture(t, wire)
			var calls atomic.Int32
			server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				query := r.URL.Query()
				if r.Method != http.MethodGet || r.URL.Path != "/gmail/v1/users/me/messages/"+string(fixtureMessage) ||
					query.Get("format") != "metadata" ||
					query.Get("fields") != "id,threadId,internalDate,labelIds,snippet,payload(headers(name,value))" {
					t.Error("expected the exact header and snippet field mask")
				}
				nativeFixtureWrite(t, w, http.StatusOK, raw)
			})
			got, err := server.ReadMessageMetadata().Execute(t.Context(), MessageReadRequest{
				Access: fixtureAccess(t), Policy: fixturePolicy(t), Thread: fixtureThread, Message: fixtureMessage,
			})
			if err != nil || got.Validate() != nil || calls.Load() != 1 || got.Snippet != row.want {
				t.Fatalf("preview projection failed: snippet matches = %t, requests = %d, error = %v", got.Snippet == row.want, calls.Load(), err)
			}
			if got.Header.Sender.String() != "sender@example.invalid" || got.Header.SenderName != "Élodie Example" ||
				got.InboxCandidate == nil || got.InboxCandidate.SenderName != got.Header.SenderName ||
				len(got.Header.Recipients.To) != 1 || got.Header.Recipients.To[0].Address.String() != fixtureMailbox ||
				got.Reply == nil || got.Reply.ParentRFCID != "<parent@example.invalid>" {
				t.Fatal("preview changed the author, destinations, Inbox admission or parent binding")
			}
		})
	}
}

func TestGmailThreadProjectsOnlyAdmittedSenderNames(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name   string
		from   headerValueWire
		want   RecipientName
		sender string
	}{
		{name: "quoted", from: `"First, Buyer" <sender@example.invalid>`, want: "First, Buyer", sender: "sender@example.invalid"},
		{name: "encoded", from: "=?utf-8?q?=C3=89lodie_Example?= <sender@example.invalid>", want: "Élodie Example", sender: "sender@example.invalid"},
		{name: "plain address", from: "sender@example.invalid", sender: "sender@example.invalid"},
		{name: "overlong name", from: headerValueWire(strings.Repeat("x", recipientNameMaximumBytes+1) + " <sender@example.invalid>"), sender: "sender@example.invalid"},
		{name: "encoded control", from: "=?utf-8?q?example=00name?= <sender@example.invalid>", sender: "sender@example.invalid"},
		{name: "ambiguous From", from: "sender@example.invalid, another@example.invalid"},
		{name: "malformed From", from: "not a mailbox"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			wire := fixtureThreadWire()
			wire.Messages = wire.Messages[:1]
			wire.Messages[0].Payload.Headers = []headerWire{{Name: "From", Value: row.from}, {Name: "To", Value: fixtureMailbox}}
			raw := encodeFixture(t, wire)
			server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/gmail/v1/users/me/threads/"+string(fixtureThread) || strings.Contains(r.URL.Query().Get("fields"), "snippet") {
					t.Error("thread read did not keep its header-only field mask")
				}
				nativeFixtureWrite(t, w, http.StatusOK, raw)
			})
			got, err := server.ReadThread().Execute(t.Context(), ThreadReadRequest{
				Access: fixtureAccess(t), Policy: fixturePolicy(t), Thread: fixtureThread,
			})
			if err != nil || len(got.Messages) != 1 {
				t.Fatalf("thread did not yield its single header: %v", err)
			}
			header := got.Messages[0]
			if header.SenderName != row.want || header.Sender.String() != row.sender || len(header.Recipients.To) != 1 ||
				header.Recipients.To[0].Address.String() != fixtureMailbox {
				t.Fatal("thread displayed an unadmitted sender name or changed the addresses")
			}
		})
	}
}

func TestGmailMessageSnippetValidate(t *testing.T) {
	t.Parallel()
	for _, raw := range []MessageSnippet{"", "A & B", "<example>", MessageSnippet(strings.Repeat("😀", 160))} {
		if err := raw.Validate(); err != nil {
			t.Fatal("valid plain text failed admission")
		}
	}
	for _, raw := range []MessageSnippet{
		" leading", "trailing ", "repeat  space", "two\nlines", "two\u00a0words",
		"control\x00", "bidi\u202e", "\xff", MessageSnippet(strings.Repeat("x", 161)), MessageSnippet(strings.Repeat("😀", 161)),
	} {
		if !errors.Is(raw.Validate(), core.ErrGmailResponse) {
			t.Fatal("invalid plain text escaped admission")
		}
	}
}
