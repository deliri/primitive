package gmail

import (
	"context"
	"errors"
	"net/url"
	"strconv"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"github.com/deliri/primitive/v2026/temporal"
)

const (
	InboxMessagePageMaximum = 25
	inboxSearchMaximum      = int64(14 * 24 * temporal.NanosecondsPerHour)
	inboxMessageListFields  = "messages(id,threadId),nextPageToken"
)

// InboxMessageListRequest reads one page of INBOX message coordinates for a
// bounded [From, Before) interval. Preserve both instants across pages. Gmail
// search selects candidates at whole-second precision. Confirm the exact time
// and Inbox eligibility with ReadMessageMetadata before using a candidate.
type InboxMessageListRequest struct {
	Access Access
	Policy exchange.OperationPolicy
	After  PageToken
	From   temporal.Instant
	Before temporal.Instant
}

func (r InboxMessageListRequest) Validate() error {
	extent, err := r.Before.Since(r.From)
	if err != nil || extent.IsZero() || extent.Nanoseconds() > inboxSearchMaximum {
		return errors.Join(core.ErrGmailContract, err)
	}
	from, err := r.From.Nanoseconds()
	if err != nil || from < int64(temporal.NanosecondsPerSecond) {
		return errors.Join(core.ErrGmailContract, err)
	}
	return errors.Join(r.Access.Validate(), validatePolicy(r.Policy), r.After.Validate())
}

// MessageReference identifies a message and the thread to bind on metadata read.
type MessageReference struct {
	Thread  ThreadID
	Message MessageID
}

func (r MessageReference) Validate() error {
	return errors.Join(r.Thread.Validate(), r.Message.Validate())
}

// InboxMessagePage supplies at most InboxMessagePageMaximum coordinates in
// provider order. An empty page can still have a continuation.
type InboxMessagePage struct {
	Messages []MessageReference
	Next     PageToken
}

func (p InboxMessagePage) Validate() error {
	if len(p.Messages) > InboxMessagePageMaximum || p.Next.Validate() != nil {
		return core.ErrGmailResponse
	}
	var seen [InboxMessagePageMaximum]MessageID
	for i, ref := range p.Messages {
		if err := ref.Validate(); err != nil || duplicate(seen[:i], ref.Message) {
			return errors.Join(core.ErrGmailResponse, err)
		}
		seen[i] = ref.Message
	}
	return nil
}

// ListInboxMessages uses Gmail's read-only search scope and strict label filter.
// https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list
// https://developers.google.com/workspace/gmail/api/guides/filtering
func (c Client) ListInboxMessages(ctx context.Context, r InboxMessageListRequest) (InboxMessagePage, error) {
	if err := c.admit(ctx, r); err != nil {
		return InboxMessagePage{}, err
	}
	from, _ := r.From.Time()
	before, _ := r.Before.Time()
	// Include the seconds containing the caller's exact boundaries even if
	// Gmail treats its search endpoints as exclusive.
	query := "after:" + strconv.FormatInt(from.Unix()-1, 10) + " before:" + strconv.FormatInt(before.Unix()+1, 10)
	path := mailboxEndpoint + "/messages?labelIds=" + string(labelInbox) + "&maxResults=" +
		strconv.Itoa(InboxMessagePageMaximum) + "&fields=" + url.QueryEscape(inboxMessageListFields) + "&q=" + url.QueryEscape(query)
	if r.After != "" {
		path += "&pageToken=" + url.QueryEscape(string(r.After))
	}
	wire, err := readWithAccess[messageListWire](ctx, r.Access, mailboxRead{client: c, policy: r.Policy, path: path})
	if err != nil {
		return InboxMessagePage{}, err
	}
	return wire.inboxPage(r.After)
}

func (w messageListWire) inboxPage(after PageToken) (InboxMessagePage, error) {
	if len(w.Messages) > InboxMessagePageMaximum || w.Next != "" && w.Next == after {
		return InboxMessagePage{}, core.ErrGmailResponse
	}
	page := InboxMessagePage{Next: w.Next}
	for _, row := range w.Messages {
		page.Messages = append(page.Messages, MessageReference{Thread: row.Thread, Message: row.ID})
	}
	if err := page.Validate(); err != nil {
		return InboxMessagePage{}, err
	}
	return page, nil
}

func (InboxMessageListRequest) gmailProtocolFact() {}
func (InboxMessagePage) gmailSealedProjection()    {}
func (MessageReference) gmailSealedProjection()    {}
