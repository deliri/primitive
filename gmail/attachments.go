package gmail

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
)

// Attachments are read only. A full message read lists them; ReadAttachment
// streams one attachment's bytes through users.messages.attachments.get,
// which the existing gmail.readonly grant covers.
// https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages.attachments/get
const (
	// AttachmentMaximumBytes is the hard ceiling on one fetch: Gmail's stated
	// 50 MB receive limit. A caller's own Limit may be smaller.
	AttachmentMaximumBytes   = 50 * 1024 * 1024
	attachmentIDMaximum      = 2048
	attachmentNameMaximum    = 255
	attachmentTypeMaximum    = 127
	attachmentOctetStream    = "application/octet-stream"
	attachmentFields         = "data"
	attachmentFramingMaximum = 64
	// One decode window: a multiple of four base64 characters.
	attachmentWindow = 4096
)

// AttachmentID is Gmail's attachmentId for one MIME part body.
type AttachmentID string

func (id AttachmentID) Validate() error {
	if len(id) == 0 || len(id) > attachmentIDMaximum {
		return core.ErrGmailContract
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return core.ErrGmailContract
		}
	}
	return nil
}

// AttachmentName is the sender's file name as display text only. It is
// untrusted and never a path: separators are kept as characters, control
// characters and invalid UTF-8 become U+FFFD, and it is cut to 255 bytes.
type AttachmentName string

func (n AttachmentName) Validate() error {
	if len(n) > attachmentNameMaximum || !utf8.ValidString(string(n)) || strings.ContainsFunc(string(n), unicode.IsControl) {
		return core.ErrGmailResponse
	}
	return nil
}

func projectAttachmentName(raw fileNameWire) AttachmentName {
	var out strings.Builder
	for _, r := range string(raw) {
		if r == utf8.RuneError || unicode.IsControl(r) {
			r = utf8.RuneError
		}
		if out.Len()+utf8.RuneLen(r) > attachmentNameMaximum {
			break
		}
		out.WriteRune(r)
	}
	return AttachmentName(out.String())
}

// AttachmentType is the declared media type, lowercase type/subtype with no
// parameters. It is the sender's claim, not a content check.
type AttachmentType string

func (t AttachmentType) Validate() error {
	media, params, err := mime.ParseMediaType(string(t))
	if err != nil || len(t) > attachmentTypeMaximum || len(params) != 0 || media != string(t) || !strings.Contains(media, "/") {
		return core.ErrGmailResponse
	}
	return nil
}

func projectAttachmentType(raw mimeTypeWire) AttachmentType {
	if candidate := AttachmentType(strings.ToLower(string(raw))); candidate.Validate() == nil {
		return candidate
	}
	return attachmentOctetStream
}

// Attachment is one named MIME part of a message. ID is empty when Gmail
// returned no separate attachment body, so there is nothing to fetch.
// DeclaredBytes is Gmail's size claim; ReadAttachment reports the real count.
type Attachment struct {
	ID            AttachmentID
	Name          AttachmentName
	Type          AttachmentType
	DeclaredBytes uint64
}

func (a Attachment) Validate() error {
	if a.ID != "" {
		if err := a.ID.Validate(); err != nil {
			return errors.Join(core.ErrGmailResponse, err)
		}
	}
	return errors.Join(a.Name.Validate(), a.Type.Validate())
}

// collectAttachments walks the same bounded tree as the body projection. A
// leaf with a file name is an attachment, except an embedded body resource:
// a direct child of multipart/related that carries a Content-ID and is not
// marked Content-Disposition attachment (RFC 2387 parts referenced by cid:).
func (part mimePartWire) collectAttachments(parent mimeTypeWire, depth int, out *[]Attachment) error {
	if len(part.Parts) != 0 {
		if depth < 3 {
			for _, child := range part.Parts {
				if err := child.collectAttachments(part.Type, depth+1, out); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if part.Filename == "" || parent == "multipart/related" && part.embedded() {
		return nil
	}
	if part.Body.Size < 0 {
		return core.ErrGmailResponse
	}
	attachment := Attachment{ID: part.Body.AttachmentID, Name: projectAttachmentName(part.Filename), Type: projectAttachmentType(part.Type), DeclaredBytes: uint64(part.Body.Size)}
	if err := attachment.Validate(); err != nil {
		return errors.Join(core.ErrGmailResponse, err)
	}
	*out = append(*out, attachment)
	return nil
}

func (part mimePartWire) embedded() bool {
	contentID, attached := false, false
	for _, header := range part.Headers {
		switch {
		case strings.EqualFold(string(header.Name), "Content-ID"):
			contentID = strings.TrimSpace(string(header.Value)) != ""
		case strings.EqualFold(string(header.Name), "Content-Disposition"):
			disposition, _, err := mime.ParseMediaType(string(header.Value))
			attached = err != nil || disposition == "attachment"
		}
	}
	return contentID && !attached
}

// AttachmentReadRequest streams one attachment to Destination. Limit is a hard
// bound on delivered bytes, 1 to AttachmentMaximumBytes. On any error the bytes
// already written are incomplete and must be discarded by the caller.
type AttachmentReadRequest struct {
	Access      Access
	Policy      exchange.OperationPolicy
	Message     MessageID
	Attachment  AttachmentID
	Limit       uint64
	Destination io.Writer
}

func (r AttachmentReadRequest) Validate() error {
	if r.Limit == 0 || r.Limit > AttachmentMaximumBytes || r.Destination == nil {
		return core.ErrGmailContract
	}
	return errors.Join(r.Access.Validate(), validatePolicy(r.Policy), r.Message.Validate(), r.Attachment.Validate())
}

// AttachmentReceipt is the exact count and SHA-256 of the bytes delivered.
type AttachmentReceipt struct {
	Bytes  core.ByteLength
	SHA256 core.SHA256Digest
}

func (r AttachmentReceipt) Validate() error {
	if err := errors.Join(r.Bytes.Validate(), r.SHA256.Validate()); err != nil {
		return errors.Join(core.ErrGmailResponse, err)
	}
	return nil
}

// ReadAttachment streams the decoded bytes; it never holds the whole file.
func (c Client) ReadAttachment(ctx context.Context, r AttachmentReadRequest) (AttachmentReceipt, error) {
	if err := c.admit(ctx, r); err != nil {
		return AttachmentReceipt{}, err
	}
	path := mailboxEndpoint + "/messages/" + string(r.Message) + "/attachments/" + string(r.Attachment) + "?fields=" + attachmentFields
	request := mailboxRead{client: c, policy: r.Policy, path: path}
	digest := core.NewDigestWriter()
	stream := &attachmentStream{destination: io.MultiWriter(r.Destination, digest), limit: r.Limit}
	_, err := withAccess(ctx, r.Access, r.Policy, func(ctx context.Context, token core.OAuthClientSecret) (struct{}, error) {
		// A repeat after 401 is safe only when nothing was delivered.
		if stream.delivered != 0 || stream.stage != attachmentPrefix {
			return struct{}{}, core.ErrGmailResponse
		}
		stream.prefix = stream.prefix[:0]
		if err := download(ctx, token, request, stream); err != nil {
			if stream.destinationErr != nil {
				return struct{}{}, errors.Join(core.ErrGmailContract, stream.destinationErr)
			}
			return struct{}{}, err
		}
		return struct{}{}, stream.finish()
	})
	if err != nil {
		return AttachmentReceipt{}, err
	}
	sum, count, err := digest.Seal()
	if err != nil || count.Uint64() != stream.delivered {
		return AttachmentReceipt{}, errors.Join(core.ErrGmailResponse, err)
	}
	receipt := AttachmentReceipt{Bytes: count, SHA256: sum}
	return receipt, receipt.Validate()
}

const (
	attachmentPrefix uint8 = iota
	attachmentData
	attachmentSuffix
)

// attachmentStream decodes {"data":"<base64url>"} as it arrives. Framing is
// bounded to 64 bytes each side; data is decoded in 4096-character windows.
type attachmentStream struct {
	destination    io.Writer
	destinationErr error
	limit          uint64
	delivered      uint64
	stage          uint8
	prefix         []byte
	suffix         []byte
	window         []byte
	padding        int
	decoded        [attachmentWindow / 4 * 3]byte
}

func (attachmentStream) gmailInternalFlow() {}

func (s *attachmentStream) Write(p []byte) (int, error) {
	for i, b := range p {
		switch s.stage {
		case attachmentPrefix:
			if b == '"' && len(s.prefix) > 0 && bytes.HasSuffix(bytes.TrimRight(s.prefix, " \t\r\n"), []byte(":")) {
				if !attachmentFraming(s.prefix) {
					return i, core.ErrGmailResponse
				}
				s.stage = attachmentData
				continue
			}
			if len(s.prefix) == attachmentFramingMaximum {
				return i, core.ErrGmailResponse
			}
			s.prefix = append(s.prefix, b)
		case attachmentData:
			if err := s.data(b); err != nil {
				return i, err
			}
		default:
			if len(s.suffix) == attachmentFramingMaximum {
				return i, core.ErrGmailResponse
			}
			s.suffix = append(s.suffix, b)
		}
	}
	return len(p), nil
}

// attachmentFraming admits exactly `{"data":` around JSON whitespace.
func attachmentFraming(prefix []byte) bool {
	text := strings.TrimSpace(string(prefix))
	text, ok := strings.CutPrefix(text, "{")
	if !ok {
		return false
	}
	text, ok = strings.CutPrefix(strings.TrimSpace(text), `"data"`)
	return ok && strings.TrimSpace(text) == ":"
}

func (s *attachmentStream) data(b byte) error {
	switch {
	case b == '"':
		s.stage = attachmentSuffix
		return s.flush(true)
	case b == '=':
		s.padding++
		if s.padding > 2 {
			return core.ErrGmailResponse
		}
		return nil
	case s.padding != 0 || !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_'):
		return core.ErrGmailResponse
	}
	s.window = append(s.window, b)
	if len(s.window) == attachmentWindow {
		return s.flush(false)
	}
	return nil
}

// flush decodes whole quanta; at the end it admits a 2- or 3-character tail
// whose padding, if present, completes exactly one quantum. Strict decoding
// refuses nonzero trailing bits.
func (s *attachmentStream) flush(final bool) error {
	whole := len(s.window) / 4 * 4
	if final {
		tail := len(s.window) - whole
		if tail == 1 || s.padding != 0 && (tail == 0 || tail+s.padding != 4) {
			return core.ErrGmailResponse
		}
		whole = len(s.window)
	}
	n, err := base64.RawURLEncoding.Strict().Decode(s.decoded[:], s.window[:whole])
	if err != nil {
		return core.ErrGmailResponse
	}
	if n < 0 || s.delivered > s.limit || uint64(n) > s.limit-s.delivered {
		return errors.Join(core.ErrGmailResponse, core.ErrExchangeBodyLimit)
	}
	written, err := s.destination.Write(s.decoded[:n])
	if written < 0 || written > n {
		s.destinationErr = errors.Join(io.ErrShortWrite, err)
		return s.destinationErr
	}
	s.delivered += uint64(written)
	if err == nil && written != n {
		err = io.ErrShortWrite
	}
	if err != nil {
		s.destinationErr = err
		return err
	}
	s.window = append(s.window[:0], s.window[whole:]...)
	return nil
}

// finish requires the closing brace. `{}` alone is an empty attachment.
func (s *attachmentStream) finish() error {
	switch s.stage {
	case attachmentSuffix:
		if strings.TrimSpace(string(s.suffix)) != "}" {
			return core.ErrGmailResponse
		}
		return nil
	case attachmentPrefix:
		if text := strings.TrimSpace(string(s.prefix)); strings.HasPrefix(text, "{") && strings.TrimSpace(text[1:]) == "}" {
			return nil
		}
	}
	return core.ErrGmailResponse
}
