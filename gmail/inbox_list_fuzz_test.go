package gmail

import (
	"errors"
	"regexp"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func FuzzGmailInboxMessagesResponse(f *testing.F) {
	f.Add([]byte(`{"messages":[{"id":"msg1","threadId":"thread2"}],"nextPageToken":"continue"}`))
	f.Add([]byte(`{"nextPageToken":"empty-page"}`))
	f.Add([]byte(`{"nextPageToken":"retained"}`))
	f.Add([]byte(`{"messages":[{"id":"msg1","threadId":null}]}`))
	f.Add(inboxListExtentFixture(f, 25))
	f.Add(inboxListExtentFixture(f, 26))
	f.Add([]byte(`{"resultSizeEstimate":0}`))

	providerID := regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	providerToken := regexp.MustCompile(`^[!-~]{0,512}$`)
	f.Fuzz(func(t *testing.T, raw []byte) {
		wire, err := decodeProvider[messageListWire](raw)
		if err != nil {
			if !errors.Is(err, core.ErrGmailResponse) {
				t.Fatalf("untyped provider decode failure: %v", err)
			}
			return
		}
		const after PageToken = "retained"
		page, err := wire.inboxPage(after)
		valid := len(wire.Messages) <= 25 && wire.Next != after && providerToken.MatchString(string(wire.Next))
		seen := make(map[MessageID]struct{}, min(25, len(wire.Messages)))
		for _, row := range wire.Messages {
			if !valid {
				break
			}
			_, duplicate := seen[row.ID]
			valid = !duplicate && providerID.MatchString(string(row.ID)) && providerID.MatchString(string(row.Thread))
			seen[row.ID] = struct{}{}
		}
		if !valid {
			if !errors.Is(err, core.ErrGmailResponse) || page.Messages != nil || page.Next != "" {
				t.Fatal("invalid provider page escaped without an atomic refusal")
			}
			return
		}
		if err != nil || page.Next != wire.Next || len(page.Messages) != len(wire.Messages) {
			t.Fatalf("valid page failed to project: %v", err)
		}
		for i, ref := range page.Messages {
			if ref.Message != wire.Messages[i].ID || ref.Thread != wire.Messages[i].Thread {
				t.Fatal("list returned different coordinates or ordering")
			}
		}
	})
}
