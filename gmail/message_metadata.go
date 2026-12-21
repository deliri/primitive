package gmail

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/deliri/primitive/v2026/core"
)

const historyMetadataQuery = "?format=metadata&metadataHeaders=From&metadataHeaders=Subject&metadataHeaders=List-ID&metadataHeaders=List-Unsubscribe&metadataHeaders=List-Post&metadataHeaders=Precedence&fields=id,threadId,internalDate,labelIds,payload(headers(name,value))"

const replyMetadataQuery = "?format=metadata&metadataHeaders=From&metadataHeaders=Subject&metadataHeaders=To&metadataHeaders=Cc&metadataHeaders=Bcc&metadataHeaders=Message-ID&metadataHeaders=References&metadataHeaders=In-Reply-To&metadataHeaders=Reply-To&metadataHeaders=List-ID&metadataHeaders=List-Unsubscribe&metadataHeaders=List-Post&metadataHeaders=Precedence&fields=id,threadId,internalDate,labelIds,snippet,payload(headers(name,value))"

// MessageMetadata supplies the exact message header and, when supported by
// the parent's headers, a typed reply reference. Snippet is Gmail's optional
// short preview. The response mask excludes body fields.
type MessageMetadata struct {
	Thread ThreadID
	Header MessageHeader
	Reply  *ReplyReference
	// ReplyTo is the ordered list from Reply-To, nil when the header is absent.
	ReplyTo        []Recipient
	InboxCandidate *InboxCandidateMetadata
	Snippet        MessageSnippet
}

// InboxCandidateMetadata is present for incoming Inbox mail without an
// explicit bulk marker. The address, time and IDs remain on MessageMetadata.
type InboxCandidateMetadata struct {
	SenderName RecipientName
}

// https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages#Message
type messageMetadataWire struct {
	messageHeaderWire
	Snippet snippetWire `json:"snippet"`
}

type snippetWire string

func (messageMetadataWire) gmailInternalFlow() {}

func (m MessageMetadata) Validate() error {
	if m.InboxCandidate != nil {
		sender := Recipient{Address: m.Header.Sender, Name: m.InboxCandidate.SenderName}
		if m.Header.Sent || sender.Validate() != nil {
			return core.ErrGmailBinding
		}
	}
	if m.Reply != nil {
		if m.Reply.Thread != m.Thread || m.Reply.Parent != m.Header.ID || m.Reply.ParentSubject != m.Header.Subject {
			return core.ErrGmailBinding
		}
		if err := m.Reply.Validate(); err != nil {
			return err
		}
	}
	return errors.Join(m.Thread.Validate(), m.Header.Validate(), (Recipients{To: m.ReplyTo}).Validate(), m.Snippet.Validate())
}

// ReadHistoryMetadata binds a history addition to its message and inbox
// eligibility. It never requests recipients, reply references or previews.
func (c Client) ReadHistoryMetadata(ctx context.Context, r MessageReadRequest) (MessageMetadata, error) {
	if err := c.admit(ctx, r); err != nil {
		return MessageMetadata{}, err
	}
	path := mailboxEndpoint + "/messages/" + string(r.Message) + historyMetadataQuery
	wire, err := readWithAccess[messageHeaderWire](ctx, r.Access, mailboxRead{client: c, policy: r.Policy, path: path})
	if err != nil {
		return MessageMetadata{}, err
	}
	return wire.historyMetadata(r)
}

func (w messageHeaderWire) historyMetadata(r MessageReadRequest) (MessageMetadata, error) {
	// Enforce the envelope bound before discarding unsolicited fields.
	// A provider returning extra reply headers must not stall a history page.
	if len(w.Payload.Headers) > messageHeaderMaximum {
		return MessageMetadata{}, core.ErrGmailResponse
	}
	headers := w.Payload.Headers
	w.Payload.Headers = nil
	for _, h := range headers {
		switch strings.ToLower(string(h.Name)) {
		case "from", "subject", "list-id", "list-unsubscribe", "list-post", "precedence":
			w.Payload.Headers = append(w.Payload.Headers, h)
		}
	}
	return (messageMetadataWire{messageHeaderWire: w}).messageMetadata(r)
}

// https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/get
func (c Client) ReadMessageMetadata(ctx context.Context, r MessageReadRequest) (MessageMetadata, error) {
	if err := c.admit(ctx, r); err != nil {
		return MessageMetadata{}, err
	}
	path := mailboxEndpoint + "/messages/" + string(r.Message) + replyMetadataQuery
	wire, err := readWithAccess[messageMetadataWire](ctx, r.Access, mailboxRead{client: c, policy: r.Policy, path: path})
	if err != nil {
		return MessageMetadata{}, err
	}
	return wire.messageMetadata(r)
}

func (w messageMetadataWire) messageMetadata(r MessageReadRequest) (MessageMetadata, error) {
	if w.ID != r.Message || w.Thread != r.Thread || slices.Contains(w.Labels, labelDraft) {
		return MessageMetadata{}, core.ErrGmailBinding
	}
	header, err := w.project(r.Access.Mailbox())
	if err != nil {
		return MessageMetadata{}, err
	}
	replyTo, err := w.replyToRecipients()
	if err != nil {
		return MessageMetadata{}, err
	}
	out := MessageMetadata{
		Thread: w.Thread, Header: header, ReplyTo: replyTo, Snippet: projectSnippet(w.Snippet),
		InboxCandidate: w.inboxCandidate(header, r.Access.Mailbox()),
	}
	if reply, ok := w.parentReference(header.Subject); ok {
		out.Reply = &reply
	}
	if err := out.Validate(); err != nil {
		return MessageMetadata{}, err
	}
	return out, nil
}

// RFC 5322 section 3.6.2 defines one optional Reply-To address list.
func (w messageHeaderWire) replyToRecipients() ([]Recipient, error) {
	raw, present, err := w.findHeader("Reply-To")
	if err != nil || !present {
		return nil, err
	}
	recipients, err := parseRecipientHeader(raw, RecipientsMaximum, false)
	if err != nil {
		return nil, err
	}
	if len(recipients) == 0 {
		return nil, core.ErrGmailResponse
	}
	return recipients, nil
}

const (
	labelInbox labelWire = "INBOX"
	labelSpam  labelWire = "SPAM"
	labelTrash labelWire = "TRASH"
)

func (w messageHeaderWire) inboxCandidate(header MessageHeader, mailbox core.OAuthEmail) *InboxCandidateMetadata {
	sender := Recipient{Address: header.Sender}
	if header.Sent || sender.Validate() != nil || strings.EqualFold(header.Sender.String(), mailbox.String()) ||
		!slices.Contains(w.Labels, labelInbox) || slices.Contains(w.Labels, labelSpam) || slices.Contains(w.Labels, labelTrash) {
		return nil
	}
	if slices.ContainsFunc(w.Payload.Headers, bulkInboxHeader) {
		return nil
	}
	return &InboxCandidateMetadata{SenderName: header.SenderName}
}

func bulkInboxHeader(h headerWire) bool {
	value := strings.TrimSpace(string(h.Value))
	switch strings.ToLower(string(h.Name)) {
	case "list-id", "list-unsubscribe", "list-post":
		return value != ""
	case "precedence":
		switch strings.ToLower(value) {
		case "bulk", "list", "junk":
			return true
		}
	}
	return false
}

// RFC 5322 derives References from the parent's References, or from a single
// In-Reply-To when References is absent, then appends the parent's Message-ID.
func (w messageHeaderWire) parentReference(subject Subject) (ReplyReference, bool) {
	rfc, rfcErr := w.oneHeader("Message-ID")
	raw, chainErr := w.oneHeader("References")
	if rfcErr != nil || chainErr != nil {
		return ReplyReference{}, false
	}
	chain, err := unfoldRecipientHeader(string(raw))
	if err != nil {
		return ReplyReference{}, false
	}
	fields := strings.Fields(chain)
	if len(fields) == 0 {
		rawFallback, err := w.oneHeader("In-Reply-To")
		if err != nil {
			return ReplyReference{}, false
		}
		fallback, err := unfoldRecipientHeader(string(rawFallback))
		if err != nil {
			return ReplyReference{}, false
		}
		if ids := strings.Fields(fallback); len(ids) == 1 {
			fields = ids
		}
	}
	if len(fields) >= replyReferencesMaximum {
		return ReplyReference{}, false
	}
	reply := ReplyReference{Thread: w.Thread, Parent: w.ID, ParentRFCID: InternetMessageID(rfc), ParentSubject: subject}
	for _, id := range fields {
		reply.References = append(reply.References, InternetMessageID(id))
	}
	if reply.Validate() != nil {
		return ReplyReference{}, false
	}
	return reply, true
}

func (MessageMetadata) gmailSealedProjection()        {}
func (InboxCandidateMetadata) gmailSealedProjection() {}
