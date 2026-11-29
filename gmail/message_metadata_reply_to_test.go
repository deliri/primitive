package gmail

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func TestGmailExactMetadataRefusesDuplicateReplyTo(t *testing.T) {
	t.Parallel()
	const raw = `{"id":"message_b","threadId":"thread_a","internalDate":"1795708800000","payload":{"headers":[{"name":"From","value":"sender@example.invalid"},{"name":"Reply-To","value":"first@example.invalid"},{"name":"rEPLY-tO","value":"second@example.invalid"}]}}`
	server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
		nativeFixtureWrite(t, w, http.StatusOK, []byte(raw))
	})
	got, err := server.ReadMessageMetadata().Execute(t.Context(), MessageReadRequest{
		Access: fixtureAccess(t), Policy: fixturePolicy(t), Thread: fixtureThread, Message: fixtureMessage,
	})
	if !errors.Is(err, core.ErrGmailResponse) || got.Thread != "" {
		t.Fatalf("exact metadata = (%q, %v), want typed refusal and no message", got.Thread, err)
	}
}

func TestGmailExactMetadataProjectsBoundedReplyTo(t *testing.T) {
	t.Parallel()
	const target = "reply@example.invalid"
	addresses := make([]string, RecipientsMaximum+1)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("reply-%02d@example.invalid", i)
	}
	for _, row := range []struct {
		name    string
		present bool
		value   string
		want    []string
		wantErr error
	}{
		{name: "absent"},
		{name: "single", present: true, value: target, want: []string{target}},
		{name: "folded ordered named list", present: true, value: "=?utf-8?q?=C3=89lodie?= <" + target + ">,\r\n\tsecond@example.invalid", want: []string{target, "second@example.invalid"}},
		{name: "group", present: true, value: "Dispatch: " + target + ";", want: []string{target}},
		{name: "maximum count", present: true, value: strings.Join(addresses[:RecipientsMaximum], ", "), want: addresses[:RecipientsMaximum]},
		{name: "maximum bytes", present: true, value: strings.Repeat(" ", RecipientHeaderMaximumBytes-len(target)) + target, want: []string{target}},
		{name: "over count", present: true, value: strings.Join(addresses, ", "), wantErr: core.ErrExchangeBodyLimit},
		{name: "over bytes", present: true, value: strings.Repeat(" ", RecipientHeaderMaximumBytes-len(target)+1) + target, wantErr: core.ErrExchangeBodyLimit},
		{name: "empty", present: true, wantErr: core.ErrGmailResponse},
		{name: "blank", present: true, value: " \t", wantErr: core.ErrGmailResponse},
		{name: "empty group", present: true, value: "Dispatch:;", wantErr: core.ErrGmailResponse},
		{name: "missing domain", present: true, value: "invalid-reply", wantErr: core.ErrGmailResponse},
		{name: "malformed second mailbox", present: true, value: target + ", invalid-reply", wantErr: core.ErrGmailResponse},
		{name: "injected header", present: true, value: target + "\r\nBcc: extra@example.invalid", wantErr: core.ErrGmailResponse},
		{name: "control", present: true, value: "Fixture\x00 <" + target + ">", wantErr: core.ErrGmailResponse},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			wire := messageHeaderWire{
				ID: fixtureMessage, Thread: fixtureThread, Date: "1795708800000", Labels: []labelWire{labelInbox},
				Payload: metadataWire{Headers: []headerWire{
					{Name: "From", Value: "Author <sender@example.invalid>"},
					{Name: "To", Value: fixtureMailbox},
					{Name: "Cc", Value: "copy@example.invalid"},
					{Name: "Subject", Value: "Synthetic parent"},
					{Name: "Message-ID", Value: "<parent@example.invalid>"},
					{Name: "References", Value: "<first@example.invalid>"},
				}},
			}
			if row.present {
				wire.Payload.Headers = append(wire.Payload.Headers, headerWire{Name: "rEpLy-To", Value: headerValueWire(row.value)})
			}
			raw := encodeFixture(t, wire)
			var calls atomic.Int32
			server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				headers := []string{"From", "Subject", "To", "Cc", "Bcc", "Message-ID", "References",
					"In-Reply-To", "Reply-To", "List-ID", "List-Unsubscribe", "List-Post", "Precedence"}
				if r.Method != http.MethodGet || r.URL.Path != "/gmail/v1/users/me/messages/"+string(fixtureMessage) ||
					query.Get("format") != "metadata" || query.Get("fields") != "id,threadId,internalDate,labelIds,snippet,payload(headers(name,value))" ||
					!slices.Equal(query["metadataHeaders"], headers) {
					t.Error("expected one exact metadata GET requesting the established headers and Reply-To")
				}
				calls.Add(1)
				nativeFixtureWrite(t, w, http.StatusOK, raw)
			})
			got, err := server.ReadMessageMetadata().Execute(t.Context(), MessageReadRequest{
				Access: fixtureAccess(t), Policy: fixturePolicy(t), Thread: fixtureThread, Message: fixtureMessage,
			})
			if calls.Load() != 1 {
				t.Fatalf("metadata requests = %d, want one", calls.Load())
			}
			if row.wantErr != nil {
				if !errors.Is(err, row.wantErr) || !errors.Is(err, core.ErrGmailResponse) ||
					got.Thread != "" || got.Header.ID != "" || got.Reply != nil || got.ReplyTo != nil {
					t.Fatalf("metadata refusal = %v, want %v and no message", err, row.wantErr)
				}
				return
			}
			if err != nil || got.Validate() != nil || got.Thread != fixtureThread || got.Header.ID != fixtureMessage ||
				got.Header.Sender.String() != "sender@example.invalid" || got.Reply == nil ||
				got.Reply.ParentRFCID != "<parent@example.invalid>" ||
				!slices.Equal(got.Reply.References, []InternetMessageID{"<first@example.invalid>"}) ||
				got.InboxCandidate == nil || got.InboxCandidate.SenderName != "Author" {
				t.Fatalf("exact source metadata changed: %v", err)
			}
			recipients := got.Header.Recipients
			if len(recipients.To) != 1 || recipients.To[0].Address.String() != fixtureMailbox ||
				len(recipients.Cc) != 1 || recipients.Cc[0].Address.String() != "copy@example.invalid" || recipients.Bcc != nil {
				t.Fatal("original recipients changed")
			}
			if len(got.ReplyTo) != len(row.want) || (row.want == nil && got.ReplyTo != nil) {
				t.Fatalf("Reply-To length = %d, want %d", len(got.ReplyTo), len(row.want))
			}
			for i, want := range row.want {
				if got.ReplyTo[i].Address.String() != want {
					t.Fatalf("Reply-To address %d lost its value or order", i)
				}
			}
			if row.name == "folded ordered named list" && got.ReplyTo[0].Name != "Élodie" {
				t.Fatal("Reply-To display name was lost")
			}
		})
	}
}

func FuzzGmailExactReplyToHeader(f *testing.F) {
	first := (&mail.Address{Address: "first@example.invalid", Name: "First, Example"}).String()
	f.Add(first, uint8(1))
	f.Add(first+",\r\n second@example.invalid", uint8(1))
	f.Add(first, uint8(0))
	f.Add(first, uint8(2))
	f.Add(":", uint8(1))
	f.Add("Extra:;", uint8(1))
	f.Add("reply@example.invalid\r\nBcc: extra@example.invalid", uint8(1))
	f.Fuzz(func(t *testing.T, raw string, count uint8) {
		wire := messageHeaderWire{Payload: metadataWire{Headers: []headerWire{{Name: "To", Value: "original@example.invalid"}}}}
		headerCount := int(count % 3)
		if headerCount > 0 {
			wire.Payload.Headers = append(wire.Payload.Headers, headerWire{Name: "rEpLy-To", Value: headerValueWire(raw)})
		}
		if headerCount == 2 {
			wire.Payload.Headers = append(wire.Payload.Headers, headerWire{Name: "Reply-To", Value: headerValueWire(first)})
		}
		got, err := wire.replyToRecipients()
		switch headerCount {
		case 0:
			if err != nil || got != nil {
				t.Fatal("absent Reply-To must remain absent")
			}
		case 2:
			if !errors.Is(err, core.ErrGmailResponse) || got != nil {
				t.Fatal("duplicate Reply-To must refuse the entire list")
			}
		case 1:
			if err != nil {
				if !errors.Is(err, core.ErrGmailResponse) || got != nil {
					t.Fatal("malformed Reply-To must refuse the entire list with a typed error")
				}
				return
			}
			if len(raw) > RecipientHeaderMaximumBytes || len(got) == 0 || len(got) > RecipientsMaximum {
				t.Fatal("accepted Reply-To escaped the address-list bounds")
			}
			if strings.ContainsAny(strings.NewReplacer("\r\n ", "", "\r\n\t", "").Replace(raw), "\r\n\x00") {
				t.Fatal("accepted Reply-To retained a forbidden control byte")
			}
			for _, recipient := range got {
				if err := recipient.Validate(); err != nil {
					t.Fatal("accepted invalid mailbox")
				}
				canonical := (&mail.Address{Address: recipient.Address.String()}).String()
				parsed, err := mail.ParseAddress(canonical)
				if err != nil || parsed.Address != recipient.Address.String() {
					t.Fatal("typed mailbox lost its canonical address")
				}
			}
		}
	})
}
