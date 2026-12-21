package gmail

import (
	"encoding/base64"
	"errors"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

type threadReferenceWire struct {
	ID ThreadID `json:"id"`
}

// threads.list omits message objects. An estimated result size is not a
// count for the admitted page.
// https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.threads/list
type threadPageWire struct {
	Threads []threadReferenceWire `json:"threads"`
	Next    PageToken             `json:"nextPageToken"`
}

func (w threadPageWire) project(request ThreadListRequest) (ThreadPage, error) {
	if len(w.Threads) > int(request.Limit) || w.Next != "" && w.Next == request.After {
		return ThreadPage{}, core.ErrGmailResponse
	}
	page := ThreadPage{Threads: make([]ThreadID, 0, len(w.Threads)), Next: w.Next}
	for _, ref := range w.Threads {
		page.Threads = append(page.Threads, ref.ID)
	}
	if err := page.Validate(); err != nil {
		return ThreadPage{}, errors.Join(core.ErrGmailResponse, err)
	}
	return page, nil
}

type threadWire struct {
	ID       ThreadID            `json:"id"`
	Messages []messageHeaderWire `json:"messages"`
}

// internalDate is a decimal string representing epoch milliseconds. Gmail
// supplies independent message and thread IDs and the requested MIME headers.
// https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages#Message
type messageHeaderWire struct {
	ID      MessageID        `json:"id"`
	Thread  ThreadID         `json:"threadId"`
	Date    internalDateWire `json:"internalDate"`
	Labels  []labelWire      `json:"labelIds"`
	Payload metadataWire     `json:"payload"`
}

type metadataWire struct {
	Headers []headerWire `json:"headers"`
}

type headerWire struct {
	Name  headerNameWire  `json:"name"`
	Value headerValueWire `json:"value"`
}

type internalDateWire string
type labelWire string
type headerNameWire string
type headerValueWire string

const (
	messageHeaderMaximum           = 32
	labelDraft           labelWire = "DRAFT"
	labelUnread          labelWire = "UNREAD"
	labelSent            labelWire = "SENT"
)

func (w threadWire) project(request ThreadID, mailbox core.OAuthEmail) (Thread, error) {
	if w.ID != request {
		return Thread{}, core.ErrGmailBinding
	}
	if len(w.Messages) > ThreadMessageMaximum {
		return Thread{}, errors.Join(core.ErrGmailResponse, core.ErrExchangeBodyLimit)
	}
	out := Thread{ID: w.ID, Messages: make([]MessageHeader, 0, len(w.Messages))}
	for _, row := range w.Messages {
		if row.Thread != w.ID {
			return Thread{}, core.ErrGmailBinding
		}
		if slices.Contains(row.Labels, labelDraft) {
			continue
		}
		header, err := row.project(mailbox)
		if err != nil {
			return Thread{}, err
		}
		out.Messages = append(out.Messages, header)
	}
	if err := out.Validate(); err != nil {
		return Thread{}, errors.Join(core.ErrGmailResponse, err)
	}
	return out, nil
}

func (w messageHeaderWire) project(mailbox core.OAuthEmail) (MessageHeader, error) {
	if len(w.Payload.Headers) > messageHeaderMaximum || len(w.Labels) > 256 {
		return MessageHeader{}, core.ErrGmailResponse
	}
	at, err := projectDate(w.Date)
	if err != nil {
		return MessageHeader{}, err
	}
	out := MessageHeader{ID: w.ID, At: at, Unread: slices.Contains(w.Labels, labelUnread), Sent: slices.Contains(w.Labels, labelSent)}
	var seenFrom, seenSubject, seenTo, seenCc, seenBcc, repeatedBcc bool
	var to, cc, bcc headerValueWire
	for _, header := range w.Payload.Headers {
		switch {
		case strings.EqualFold(string(header.Name), "From"):
			if seenFrom {
				return MessageHeader{}, core.ErrGmailResponse
			}
			seenFrom = true
			var sender Recipient
			sender, err = projectSender(header.Value)
			out.Sender, out.SenderName = sender.Address, sender.Name
		case strings.EqualFold(string(header.Name), "Subject"):
			if seenSubject {
				return MessageHeader{}, core.ErrGmailResponse
			}
			seenSubject = true
			var subject string
			subject, err = new(mime.WordDecoder).DecodeHeader(string(header.Value))
			out.Subject = Subject(subject)
		case strings.EqualFold(string(header.Name), "To"):
			if seenTo {
				return MessageHeader{}, core.ErrGmailResponse
			}
			seenTo, to = true, header.Value
		case strings.EqualFold(string(header.Name), "Cc"):
			if seenCc {
				return MessageHeader{}, core.ErrGmailResponse
			}
			seenCc, cc = true, header.Value
		case strings.EqualFold(string(header.Name), "Bcc"):
			repeatedBcc, seenBcc, bcc = seenBcc, true, header.Value
		}
		if err != nil {
			return MessageHeader{}, core.ErrGmailResponse
		}
	}
	if seenTo {
		out.Recipients.To, err = parseRecipientHeader(to, RecipientsMaximum, false)
		if err != nil {
			return MessageHeader{}, err
		}
	}
	if seenCc {
		out.Recipients.Cc, err = parseRecipientHeader(cc, RecipientsMaximum-len(out.Recipients.To), false)
		if err != nil {
			return MessageHeader{}, err
		}
	}
	// Gmail applies SENT at the message level. Bcc is projected only for
	// that label and an exact From match to the independently bound mailbox.
	// https://developers.google.com/workspace/gmail/api/guides/labels
	if seenBcc && out.Sent && mailbox != (core.OAuthEmail{}) &&
		strings.EqualFold(out.Sender.String(), mailbox.String()) {
		if repeatedBcc {
			return MessageHeader{}, core.ErrGmailResponse
		}
		// RFC 5322 expressly permits an empty Bcc field.
		out.Recipients.Bcc, err = parseRecipientHeader(bcc, RecipientsMaximum-len(out.Recipients.To)-len(out.Recipients.Cc), true)
		if err != nil {
			return MessageHeader{}, err
		}
	}
	if err := out.Validate(); err != nil {
		return MessageHeader{}, errors.Join(core.ErrGmailResponse, err)
	}
	return out, nil
}

func projectSender(value headerValueWire) (Recipient, error) {
	if len(value) > subjectMaximumBytes {
		return Recipient{}, core.ErrGmailResponse
	}
	sender, err := mail.ParseAddress(string(value))
	if err != nil {
		// Multi-author, legacy or malformed From is not a usable match.
		return Recipient{}, nil
	}
	address, err := core.ParseOAuthEmail(sender.Address)
	if err != nil {
		return Recipient{}, core.ErrGmailResponse
	}
	out := Recipient{Address: address, Name: RecipientName(sender.Name)}
	if out.Validate() != nil {
		out.Name = ""
	}
	return out, nil
}

func projectDate(raw internalDateWire) (temporal.Instant, error) {
	millis, err := strconv.ParseUint(string(raw), 10, 64)
	if err != nil || millis == 0 || millis > math.MaxInt64/temporal.NanosecondsPerMillisecond || strconv.FormatUint(millis, 10) != string(raw) {
		return temporal.Instant{}, core.ErrGmailResponse
	}
	return temporal.InstantFromNanoseconds(int64(millis * temporal.NanosecondsPerMillisecond)), nil
}

type messageWire struct {
	Labels  []labelWire  `json:"labelIds"`
	ID      MessageID    `json:"id"`
	Thread  ThreadID     `json:"threadId"`
	Payload mimePartWire `json:"payload"`
}

type mimePartWire struct {
	Type     mimeTypeWire   `json:"mimeType"`
	Headers  []headerWire   `json:"headers"`
	Filename fileNameWire   `json:"filename"`
	Body     mimeBodyWire   `json:"body"`
	Parts    []mimePartWire `json:"parts"`
}

// Gmail body data uses base64url. An attachment has a separate ID and size
// instead; its bytes are fetched by ReadAttachment.
// https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages.attachments#MessagePartBody
type mimeBodyWire struct {
	Data         base64URLWire `json:"data"`
	AttachmentID AttachmentID  `json:"attachmentId,omitzero"`
	Size         int64         `json:"size,omitzero"`
}

type mimeTypeWire string
type fileNameWire string
type base64URLWire string

func (w messageWire) project(request MessageReadRequest) (Message, error) {
	if w.ID != request.Message || w.Thread != request.Thread || slices.Contains(w.Labels, labelDraft) {
		return Message{}, core.ErrGmailBinding
	}
	out := Message{ID: w.ID, Thread: w.Thread, Kind: BodyUnavailable}
	if err := w.Payload.collectBody(0, &out); err != nil {
		return Message{}, err
	}
	if err := w.Payload.collectAttachments("", 0, &out.Attachments); err != nil {
		return Message{}, err
	}
	if out.Text != "" {
		out.Kind = BodyPlainText
	} else if out.HTML != "" {
		out.Kind = BodyHTML
	}
	if err := out.Validate(); err != nil {
		return Message{}, errors.Join(core.ErrGmailResponse, err)
	}
	return out, nil
}

func (part mimePartWire) collectBody(depth int, out *Message) error {
	if part.Filename != "" {
		return nil
	}
	switch part.Type {
	case "text/plain", "text/html":
		if part.Body.Data == "" || part.Type == "text/plain" && out.Text != "" || part.Type == "text/html" && out.HTML != "" {
			return nil
		}
		ascii, err := part.validateContentType(false)
		if err != nil {
			return err
		}
		body, err := part.Body.Data.decodeText(ascii)
		if err != nil {
			return err
		}
		if part.Type == "text/plain" {
			out.Text = PlainText(body)
		} else {
			out.HTML = HTMLText(body)
		}
	case "multipart/alternative", "multipart/mixed", "multipart/related", "multipart/signed":
		if _, err := part.validateContentType(true); err != nil {
			return err
		}
		if depth < 3 {
			for _, child := range part.Parts {
				if err := child.collectBody(depth+1, out); err != nil {
					return err
				}
				if out.Text != "" && out.HTML != "" {
					break
				}
			}
		}
	}
	return nil
}

// Gmail returns a parsed tree. Older replies can omit part headers, but
// an explicit Content-Type has to agree with the tree and admit the bytes.
func (part mimePartWire) validateContentType(container bool) (ascii bool, err error) {
	var contentType headerValueWire
	var found bool
	for _, header := range part.Headers {
		if !strings.EqualFold(string(header.Name), "Content-Type") {
			continue
		}
		if found {
			return false, core.ErrGmailResponse
		}
		found, contentType = true, header.Value
	}
	if !found {
		return false, nil
	}
	media, params, err := mime.ParseMediaType(string(contentType))
	if err != nil || media != string(part.Type) {
		return false, core.ErrGmailResponse
	}
	if container {
		// The standard library checks MIME boundary length and grammar.
		if err := multipart.NewWriter(io.Discard).SetBoundary(params["boundary"]); err != nil {
			return false, core.ErrGmailResponse
		}
		return false, nil
	}
	switch strings.ToLower(params["charset"]) {
	case "", "utf-8":
		return false, nil
	case "us-ascii":
		return true, nil
	default:
		return false, core.ErrGmailResponse
	}
}

func (data base64URLWire) decodeText(ascii bool) (string, error) {
	if len(data) > base64.URLEncoding.EncodedLen(MessageTextMaximumBytes) {
		return "", errors.Join(core.ErrGmailResponse, core.ErrExchangeBodyLimit)
	}
	if strings.ContainsAny(string(data), "\r\n") {
		return "", core.ErrGmailResponse
	}
	encoding := base64.RawURLEncoding.Strict()
	if strings.HasSuffix(string(data), "=") {
		encoding = base64.URLEncoding.Strict()
	}
	decoded, err := encoding.DecodeString(string(data))
	defer clear(decoded)
	if err != nil || !utf8.Valid(decoded) {
		return "", core.ErrGmailResponse
	}
	if len(decoded) > MessageTextMaximumBytes {
		return "", errors.Join(core.ErrGmailResponse, core.ErrExchangeBodyLimit)
	}
	if ascii {
		for _, b := range decoded {
			if b >= utf8.RuneSelf {
				return "", core.ErrGmailResponse
			}
		}
	}
	return string(decoded), nil
}
