package gmail

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"github.com/deliri/primitive/v2026/jsonio"
)

const (
	mailboxEndpoint      = "https://gmail.googleapis.com/gmail/v1/users/me"
	threadListFields     = "threads(id),nextPageToken"
	threadMetadataFields = "id,messages(id,threadId,internalDate,labelIds,payload(headers(name,value)))"
	mimeLeafFields       = "mimeType,filename,headers(name,value),body(data,attachmentId,size)"
	messageFields        = "id,threadId,labelIds,payload(" + mimeLeafFields + ",parts(" + mimeLeafFields + ",parts(" + mimeLeafFields + ",parts(" + mimeLeafFields + "))))"
	responseMaximumBytes = 256 * 1024
)

// Client borrows Exchange. Each call lends its own bound access and deadline.
type Client struct{ network exchange.Client }

func NewClient(network exchange.Client) (Client, error) {
	c := Client{network: network}
	if err := c.Validate(); err != nil {
		return Client{}, err
	}
	return c, nil
}

func (c Client) Validate() error {
	if err := c.network.Validate(); err != nil {
		return errors.Join(core.ErrGmailContract, err)
	}
	return nil
}

func (c Client) admit(ctx context.Context, request core.Validatable) error {
	if err := errors.Join(contextstate.Validate(ctx), c.Validate(), request.Validate()); err != nil {
		return errors.Join(core.ErrGmailContract, err)
	}
	return nil
}

func (c Client) ListThreads(ctx context.Context, r ThreadListRequest) (ThreadPage, error) {
	if err := c.admit(ctx, r); err != nil {
		return ThreadPage{}, err
	}
	path := mailboxEndpoint + "/threads?fields=" + url.QueryEscape(threadListFields) + "&labelIds=INBOX&maxResults=" + strconv.Itoa(int(r.Limit))
	if r.Filter == ThreadFilterUnread {
		path += "&labelIds=UNREAD"
	}
	if r.After != "" {
		path += "&pageToken=" + url.QueryEscape(string(r.After))
	}
	wire, err := readWithAccess[threadPageWire](ctx, r.Access, mailboxRead{client: c, policy: r.Policy, path: path})
	if err != nil {
		return ThreadPage{}, err
	}
	return wire.project(r)
}

func (c Client) ReadThread(ctx context.Context, r ThreadReadRequest) (Thread, error) {
	if err := c.admit(ctx, r); err != nil {
		return Thread{}, err
	}
	path := mailboxEndpoint + "/threads/" + string(r.Thread) + "?format=metadata&metadataHeaders=From&metadataHeaders=Subject&metadataHeaders=To&metadataHeaders=Cc&metadataHeaders=Bcc&fields=" + url.QueryEscape(threadMetadataFields)
	wire, err := readWithAccess[threadWire](ctx, r.Access, mailboxRead{client: c, policy: r.Policy, path: path})
	if err != nil {
		return Thread{}, err
	}
	return wire.project(r.Thread, r.Access.Mailbox())
}

func (c Client) ReadMessage(ctx context.Context, r MessageReadRequest) (Message, error) {
	if err := c.admit(ctx, r); err != nil {
		return Message{}, err
	}
	path := mailboxEndpoint + "/messages/" + string(r.Message) + "?format=full&fields=" + url.QueryEscape(messageFields)
	wire, err := readWithAccess[messageWire](ctx, r.Access, mailboxRead{client: c, policy: r.Policy, path: path})
	if err != nil {
		return Message{}, err
	}
	return wire.project(r)
}

type mailboxRead struct {
	client Client
	policy exchange.OperationPolicy
	path   string
}

func (mailboxRead) gmailInternalFlow() {}

func readJSON[T any](ctx context.Context, token core.OAuthClientSecret, request mailboxRead) (T, error) {
	var zero T
	body := responseBuffer{limit: responseMaximumBytes}
	defer body.clear()
	if err := download(ctx, token, request, &body); err != nil {
		return zero, err
	}
	return decodeProvider[T](body.data)
}

// download performs one bearer GET and streams an expected JSON body.
func download(ctx context.Context, token core.OAuthClientSecret, request mailboxRead, destination io.Writer) error {
	target, err := core.ParseHTTPEndpoint(request.path)
	if err != nil {
		return errors.Join(core.ErrGmailContract, err)
	}
	name, err := core.ParseHTTPHeaderName("Authorization")
	if err != nil {
		return errors.Join(core.ErrGmailContract, err)
	}
	bearer, err := token.CopyBytes()
	if err != nil {
		return errors.Join(core.ErrGmailConsent, err)
	}
	defer clear(bearer)
	response, err := exchange.Download(exchange.DownloadCall{
		Context: ctx, Client: request.client.network, Policy: streamPolicy(request.policy),
		Request: exchange.DownloadRequest{
			Target: target, Semantics: exchange.RequestSemantics{Method: exchange.MethodGet, Replay: exchange.ReplaySingleAttempt},
			SecretHeaders:  []exchange.SecretHeader{{Name: name, Value: bearer, Scheme: exchange.SecretHeaderBearer}},
			ExpectedStatus: core.HTTPStatusOK(), ExpectedResponseContentType: core.HTTPMediaTypeJSON(),
			Destination: destination,
		},
	})
	if err != nil {
		return responseFailure(response.Metadata, err)
	}
	return nil
}

func streamPolicy(p exchange.OperationPolicy) exchange.StreamPolicy {
	return exchange.StreamPolicy{OperationTimeout: p.OperationTimeout, AttemptTimeout: p.AttemptTimeout, Redirect: p.Redirect}
}

type responseBuffer struct {
	data  []byte
	limit int
}

func (b *responseBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-len(b.data) {
		return 0, core.ErrExchangeBodyLimit
	}
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *responseBuffer) clear() { clear(b.data) }

func decodeProvider[T any](data []byte) (T, error) {
	var zero T
	if len(data) > responseMaximumBytes {
		return zero, errors.Join(core.ErrGmailResponse, core.ErrExchangeBodyLimit)
	}
	value, err := jsonio.DecodeValue[T](data, jsonio.ProjectionReadPolicy{Members: jsonio.MembersIgnoreExtra, Root: jsonio.RootDeclaredFields, RootNulls: jsonio.RootNullRefused})
	if err != nil {
		// Provider syntax errors may include an offending field or value.
		return zero, errors.Join(core.ErrGmailResponse, core.ErrJSONContract)
	}
	return value, nil
}

func responseFailure(metadata exchange.ResponseMetadata, err error) error {
	// Native HTTP errors may contain the complete private lookup URL. Preserve
	// typed causes and safe status metadata only.
	var status exchange.StatusError
	statusKnown := errors.As(err, &status)
	code, _ := metadata.Status.Int()
	if code == http.StatusUnauthorized {
		if statusKnown {
			return errors.Join(core.ErrGmailConsent, status)
		}
		return core.ErrGmailConsent
	}
	for _, cause := range [...]error{context.Canceled, context.DeadlineExceeded, core.ErrExchangeBodyLimit,
		core.ErrExchangeTransport, core.ErrExchangeResponseHeaders, core.ErrExchangeRedirect} {
		if errors.Is(err, cause) {
			if statusKnown {
				return errors.Join(core.ErrGmailResponse, cause, status)
			}
			return errors.Join(core.ErrGmailResponse, cause)
		}
	}
	if statusKnown {
		return errors.Join(core.ErrGmailResponse, status)
	}
	return core.ErrGmailResponse
}
