package exchange

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"

	"github.com/deliri/primitive/v2027/core"
)

const SocketRequestTargetMaximumBytes = 16 * 1024

const bodyMaximumUnsetDiagnostic = "request body maximum is unset"

// HTTPStatusAccepted returns net/http's canonical 202 status through the
// compiler-owned status contract.
func HTTPStatusAccepted() (core.HTTPStatusCode, error) {
	var status core.HTTPStatusCode
	return status, status.AdmitInt(http.StatusAccepted)
}

const SocketRoutePathMaximumBytes = 2 * 1024

// SocketRoutePath is one canonical absolute HTTP route path. Products own the
// route constants; Exchange owns their transport-safe representation.
type SocketRoutePath struct{ value string }

// ParseSocketRoutePath admits one canonical absolute route path without a
// query, fragment, authority, or path normalization ambiguity.
func ParseSocketRoutePath(value string) (SocketRoutePath, error) {
	candidate := SocketRoutePath{value: value}
	if err := candidate.Validate(); err != nil {
		return SocketRoutePath{}, err
	}
	return candidate, nil
}

// String returns the validated route path.
func (p SocketRoutePath) String() string { return p.value }

// Validate rejects unset, relative, noncanonical, or decorated route paths.
func (p SocketRoutePath) Validate() error {
	if !validSocketRoutePathShape(p.value) {
		return core.ErrExchangeContract
	}
	parsed, err := url.ParseRequestURI(p.value)
	if err != nil || !validParsedSocketRoutePath(parsed, p.value) {
		return errors.Join(core.ErrExchangeContract, err)
	}
	return nil
}

func validSocketRoutePathShape(value string) bool {
	return len(value) > 0 && len(value) <= SocketRoutePathMaximumBytes && value[0] == '/' && path.Clean(value) == value
}

func validParsedSocketRoutePath(parsed *url.URL, value string) bool {
	return parsed != nil && parsed.Path == value && parsed.RawPath == "" && parsed.RawQuery == "" && !parsed.ForceQuery && parsed.Fragment == "" && parsed.Host == "" && parsed.Scheme == ""
}

// JSONSocketContract is the shared, domain-blind contract for one paired
// typed JSON route. A product supplies its compiler-owned route constant and
// exact request and response structures; Primitive owns framing and effects.
type JSONSocketContract struct {
	Path          SocketRoutePath
	SuccessStatus core.HTTPStatusCode
	Route         RouteSemantics
}

// Validate closes the complete paired route contract.
func (c JSONSocketContract) Validate() error {
	if err := errors.Join(
		c.Path.Validate(),
		c.Route.Validate(),
		c.SuccessStatus.Validate(),
	); err != nil {
		return errors.Join(core.ErrExchangeContract, err)
	}
	if !c.SuccessStatus.PermitsResponseBody() {
		return core.ErrExchangeContract
	}
	return nil
}

// ClientSocketConfiguration supplies one real client capability for one exact
// paired route. Target includes the product-owned authority and the exact path
// named by Contract.
type ClientSocketConfiguration struct {
	Target         Target
	Client         Client
	Headers        Headers
	CaptureHeaders HeaderSelection
	Contract       JSONSocketContract
	Operation      OperationPolicy
}

// Validate closes the client side before a network operation can begin.
func (c ClientSocketConfiguration) Validate() error {
	target, err := validatedTarget(c.Target)
	if err != nil {
		return err
	}
	if err := errors.Join(
		c.Client.Validate(),
		c.Headers.Validate(),
		c.CaptureHeaders.Validate(),
		c.Operation.Validate(),
		c.Contract.Validate(),
	); err != nil {
		return errors.Join(core.ErrExchangeContract, err)
	}
	return validateSocketTarget(target, c.Contract.Path)
}

// ClientSocket is a sealed domain-blind client capability for one exact
// paired route.
type ClientSocket struct{ configuration ClientSocketConfiguration }

// NewClientSocket constructs one paired-route client capability.
func NewClientSocket(configuration ClientSocketConfiguration) (ClientSocket, error) {
	target, err := validatedTarget(configuration.Target)
	if err != nil {
		return ClientSocket{}, err
	}
	configuration.Target = target
	if err := configuration.Validate(); err != nil {
		return ClientSocket{}, err
	}
	configuration.Headers.Values = slices.Clone(configuration.Headers.Values)
	for index := range configuration.Headers.Values {
		header := &configuration.Headers.Values[index]
		header.Values = slices.Clone(header.Values)
	}
	configuration.CaptureHeaders.Names = slices.Clone(configuration.CaptureHeaders.Names)
	return ClientSocket{configuration: configuration}, nil
}

// Validate rejects an unconstructed or contradictory client socket.
func (s ClientSocket) Validate() error { return s.configuration.Validate() }

// SendSocketJSON sends one exact typed request and decodes its paired typed
// response. Replay-key routes must use SendReplayBoundSocketJSON.
func SendSocketJSON[
	Request core.ValidatedJSONMarshaler,
	Response core.Validatable,
](ctx context.Context, socket ClientSocket, request Request) (JSONResponse[Response], error) {
	var zero JSONResponse[Response]
	if err := socket.Validate(); err != nil || socket.configuration.Contract.Route.Replay == ReplayIdempotencyKey {
		return zero, errors.Join(core.ErrExchangeContract, err)
	}
	semantics, err := socketRequestSemantics(socket.configuration.Contract.Route, IdempotencyKey{})
	if err != nil {
		return zero, err
	}
	return SendJSON[Request, Response](socketJSONCall(ctx, socket, request, semantics))
}

// SendReplayBoundSocketJSON binds a request-owned idempotency key to the real
// HTTP replay identity before sending one exact typed mutation.
func SendReplayBoundSocketJSON[
	Request interface {
		core.ValidatedJSONMarshaler
		IdempotencyBound
	},
	Response core.Validatable,
](ctx context.Context, socket ClientSocket, request Request) (JSONResponse[Response], error) {
	var zero JSONResponse[Response]
	if err := socket.Validate(); err != nil || socket.configuration.Contract.Route.Replay != ReplayIdempotencyKey {
		return zero, errors.Join(core.ErrExchangeContract, err)
	}
	if err := validateCallIngress(ctx, socket.configuration.Client); err != nil {
		return zero, err
	}
	if err := validateCallerValue(request); err != nil {
		return zero, requestError(err)
	}
	key, err := observedIdempotencyKey(request)
	if err != nil {
		return zero, err
	}
	semantics, err := socketRequestSemantics(socket.configuration.Contract.Route, key)
	if err != nil {
		return zero, err
	}
	// The socket constructs semantics from this exact observation. Re-entering
	// the caller-supplied-key lane would invoke the same projection twice.
	return SendJSON[Request, Response](socketJSONCall(ctx, socket, request, semantics))
}

func socketJSONCall[Request core.ValidatedJSONMarshaler](
	ctx context.Context,
	socket ClientSocket,
	request Request,
	semantics RequestSemantics,
) JSONCall[Request] {
	configuration := socket.configuration
	return JSONCall[Request]{
		Context: ctx,
		Client:  configuration.Client,
		Request: JSONRequest[Request]{
			Target:         configuration.Target,
			Body:           request,
			Semantics:      semantics,
			Headers:        configuration.Headers,
			CaptureHeaders: configuration.CaptureHeaders,
			ExpectedStatus: configuration.Contract.SuccessStatus,
		},
		Policy: JSONPolicy{
			Operation: configuration.Operation,
		},
	}
}

func socketRequestSemantics(route RouteSemantics, key IdempotencyKey) (RequestSemantics, error) {
	semantics := RequestSemantics{Method: route.Method, Replay: route.Replay, IdempotencyKey: key}
	if err := semantics.Validate(); err != nil {
		return RequestSemantics{}, err
	}
	return semantics, nil
}

// ServerSocket is the matching domain-blind server capability for one exact
// paired route.
type ServerSocket struct{ contract JSONSocketContract }

// SocketServerCall carries one HTTP ingress across the Exchange ownership
// boundary without requiring a domain package to import net/http.
type SocketServerCall struct {
	request     *http.Request
	writer      http.ResponseWriter
	bodyMaximum core.ByteCount
}

// NewSocketServerCall binds the real HTTP request and response writer at the
// Exchange boundary.
func NewSocketServerCall(writer http.ResponseWriter, request *http.Request) (SocketServerCall, error) {
	call := SocketServerCall{writer: writer, request: request}
	if err := call.Validate(); err != nil {
		return SocketServerCall{}, err
	}
	return call, nil
}

// Validate rejects a partially populated HTTP ingress.
func (c SocketServerCall) Validate() error {
	if core.WriterIsNil(c.writer) || c.request == nil {
		return core.ErrExchangeContract
	}
	return nil
}

// validateWrite admits the effect's capabilities and current request lifetime.
// Cancellation is an Exchange observation carrying Go's original cause.
func (c SocketServerCall) validateWrite() error {
	if err := c.Validate(); err != nil {
		return responseError(err)
	}
	if err := exchangeContextError(c.request.Context()); err != nil {
		return responseError(err)
	}
	return nil
}

// Context returns the request lifetime owned by this ingress.
func (c SocketServerCall) Context() (context.Context, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c.request.Context(), nil
}

// WithContext derives one call carrying domain-authenticated context while
// retaining Exchange ownership of the underlying HTTP request and writer.
func (c SocketServerCall) WithContext(ctx context.Context) (SocketServerCall, error) {
	if err := c.Validate(); err != nil || ctx == nil {
		return SocketServerCall{}, errors.Join(core.ErrExchangeContract, err)
	}
	c.request = c.request.WithContext(ctx)
	return c, c.Validate()
}

// WithBodyMaximum derives one call whose request body Go stops at maximum. The
// caller owns the number and Primitive executes it: a larger declared length is
// refused before any byte is read, a longer body at the first byte beyond, both
// as core.ErrExchangeBodyLimit. Receivers that hold or spool a body before its
// sender is known require this policy; ordinary streams accept it.
func (c SocketServerCall) WithBodyMaximum(maximum core.ByteCount) (SocketServerCall, error) {
	limit, err := maximum.Int64()
	if err := errors.Join(c.Validate(), err); err != nil {
		return SocketServerCall{}, errors.Join(core.ErrExchangeContract, err)
	}
	c.request = c.request.WithContext(c.request.Context())
	if c.request.Body != nil {
		c.request.Body = http.MaxBytesReader(c.writer, c.request.Body, limit)
	}
	c.bodyMaximum = maximum
	return c, nil
}

// ValidateBodyMaximum refuses a call that carries no body policy.
func (c SocketServerCall) ValidateBodyMaximum() error {
	if err := c.bodyMaximum.Validate(); err != nil {
		return errors.Join(core.ErrExchangeContract, errors.New(bodyMaximumUnsetDiagnostic), err)
	}
	return nil
}

func (c SocketServerCall) declaredBodyLength() (declaredBodyLength, error) {
	declared, err := parseDeclaredBodyLength(c.request.ContentLength)
	if err != nil {
		return declaredBodyLength{}, err
	}
	if c.bodyMaximum.Validate() != nil {
		return declared, nil
	}
	maximum, err := c.bodyMaximum.Uint64()
	if err != nil {
		return declaredBodyLength{}, err
	}
	if declared.length.Uint64() > maximum {
		return declaredBodyLength{}, core.ErrExchangeBodyLimit
	}
	return declared, nil
}

// ServeHTTP continues one standard-library handler chain with the exact
// request and writer sealed into this call. Authentication and other boundary
// packages can derive a call with typed context without exposing or rebuilding
// either raw HTTP value.
func (c SocketServerCall) ServeHTTP(next http.Handler) error {
	if err := c.Validate(); err != nil || next == nil {
		return errors.Join(core.ErrExchangeContract, err)
	}
	next.ServeHTTP(c.writer, c.request)
	return nil
}

// VerifiedClientCertificateDigest returns the SHA-256 identity of the leaf
// certificate admitted by net/http's verified mutual-TLS chain.
func (c SocketServerCall) VerifiedClientCertificateDigest() (core.SHA256Digest, error) {
	if err := c.Validate(); err != nil {
		return core.SHA256Digest{}, err
	}
	tlsState := c.request.TLS
	if tlsState == nil || len(tlsState.VerifiedChains) == 0 || len(tlsState.VerifiedChains[0]) == 0 {
		return core.SHA256Digest{}, core.ErrExchangeContract
	}
	certificate := tlsState.VerifiedChains[0][0]
	if certificate == nil || len(certificate.Raw) == 0 {
		return core.SHA256Digest{}, core.ErrExchangeContract
	}
	return core.SHA256Of(certificate.Raw), nil
}

// UniqueHeader admits one bounded, exactly-once HTTP field from the bound
// request. Header storage and duplicate handling remain Exchange mechanics.
func (c SocketServerCall) UniqueHeader(name core.HTTPHeaderName, maximum core.ByteCount) (HeaderValue, error) {
	if err := c.Validate(); err != nil {
		return HeaderValue{}, err
	}
	if err := name.Validate(); err != nil {
		return HeaderValue{}, errors.Join(core.ErrExchangeContract, err)
	}
	limit, err := maximum.Int64()
	if err != nil {
		return HeaderValue{}, errors.Join(core.ErrExchangeContract, err)
	}
	values := c.request.Header.Values(name.String())
	if len(values) != 1 || len(values[0]) == 0 || int64(len(values[0])) > limit {
		return HeaderValue{}, core.ErrExchangeContract
	}
	value, err := NewHeaderValue(values[0])
	if err != nil {
		return HeaderValue{}, err
	}
	return value, nil
}

// MatchesEndpointPath reports whether the observed escaped path is exactly
// the path bound into a configured public endpoint.
func (c SocketServerCall) MatchesEndpointPath(endpoint core.HTTPEndpoint) (bool, error) {
	if err := c.Validate(); err != nil {
		return false, err
	}
	if err := endpoint.Validate(); err != nil {
		return false, errors.Join(core.ErrExchangeContract, err)
	}
	public := endpoint.HTTPURL()
	return c.request.URL != nil && c.request.URL.Path == public.Path && c.request.URL.RawPath == public.RawPath, nil
}

// RawQuery returns the bounded, exact encoded query observed on the request.
func (c SocketServerCall) RawQuery() (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	if c.request.URL == nil || len(c.request.URL.RawQuery) > SocketRequestTargetMaximumBytes {
		return "", core.ErrExchangeContract
	}
	return c.request.URL.RawQuery, nil
}

func validateSocketCallPath(call SocketServerCall, path SocketRoutePath) error {
	if err := path.Validate(); err != nil {
		return err
	}
	request := call.request
	if request.URL == nil || request.URL.Path != path.String() || request.URL.RawPath != "" || request.URL.RawQuery != "" || request.URL.ForceQuery {
		return core.ErrExchangeContract
	}
	return nil
}

// ValidateSocketCallPath proves that a bound call addresses one exact
// compiler-owned route without exposing the raw HTTP target.
func ValidateSocketCallPath(call SocketServerCall, path SocketRoutePath) error {
	if err := call.Validate(); err != nil {
		return err
	}
	return validateSocketCallPath(call, path)
}

// NewServerSocket constructs the server side from the same contract consumed
// by the client side.
func NewServerSocket(contract JSONSocketContract) (ServerSocket, error) {
	if err := contract.Validate(); err != nil {
		return ServerSocket{}, err
	}
	return ServerSocket{contract: contract}, nil
}

// Validate rejects an unconstructed server socket.
func (s ServerSocket) Validate() error { return s.contract.Validate() }

func receiveSocketJSON[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
](socket ServerSocket, call SocketServerCall) (Received[BodyPtr], error) {
	var zero Received[BodyPtr]
	if err := call.Validate(); err != nil {
		return zero, err
	}
	if err := validateServerSocketRequest(socket, call.request); err != nil || socket.contract.Route.Replay == ReplayIdempotencyKey {
		return zero, errors.Join(core.ErrExchangeContract, err)
	}
	return receiveJSON[Body, BodyPtr](JSONReceiveCall{
		Call:  call,
		Route: socket.contract.Route,
	})
}

// ReceiveSocketJSON admits one typed request through Exchange's sole public
// server boundary. Replay-key routes must use ReceiveReplayBoundSocketJSON.
func ReceiveSocketJSON[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
](socket ServerSocket, call SocketServerCall) (Received[BodyPtr], error) {
	return executeReceivedBodyOperation(call.request, func() (Received[BodyPtr], error) {
		return receiveSocketJSON[Body, BodyPtr](socket, call)
	})
}

func receiveReplayBoundSocketJSON[
	Body any,
	BodyPtr interface {
		*Body
		IdempotencyBound
	},
](socket ServerSocket, call SocketServerCall) (Received[BodyPtr], error) {
	var zero Received[BodyPtr]
	if err := call.Validate(); err != nil {
		return zero, err
	}
	if err := validateServerSocketRequest(socket, call.request); err != nil || socket.contract.Route.Replay != ReplayIdempotencyKey {
		return zero, errors.Join(core.ErrExchangeContract, err)
	}
	return receiveReplayBoundJSON[Body, BodyPtr](JSONReceiveCall{
		Call:  call,
		Route: socket.contract.Route,
	})
}

// ReceiveReplayBoundSocketJSON admits one replay-bound typed mutation through
// Exchange's sole public server boundary.
func ReceiveReplayBoundSocketJSON[
	Body any,
	BodyPtr interface {
		*Body
		IdempotencyBound
	},
](socket ServerSocket, call SocketServerCall) (Received[BodyPtr], error) {
	return executeReceivedBodyOperation(call.request, func() (Received[BodyPtr], error) {
		return receiveReplayBoundSocketJSON[Body, BodyPtr](socket, call)
	})
}

func writeSocketJSON[Body core.ValidatedJSONMarshaler](
	socket ServerSocket,
	call SocketServerCall,
	body Body,
) error {
	if err := errors.Join(socket.Validate(), call.Validate()); err != nil {
		return err
	}
	return WriteJSON(JSONWriteCall[Body]{
		Call: call,
		Response: ServerJSONResponse[Body]{
			Body:   body,
			Status: socket.contract.SuccessStatus,
		},
	})
}

// WriteSocketJSON emits one typed response through Exchange's sole public
// server boundary.
func WriteSocketJSON[Body core.ValidatedJSONMarshaler](
	socket ServerSocket,
	call SocketServerCall,
	body Body,
) error {
	if err := call.Validate(); err != nil {
		return err
	}
	return writeSocketJSON(socket, call, body)
}

func validateServerSocketRequest(socket ServerSocket, request *http.Request) error {
	if err := socket.Validate(); err != nil {
		return err
	}
	if request == nil || request.URL == nil || request.URL.Path != socket.contract.Path.String() || request.URL.RawPath != "" || request.URL.RawQuery != "" || request.URL.ForceQuery {
		return core.ErrExchangeContract
	}
	return nil
}

func validateSocketTarget(target core.HTTPEndpoint, route SocketRoutePath) error {
	urlValue := target.HTTPURL()
	if urlValue.Path != route.String() || urlValue.RawPath != "" || urlValue.RawQuery != "" || urlValue.ForceQuery || urlValue.Fragment != "" {
		return core.ErrExchangeContract
	}
	return nil
}

var (
	_ core.Validatable = SocketRoutePath{}
	_ core.Validatable = JSONSocketContract{}
	_ core.Validatable = ClientSocketConfiguration{}
	_ core.Validatable = ClientSocket{}
	_ core.Validatable = ServerSocket{}
)
