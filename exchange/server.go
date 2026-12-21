package exchange

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/deliri/primitive/v2026/core"
)

// RouteSemantics owns the method and replay contract expected by a server
// route. An idempotency key is observed from the real request, not configured
// in the route.
type RouteSemantics struct {
	Method Method
	Replay ReplayMode
}

// Validate closes the route method/replay lattice.
func (s RouteSemantics) Validate() error {
	if err := s.Method.Validate(); err != nil {
		return core.ErrExchangeContract
	}
	if err := s.Replay.Validate(); err != nil {
		return err
	}
	return validateReplayMethod(s.Method, s.Replay)
}

// NoBody is the compiler-visible absence of an HTTP body.
type NoBody struct{}

// Validate admits the sole no-body value.
func (NoBody) Validate() error { return nil }

// Received is one validated request body plus any validated idempotency key
// required by the route.
type Received[Body core.Validatable] struct {
	Body           Body
	IdempotencyKey IdempotencyKey
}

// Validate checks the complete received value.
func (r Received[Body]) Validate() error {
	if err := validateCallerValue(r.Body); err != nil {
		return requestError(err)
	}
	if !r.IdempotencyKey.IsZero() {
		if err := r.IdempotencyKey.Validate(); err != nil {
			return requestError(err)
		}
	}
	return nil
}

// JSONReceiveCall supplies one body-only server receive boundary.
type JSONReceiveCall struct {
	Call  SocketServerCall
	Route RouteSemantics
}

// JSONProjector completes a decoded wire structure with typed state from the
// real HTTP request before the owning body validates.
type JSONProjector[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
] func(context.Context, SocketServerCall, BodyPtr) error

// ProjectedJSONReceiveCall supplies one strict decode/project/validate
// boundary. Project must be non-nil.
type ProjectedJSONReceiveCall[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
] struct {
	Call    SocketServerCall
	Project JSONProjector[Body, BodyPtr]
	Route   RouteSemantics
}

// NoBodyReceiveCall supplies one server boundary that forbids a body.
type NoBodyReceiveCall struct {
	Call  SocketServerCall
	Route RouteSemantics
}

// Validate checks one strict JSON server receive boundary before reading.
func (call JSONReceiveCall) Validate() error {
	if err := errors.Join(call.Call.Validate(), call.Call.ValidateBodyMaximum()); err != nil {
		return requestError(err)
	}
	if err := validateServerIngress(call.Call.request, call.Route); err != nil {
		return err
	}
	return validateJSONRequestMetadata(call.Call.request)
}

// Validate checks one projected strict JSON server receive boundary.
func (call ProjectedJSONReceiveCall[Body, BodyPtr]) Validate() error {
	if call.Project == nil {
		return requestError(core.ErrExchangeContract)
	}
	return JSONReceiveCall{
		Call: call.Call, Route: call.Route,
	}.Validate()
}

// Validate checks one body-absent server receive boundary.
func (call NoBodyReceiveCall) Validate() error {
	if err := call.Call.Validate(); err != nil {
		return requestError(err)
	}
	return validateServerIngress(call.Call.request, call.Route)
}

// ReceiveJSON reads, closes, strictly decodes, and validates one request body.
func ReceiveJSON[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
](call JSONReceiveCall) (Received[BodyPtr], error) {
	return executeReceivedBodyOperation(
		call.Call.request,
		func() (Received[BodyPtr], error) {
			return receiveJSON[Body, BodyPtr](call)
		},
	)
}

// OwnedJSONReceiveCall supplies the release operation for a decoded resource
// that cannot be returned because validation or request-body close failed.
type OwnedJSONReceiveCall[Body core.Validatable] struct {
	Release func(Body) error
	Receive JSONReceiveCall
}

func (c OwnedJSONReceiveCall[Body]) Validate() error {
	if c.Release == nil {
		return requestError(core.ErrExchangeContract)
	}
	return c.Receive.Validate()
}

// ReceiveOwnedJSON preserves the release handle across request-body close.
// Success transfers custody to the caller. Failure returns zero and retains
// both the input error and any error from releasing the decoded body.
func ReceiveOwnedJSON[Body any, BodyPtr interface {
	*Body
	core.Validatable
}](call OwnedJSONReceiveCall[BodyPtr]) (Received[BodyPtr], error) {
	if err := call.Validate(); err != nil {
		return Received[BodyPtr]{}, err
	}
	received, err := executeRequestBodyOperation(call.Receive.Call.request, func() (Received[BodyPtr], error) {
		return receiveJSON[Body, BodyPtr](call.Receive)
	})
	if err != nil {
		if received.Body != nil {
			err = errors.Join(err, call.Release(received.Body))
		}
		return Received[BodyPtr]{}, err
	}
	return received, nil
}

// ReceiveReplayBoundJSON receives one strict typed document and refuses it
// unless the validated body and real HTTP request carry the same idempotency
// identity. Every refusal returns zero output.
func ReceiveReplayBoundJSON[
	Body any,
	BodyPtr interface {
		*Body
		IdempotencyBound
	},
](call JSONReceiveCall) (Received[BodyPtr], error) {
	return executeReceivedBodyOperation(call.Call.request, func() (Received[BodyPtr], error) {
		return receiveReplayBoundJSON[Body, BodyPtr](call)
	})
}

func receiveReplayBoundJSON[
	Body any,
	BodyPtr interface {
		*Body
		IdempotencyBound
	},
](call JSONReceiveCall) (Received[BodyPtr], error) {
	var zero Received[BodyPtr]
	received, err := receiveJSON[Body, BodyPtr](call)
	if err != nil {
		return zero, err
	}
	key, err := observedIdempotencyKey(received.Body)
	if err != nil {
		return zero, err
	}
	if key != received.IdempotencyKey {
		return zero, requestError(
			core.ErrExchangeIdempotencyBinding,
		)
	}
	return received, nil
}

func receiveJSON[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
](call JSONReceiveCall) (Received[BodyPtr], error) {
	var zero Received[BodyPtr]
	if err := call.Validate(); err != nil {
		return zero, err
	}
	data, key, err := receiveValidatedJSONDocument(call)
	if err != nil {
		return zero, err
	}
	body, err := core.DecodeStrictJSONBytes[BodyPtr](
		data,
		strictJSONLimits(),
	)
	if err != nil {
		return zero, requestError(err)
	}
	received := Received[BodyPtr]{Body: body, IdempotencyKey: key}
	if err := received.Validate(); err != nil {
		return zero, err
	}
	return received, nil
}

// ReceiveProjectedJSON reads and strictly decodes one private temporary,
// projects request-owned state into it, validates the completed body, and only
// then returns it.
func ReceiveProjectedJSON[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
](call ProjectedJSONReceiveCall[Body, BodyPtr]) (
	Received[BodyPtr],
	error,
) {
	return executeReceivedBodyOperation(
		call.Call.request,
		func() (Received[BodyPtr], error) {
			return receiveProjectedJSON(call)
		},
	)
}

func receiveProjectedJSON[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
](call ProjectedJSONReceiveCall[Body, BodyPtr]) (
	Received[BodyPtr],
	error,
) {
	var zero Received[BodyPtr]
	if err := call.Validate(); err != nil {
		return zero, err
	}
	data, key, err := receiveValidatedJSONDocument(
		JSONReceiveCall{
			Call: call.Call, Route: call.Route,
		},
	)
	if err != nil {
		return zero, err
	}
	body, err := core.DecodeStrictJSONStructure[Body](
		data,
		strictJSONLimits(),
	)
	if err != nil {
		return zero, requestError(err)
	}
	bodyPtr := BodyPtr(&body)
	requestContext, err := call.Call.Context()
	if err != nil {
		return zero, requestError(err)
	}
	if err := projectReceivedBody(
		projectionRequest[Body, BodyPtr]{
			context: requestContext, call: call.Call,
			body: bodyPtr, project: call.Project,
		},
	); err != nil {
		return zero, err
	}
	received := Received[BodyPtr]{Body: bodyPtr, IdempotencyKey: key}
	if err := received.Validate(); err != nil {
		return zero, err
	}
	return received, nil
}

type projectionRequest[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
] struct {
	context context.Context
	call    SocketServerCall
	body    BodyPtr
	project JSONProjector[Body, BodyPtr]
}

func projectReceivedBody[
	Body any,
	BodyPtr interface {
		*Body
		core.Validatable
	},
](input projectionRequest[Body, BodyPtr]) (err error) {
	defer func() {
		if recover() != nil {
			err = requestError(core.ErrExchangeContract)
		}
	}()
	if err := input.project(input.context, input.call, input.body); err != nil {
		return requestError(err)
	}
	if err := input.body.Validate(); err != nil {
		return requestError(err)
	}
	return nil
}

// ReceiveNoBody validates request metadata and refuses every body-bearing
// signal before returning the compiler-visible no-body value.
func ReceiveNoBody(
	call NoBodyReceiveCall,
) (Received[NoBody], error) {
	return executeReceivedBodyOperation(
		call.Call.request,
		func() (Received[NoBody], error) {
			return receiveNoBody(call)
		},
	)
}

// A typed document is published only after owned input custody has ended.
// Stream observations use executeRequestBodyOperation directly because partial
// writes are real effects that must remain observable alongside a refusal.
func executeReceivedBodyOperation[Result core.Validatable](
	request *http.Request,
	operation func() (Result, error),
) (Result, error) {
	received, err := executeRequestBodyOperation(request, operation)
	if err != nil {
		var zero Result
		return zero, err
	}
	return received, nil
}

func receiveNoBody(call NoBodyReceiveCall) (Received[NoBody], error) {
	if err := call.Validate(); err != nil {
		return Received[NoBody]{}, err
	}
	request := call.Call.request
	if requestCarriesBody(request) {
		return Received[NoBody]{}, requestError(core.ErrExchangeContract)
	}
	key, err := receiveIdempotencyKey(request, call.Route)
	if err != nil {
		return Received[NoBody]{}, err
	}
	if err := refuseRequestBody(request); err != nil {
		return Received[NoBody]{}, err
	}
	received := Received[NoBody]{
		Body: NoBody{}, IdempotencyKey: key,
	}
	return received, received.Validate()
}

func receiveValidatedJSONDocument(
	call JSONReceiveCall,
) ([]byte, IdempotencyKey, error) {
	request := call.Call.request
	key, err := receiveIdempotencyKey(request, call.Route)
	if err != nil {
		return nil, IdempotencyKey{}, err
	}
	declared, err := call.Call.declaredBodyLength()
	if err != nil {
		return nil, IdempotencyKey{}, requestError(err)
	}
	data, readErr := readWholeBody(wholeBodyRead{
		context:  request.Context(),
		source:   request.Body,
		declared: declared,
	})
	if readErr != nil {
		return nil, IdempotencyKey{}, asRequestReadError(readErr)
	}
	return data, key, nil
}

func validateServerIngress(
	request *http.Request,
	route RouteSemantics,
) error {
	if request == nil {
		return requestError(core.ErrExchangeContract)
	}
	if err := route.Validate(); err != nil {
		return requestError(err)
	}
	if err := exchangeContextError(request.Context()); err != nil {
		return requestError(err)
	}
	method, err := parseMethod(request.Method)
	if err != nil {
		return requestError(err)
	}
	if method != route.Method {
		return requestError(core.ErrExchangeContract)
	}
	return nil
}

func validateJSONRequestMetadata(request *http.Request) error {
	if request.Body == nil {
		return requestError(core.ErrExchangeContract)
	}
	if err := validateRequestContentCoding(request.Header); err != nil {
		return err
	}
	values := request.Header.Values(core.HTTPHeaderContentType().String())
	if len(values) != 1 {
		return requestError(core.ErrExchangeContentType)
	}
	contentType, err := core.ParseHTTPMediaType(values[0])
	if err != nil {
		return requestError(errors.Join(core.ErrExchangeContentType, err))
	}
	jsonType, err := StandardMediaTypeJSON.HTTPMediaType()
	if err != nil {
		return requestError(err)
	}
	matches, err := contentType.SameBase(jsonType)
	if err != nil {
		return requestError(errors.Join(core.ErrExchangeContentType, err))
	}
	if !matches {
		return requestError(core.ErrExchangeContentType)
	}
	return nil
}

func validateRequestContentCoding(headers http.Header) error {
	values := headers.Values(core.HTTPHeaderContentEncoding().String())
	if len(values) == 0 {
		return nil
	}
	if len(values) != 1 {
		return requestError(core.ErrExchangeContentType)
	}
	coding, err := parseHTTPContentCoding(values[0])
	if err != nil {
		return requestError(errors.Join(core.ErrExchangeContentType, err))
	}
	if coding != identityContentCoding() {
		return requestError(core.ErrExchangeContentType)
	}
	return nil
}

func requestCarriesBody(request *http.Request) bool {
	return request.ContentLength != 0 ||
		len(request.TransferEncoding) != 0 ||
		len(request.Header.Values(
			core.HTTPHeaderContentType().String(),
		)) != 0 ||
		len(request.Header.Values(
			core.HTTPHeaderContentEncoding().String(),
		)) != 0
}

func refuseRequestBody(request *http.Request) error {
	if request.Body == nil {
		return nil
	}
	var probe [1]byte
	read, readErr := io.ReadFull(&progressReader{
		context: request.Context(), source: request.Body,
	}, probe[:])
	if read > 0 {
		return requestError(core.ErrExchangeContract)
	}
	if errors.Is(readErr, io.EOF) {
		return nil
	}
	if readErr != nil {
		return requestError(readErr)
	}
	return requestError(core.ErrExchangeContract)
}

func receiveIdempotencyKey(
	request *http.Request,
	route RouteSemantics,
) (IdempotencyKey, error) {
	values := request.Header.Values(
		core.HTTPHeaderIdempotencyKey().String(),
	)
	requiresKey := route.Replay == ReplayIdempotencyKey ||
		route.Replay == ReplaySingleAttemptWithIdempotencyKey
	if !requiresKey {
		if len(values) != 0 {
			return IdempotencyKey{}, requestError(core.ErrExchangeContract)
		}
		return IdempotencyKey{}, nil
	}
	if len(values) != 1 {
		return IdempotencyKey{}, requestError(core.ErrExchangeContract)
	}
	key, err := ParseIdempotencyKey(values[0])
	if err != nil {
		return IdempotencyKey{}, requestError(err)
	}
	return key, nil
}

func asRequestReadError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, core.ErrExchangeCancelled) {
		return err
	}
	if _, exceeded := errors.AsType[*http.MaxBytesError](err); exceeded {
		return requestError(errors.Join(core.ErrExchangeBodyLimit, err))
	}
	return requestError(err)
}

// ResponseHeaders is a bounded response-header collection. Exchange emits
// identity representation bytes and therefore forbids Content-Type,
// Content-Length, and Content-Encoding overrides.
type ResponseHeaders struct {
	Values []Header
}

// Validate checks unique fields and protects Exchange-owned framing.
func (h ResponseHeaders) Validate() error {
	if len(h.Values) > HeaderMaximumCount {
		return core.ErrExchangeContract
	}
	for index, header := range h.Values {
		if err := header.Validate(); err != nil ||
			header.Name == core.HTTPHeaderContentType() ||
			header.Name == core.HTTPHeaderContentLength() ||
			header.Name == core.HTTPHeaderContentEncoding() {
			return core.ErrExchangeContract
		}
		for prior := range index {
			if h.Values[prior].Name == header.Name {
				return core.ErrExchangeContract
			}
		}
	}
	return nil
}

// ServerJSONResponse supplies one typed JSON response.
type ServerJSONResponse[Body core.ValidatedJSONMarshaler] struct {
	Body    Body
	Headers ResponseHeaders
	Status  core.HTTPStatusCode
}

// Validate checks the complete pre-write response.
func (r ServerJSONResponse[Body]) Validate() error {
	if err := validateCallerValue(r.Body); err != nil {
		return responseError(err)
	}
	if err := r.Headers.Validate(); err != nil {
		return responseError(err)
	}
	if err := r.Status.Validate(); err != nil {
		return responseError(err)
	}
	if !r.Status.PermitsResponseBody() {
		return responseError(core.ErrExchangeContract)
	}
	return nil
}

// ServerNoBodyResponse supplies one body-absent response.
type ServerNoBodyResponse struct {
	Headers ResponseHeaders
	Status  core.HTTPStatusCode
}

// Validate checks the complete pre-write no-body response.
func (r ServerNoBodyResponse) Validate() error {
	if err := r.Headers.Validate(); err != nil {
		return responseError(err)
	}
	if err := r.Status.Validate(); err != nil {
		return responseError(err)
	}
	return nil
}

// JSONWriteCall supplies one complete typed JSON response effect.
type JSONWriteCall[Body core.ValidatedJSONMarshaler] struct {
	Call     SocketServerCall
	Response ServerJSONResponse[Body]
}

// NoBodyWriteCall supplies one complete body-absent response effect.
type NoBodyWriteCall struct {
	Call     SocketServerCall
	Response ServerNoBodyResponse
}

// Validate checks one complete typed JSON response effect.
func (call JSONWriteCall[Body]) Validate() error {
	if err := call.Call.validateWrite(); err != nil {
		return err
	}
	if err := call.Response.Validate(); err != nil {
		return err
	}
	return nil
}

// Validate checks one complete body-absent response effect.
func (call NoBodyWriteCall) Validate() error {
	if err := call.Call.validateWrite(); err != nil {
		return err
	}
	return call.Response.Validate()
}

// WriteJSON validates, strictly encodes, and writes one response.
func WriteJSON[
	Body core.ValidatedJSONMarshaler,
](call JSONWriteCall[Body]) error {
	if err := call.Validate(); err != nil {
		return err
	}
	body, err := core.EncodeValidatedJSON(
		call.Response.Body,
		strictJSONLimits(),
	)
	if err != nil {
		return responseError(err)
	}
	if err := call.Call.validateWrite(); err != nil {
		return err
	}
	return writeJSONBytes(
		jsonWriteRequest{
			writer: call.Call.writer, body: body,
			headers: call.Response.Headers, status: call.Response.Status,
		},
	)
}

// WriteNoBody writes one validated body-absent response.
func WriteNoBody(call NoBodyWriteCall) error {
	if err := call.Validate(); err != nil {
		return err
	}
	return writeNoBodyResponse(call)
}

type jsonWriteRequest struct {
	writer  http.ResponseWriter
	body    []byte
	headers ResponseHeaders
	status  core.HTTPStatusCode
}

func writeJSONBytes(request jsonWriteRequest) error {
	return executeResponseWriterOperation(func() error {
		jsonType, err := StandardMediaTypeJSON.HTTPMediaType()
		if err != nil {
			return err
		}
		applyResponseHeaders(request.writer.Header(), request.headers)
		request.writer.Header().Set(
			core.HTTPHeaderContentType().String(),
			jsonType.String(),
		)
		request.writer.Header().Set(
			core.HTTPHeaderContentLength().String(),
			strconv.Itoa(len(request.body)),
		)
		status, _ := request.status.Int()
		request.writer.WriteHeader(status)
		written, writeErr := request.writer.Write(request.body)
		if writeErr != nil {
			return errors.Join(
				core.ErrExchangeResponse,
				core.ErrExchangeWrite,
				writeErr,
			)
		}
		if written != len(request.body) {
			return errors.Join(
				core.ErrExchangeResponse,
				core.ErrExchangeWrite,
				io.ErrShortWrite,
			)
		}
		return nil
	})
}

func writeNoBodyResponse(call NoBodyWriteCall) error {
	return executeResponseWriterOperation(func() error {
		writer := call.Call.writer
		applyResponseHeaders(writer.Header(), call.Response.Headers)
		writer.Header().Set(
			core.HTTPHeaderContentLength().String(),
			strconv.Itoa(0),
		)
		status, _ := call.Response.Status.Int()
		writer.WriteHeader(status)
		return nil
	})
}

func applyResponseHeaders(
	destination http.Header,
	headers ResponseHeaders,
) {
	for _, header := range headers.Values {
		for _, value := range header.Values {
			wire, _ := value.Value()
			destination.Add(header.Name.String(), wire)
		}
	}
}

func containResponseWriterPanic(err *error) {
	if recover() != nil {
		*err = errors.Join(
			core.ErrExchangeResponse,
			core.ErrExchangeWrite,
			core.ErrExchangeContract,
		)
	}
}

func executeResponseWriterOperation(operation func() error) error {
	var result error
	func() {
		defer containResponseWriterPanic(&result)
		result = operation()
	}()
	return result
}

var (
	_ core.Validatable = RouteSemantics{}
	_ core.Validatable = NoBody{}
	_ core.Validatable = JSONReceiveCall{}
	_ core.Validatable = NoBodyReceiveCall{}
	_ core.Validatable = ResponseHeaders{}
	_ core.Validatable = ServerNoBodyResponse{}
	_ core.Validatable = NoBodyWriteCall{}
)
