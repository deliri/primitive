package exchange

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/deliri/primitive/v2027/core"
)

// BoundedReceiveCall supplies one aggregate byte server boundary.
type BoundedReceiveCall struct {
	Call                SocketServerCall
	ExpectedContentType core.HTTPMediaType
	Route               RouteSemantics
}

// StreamReceiveCall supplies one O(1)-memory server receive boundary.
type StreamReceiveCall struct {
	Destination         io.Writer
	Call                SocketServerCall
	ExpectedContentType core.HTTPMediaType
	// Buffer is borrowed copy scratch. Empty uses Go allocation; ReaderFrom owns its window.
	// It must not alias source or destination storage and is reusable after return.
	Buffer []byte
	Route  RouteSemantics
}

// ReceivedBytes owns one complete body plus its optional idempotency key.
type ReceivedBytes struct {
	IdempotencyKey IdempotencyKey
	Body           []byte
}

// Validate checks the optional key. The body may be empty because structural
// body presence is carried by the receive operation, not inferred from length.
func (r ReceivedBytes) Validate() error {
	if r.IdempotencyKey.IsZero() {
		return nil
	}
	return r.IdempotencyKey.Validate()
}

// ReceivedStream reports a server-side transfer. Bytes retains the destination's
// acknowledged count beside a transfer error. A panicking destination call has
// no returned count and cannot establish the extent of that call's effects.
type ReceivedStream struct {
	IdempotencyKey IdempotencyKey
	Bytes          core.ByteLength
}

// Validate checks the optional key.
func (r ReceivedStream) Validate() error {
	if r.IdempotencyKey.IsZero() {
		return nil
	}
	return r.IdempotencyKey.Validate()
}

// ReceiveBounded reads and closes one aggregate body.
func ReceiveBounded(
	call BoundedReceiveCall,
) (ReceivedBytes, error) {
	return executeReceivedBodyOperation(
		call.Call.request,
		func() (ReceivedBytes, error) {
			return receiveBounded(call)
		},
	)
}

func receiveBounded(call BoundedReceiveCall) (ReceivedBytes, error) {
	if err := call.Validate(); err != nil {
		return ReceivedBytes{}, err
	}
	request := call.Call.request
	key, err := receiveIdempotencyKey(request, call.Route)
	if err != nil {
		return ReceivedBytes{}, err
	}
	declared, err := call.Call.declaredBodyLength()
	if err != nil {
		return ReceivedBytes{}, requestError(err)
	}
	body, readErr := readWholeBody(wholeBodyRead{
		context:  request.Context(),
		source:   request.Body,
		declared: declared,
	})
	if readErr != nil {
		return ReceivedBytes{}, asRequestReadError(readErr)
	}
	received := ReceivedBytes{Body: body, IdempotencyKey: key}
	return received, received.Validate()
}

// ReceiveStream copies one request body into the caller-owned destination,
// streams until EOF or failure, and closes the request body. Buffer size never
// limits the complete transfer extent.
func ReceiveStream(
	call StreamReceiveCall,
) (ReceivedStream, error) {
	return executeRequestBodyOperation(
		call.Call.request,
		func() (ReceivedStream, error) {
			return receiveStream(call)
		},
	)
}

func receiveStream(call StreamReceiveCall) (ReceivedStream, error) {
	if err := call.Validate(); err != nil {
		return ReceivedStream{}, err
	}
	request := call.Call.request
	key, err := receiveIdempotencyKey(request, call.Route)
	if err != nil {
		return ReceivedStream{}, err
	}
	if _, err := call.Call.declaredBodyLength(); err != nil {
		return ReceivedStream{}, requestError(err)
	}
	bytes, copyErr := copyDownload(
		downloadCopyRequest{
			context: request.Context(),
			source:  request.Body, destination: call.Destination,
			buffer: call.Buffer,
		},
	)
	receivedBytes, lengthErr := core.NewByteLength(bytes)
	received := ReceivedStream{
		Bytes: receivedBytes, IdempotencyKey: key,
	}
	if err := errors.Join(copyErr, lengthErr); err != nil {
		return received, asRequestReadError(err)
	}
	return received, received.Validate()
}

// Validate checks one aggregate byte server receive boundary.
func (call BoundedReceiveCall) Validate() error {
	if err := errors.Join(call.Call.Validate(), call.Call.ValidateBodyMaximum()); err != nil {
		return requestError(err)
	}
	if err := validateServerIngress(call.Call.request, call.Route); err != nil {
		return err
	}
	return validateRawRequestMetadata(
		rawRequestMetadata{
			request:             call.Call.request,
			expectedContentType: call.ExpectedContentType,
		},
	)
}

// Validate checks one streaming server receive boundary.
func (call StreamReceiveCall) Validate() error {
	if core.WriterIsNil(call.Destination) {
		return requestError(core.ErrExchangeContract)
	}
	if err := call.Call.Validate(); err != nil {
		return requestError(err)
	}
	if err := validateServerIngress(call.Call.request, call.Route); err != nil {
		return err
	}
	return validateRawRequestMetadata(
		rawRequestMetadata{
			request:             call.Call.request,
			expectedContentType: call.ExpectedContentType,
		},
	)
}

type rawRequestMetadata struct {
	request             *http.Request
	expectedContentType core.HTTPMediaType
}

func validateRawRequestMetadata(input rawRequestMetadata) error {
	if input.request.Body == nil {
		return requestError(core.ErrExchangeContract)
	}
	if err := validateRequestContentCoding(input.request.Header); err != nil {
		return err
	}
	if input.expectedContentType.IsZero() {
		return nil
	}
	values := input.request.Header.Values(
		core.HTTPHeaderContentType().String(),
	)
	if len(values) != 1 {
		return requestError(core.ErrExchangeContentType)
	}
	actual, err := core.ParseHTTPMediaType(values[0])
	if err != nil {
		return requestError(errors.Join(core.ErrExchangeContentType, err))
	}
	matches, err := actual.SameBase(input.expectedContentType)
	if err != nil {
		return requestError(errors.Join(core.ErrExchangeContentType, err))
	}
	if !matches {
		return requestError(core.ErrExchangeContentType)
	}
	return nil
}

func executeRequestBodyOperation[Result any](
	request *http.Request,
	operation func() (Result, error),
) (Result, error) {
	var result Result
	var operationErr error
	var closeErr error
	func() {
		defer func() {
			closeErr = closeServerRequestBody(request)
		}()
		result, operationErr = operation()
	}()
	return result, errors.Join(operationErr, closeErr)
}

func closeServerRequestBody(request *http.Request) error {
	if request == nil || request.Body == nil {
		return nil
	}
	return closeRequestBody(request.Body)
}

func closeRequestBody(body io.Closer) (err error) {
	defer func() {
		if recover() != nil {
			err = requestError(core.ErrExchangeContract)
		}
	}()
	if err := body.Close(); err != nil {
		return requestError(err)
	}
	return nil
}

// ServerStreamResponse supplies one raw streaming response. ContentLength is
// optional: nil streams through EOF. A supplied length is exact and rejects
// truncation and additional bytes. The source and optional length are borrowed
// and must remain valid and unchanged until WriteStream returns.
type ServerStreamResponse struct {
	Source        io.Reader
	ContentLength *core.ByteLength
	ContentType   core.HTTPMediaType
	Headers       ResponseHeaders
	// Buffer is borrowed copy scratch, not a response-size ceiling.
	Buffer []byte
	Status core.HTTPStatusCode
}

// Validate checks the complete pre-write streaming response.
func (r ServerStreamResponse) Validate() error {
	if core.ReaderIsNil(r.Source) {
		return responseError(core.ErrExchangeContract)
	}
	if _, err := streamContentLength(r.ContentLength); err != nil {
		return responseError(err)
	}
	if err := r.ContentType.Validate(); err != nil {
		return responseError(core.ErrExchangeContentType)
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

// StreamWriteCall supplies one complete raw streaming response effect.
type StreamWriteCall struct {
	Call     SocketServerCall
	Response ServerStreamResponse
}

// ServerProducedResponse writes incremental bytes directly to the socket.
// ContentLength is optional. A positive declared extent holds its final byte
// until Produce succeeds, so a late failure cannot finish that HTTP body.
// Zero waits for Produce before committing headers. On error the caller must
// send a failure response or abort; Go otherwise sends an implicit empty 200.
// Produce must return its own failure; no whole-response buffer is retained.
type ServerProducedResponse struct {
	Produce       func(context.Context, io.Writer) error
	ContentLength *core.ByteLength
	ContentType   core.HTTPMediaType
	Headers       ResponseHeaders
	Status        core.HTTPStatusCode
}

func (r ServerProducedResponse) Validate() error {
	if r.Produce == nil {
		return responseError(core.ErrExchangeContract)
	}
	if _, err := streamContentLength(r.ContentLength); err != nil {
		return responseError(err)
	}
	if err := r.ContentType.Validate(); err != nil {
		return responseError(core.ErrExchangeContentType)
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

// ProducedWriteCall supplies one direct streaming response effect.
type ProducedWriteCall struct {
	Call     SocketServerCall
	Response ServerProducedResponse
}

func (call ProducedWriteCall) Validate() error {
	if err := call.Call.validateWrite(); err != nil {
		return err
	}
	if call.Response.ContentLength != nil && call.Call.request.Method == http.MethodHead {
		return responseError(core.ErrExchangeContract)
	}
	return call.Response.Validate()
}

// WriteProduced lets a caller produce bytes into Go's ResponseWriter without
// an intermediate pipe or a whole-response buffer. Prefix writes flush through
// Go; an exact response retains its final byte until Produce succeeds. HEAD
// refuses that exact mode because Go sends no response body for that method.
func WriteProduced(call ProducedWriteCall) error {
	if err := call.Validate(); err != nil {
		return err
	}
	return executeResponseWriterOperation(func() error {
		ctx, err := call.Call.Context()
		if err != nil {
			return responseError(err)
		}
		if call.Response.ContentLength != nil {
			return writeProducedExtent(ctx, call)
		}
		writer := call.Call.writer
		applyResponseHeaders(writer.Header(), call.Response.Headers)
		writer.Header().Set(core.HTTPHeaderContentType().String(), call.Response.ContentType.String())
		writer.Header().Del(core.HTTPHeaderContentLength().String())
		status, _ := call.Response.Status.Int()
		writer.WriteHeader(status)
		if err := call.Response.Produce(ctx, producedResponseWriter{context: ctx, writer: writer}); err != nil {
			return errors.Join(core.ErrExchangeResponse, core.ErrExchangeWrite, err)
		}
		return nil
	})
}

// The exact writer retains only the final byte, not an input-dependent buffer.
// Its sticky failure also catches a producer which ignores a rejected Write.
type producedExtentWriter struct {
	destination producedResponseWriter
	remaining   uint64
	final       [1]byte
	hasFinal    bool
	failure     error
}

func (w *producedExtentWriter) Write(data []byte) (int, error) {
	if w.failure != nil {
		return 0, w.failure
	}
	if err := contextAfterTransfer(w.destination.context); err != nil {
		w.failure = err
		return 0, err
	}
	if uint64(len(data)) > w.remaining {
		w.failure = core.ErrExchangeBodyLimit
		return 0, w.failure
	}
	if len(data) == 0 {
		return 0, nil
	}
	forward := data
	finishes := uint64(len(data)) == w.remaining
	if finishes {
		forward = data[:len(data)-1]
	}
	n := 0
	var err error
	if len(forward) != 0 {
		n, err = w.destination.Write(forward)
		if n < 0 || n > len(forward) {
			w.failure = errors.Join(core.ErrExchangeContract, err)
			return 0, w.failure
		}
		w.remaining -= uint64(n)
		if err != nil {
			w.failure = err
			return n, err
		}
	}
	if finishes {
		w.final[0], w.hasFinal = data[len(data)-1], true
		w.remaining--
		n++
	}
	return n, nil
}

func writeProducedExtent(ctx context.Context, call ProducedWriteCall) error {
	length, err := streamContentLength(call.Response.ContentLength)
	if err != nil || length < 0 {
		return responseError(errors.Join(core.ErrExchangeResponse, err))
	}
	writer := call.Call.writer
	commit := func() {
		applyResponseHeaders(writer.Header(), call.Response.Headers)
		writer.Header().Set(core.HTTPHeaderContentType().String(), call.Response.ContentType.String())
		writer.Header().Set(core.HTTPHeaderContentLength().String(), strconv.FormatInt(length, 10))
		status, _ := call.Response.Status.Int()
		writer.WriteHeader(status)
	}
	if length != 0 {
		commit()
	}
	destination := producedResponseWriter{context: ctx, writer: writer}
	exact := producedExtentWriter{destination: destination, remaining: uint64(length)}
	producerErr := call.Response.Produce(ctx, &exact)
	if err := errors.Join(producerErr, exact.failure); err != nil {
		return errors.Join(core.ErrExchangeResponse, core.ErrExchangeWrite, err)
	}
	if exact.remaining != 0 {
		return errors.Join(core.ErrExchangeResponse, core.ErrExchangeWrite, io.ErrUnexpectedEOF)
	}
	if err := contextAfterTransfer(ctx); err != nil {
		return errors.Join(core.ErrExchangeResponse, core.ErrExchangeWrite, err)
	}
	if length == 0 {
		commit()
	} else if !exact.hasFinal {
		return responseError(core.ErrExchangeContract)
	}
	var final []byte
	if exact.hasFinal {
		final = exact.final[:]
	}
	_, err = destination.Write(final)
	if err != nil {
		return errors.Join(core.ErrExchangeResponse, core.ErrExchangeWrite, err)
	}
	return nil
}

type producedResponseWriter struct {
	context context.Context
	writer  http.ResponseWriter
}

func (w producedResponseWriter) Write(p []byte) (int, error) {
	if err := w.context.Err(); err != nil {
		return 0, err
	}
	n, err := w.writer.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = http.NewResponseController(w.writer).Flush()
	}
	if err == nil {
		err = w.context.Err()
	}
	return n, err
}

// Validate checks one complete streaming response effect.
func (call StreamWriteCall) Validate() error {
	if err := call.Call.validateWrite(); err != nil {
		return err
	}
	return call.Response.Validate()
}

// WriteStream copies one caller-owned source through Go's ResponseWriter.
func WriteStream(call StreamWriteCall) error {
	if err := call.Validate(); err != nil {
		return err
	}
	return writeServerStream(call)
}

func writeServerStream(call StreamWriteCall) error {
	return executeResponseWriterOperation(func() error {
		writer := call.Call.writer
		applyResponseHeaders(writer.Header(), call.Response.Headers)
		writer.Header().Set(
			core.HTTPHeaderContentType().String(),
			call.Response.ContentType.String(),
		)
		length, _ := streamContentLength(call.Response.ContentLength)
		if call.Response.ContentLength == nil {
			writer.Header().Del(core.HTTPHeaderContentLength().String())
		} else {
			writer.Header().Set(core.HTTPHeaderContentLength().String(), strconv.FormatInt(length, 10))
		}
		status, _ := call.Response.Status.Int()
		writer.WriteHeader(status)
		return writeStreamBody(call)
	})
}

func writeStreamBody(call StreamWriteCall) error {
	ctx, err := call.Call.Context()
	if err != nil {
		return responseError(err)
	}
	if call.Response.ContentLength == nil {
		_, err = copyDownload(downloadCopyRequest{context: ctx, source: call.Response.Source, destination: call.Call.writer, buffer: call.Response.Buffer})
		if err != nil {
			return errors.Join(core.ErrExchangeResponse, core.ErrExchangeWrite, err)
		}
		return nil
	}
	length := call.Response.ContentLength.Uint64()
	if length == 0 {
		return probeEmptyResponseSource(ctx, call.Response.Source)
	}
	limit, err := core.NewByteCount(length)
	if err != nil {
		return responseError(err)
	}
	written, copyErr := copyDownload(
		downloadCopyRequest{
			context: ctx, source: call.Response.Source,
			destination: call.Call.writer, limit: &limit, buffer: call.Response.Buffer,
		},
	)
	if copyErr != nil {
		return errors.Join(
			core.ErrExchangeResponse,
			core.ErrExchangeWrite,
			copyErr,
		)
	}
	if written != length {
		return errors.Join(
			core.ErrExchangeResponse,
			core.ErrExchangeWrite,
			io.ErrUnexpectedEOF,
		)
	}
	return nil
}

func probeEmptyResponseSource(ctx context.Context, source io.Reader) error {
	if err := probeStreamEnd(ctx, source); err != nil {
		return errors.Join(core.ErrExchangeResponse, core.ErrExchangeWrite, err)
	}
	return nil
}

// ServerBoundedResponse supplies one aggregate byte response.
type ServerBoundedResponse struct {
	ContentType core.HTTPMediaType
	Body        []byte
	Headers     ResponseHeaders
	Status      core.HTTPStatusCode
}

// Validate checks the complete pre-write response.
func (r ServerBoundedResponse) Validate() error {
	if err := r.ContentType.Validate(); err != nil {
		return responseError(core.ErrExchangeContentType)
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

// BoundedWriteCall supplies one complete aggregate byte response effect.
type BoundedWriteCall struct {
	Call     SocketServerCall
	Response ServerBoundedResponse
}

// Validate checks one complete aggregate byte response effect.
func (call BoundedWriteCall) Validate() error {
	if err := call.Call.validateWrite(); err != nil {
		return err
	}
	return call.Response.Validate()
}

// WriteBounded writes one complete byte response without changing its content.
func WriteBounded(call BoundedWriteCall) error {
	if err := call.Validate(); err != nil {
		return err
	}
	return writeServerBounded(call)
}

func writeServerBounded(call BoundedWriteCall) error {
	return executeResponseWriterOperation(func() error {
		writer := call.Call.writer
		applyResponseHeaders(writer.Header(), call.Response.Headers)
		writer.Header().Set(
			core.HTTPHeaderContentType().String(),
			call.Response.ContentType.String(),
		)
		writer.Header().Set(
			core.HTTPHeaderContentLength().String(),
			strconv.Itoa(len(call.Response.Body)),
		)
		status, _ := call.Response.Status.Int()
		writer.WriteHeader(status)
		written, writeErr := writer.Write(call.Response.Body)
		if writeErr != nil {
			return errors.Join(
				core.ErrExchangeResponse,
				core.ErrExchangeWrite,
				writeErr,
			)
		}
		if written != len(call.Response.Body) {
			return errors.Join(
				core.ErrExchangeResponse,
				core.ErrExchangeWrite,
				io.ErrShortWrite,
			)
		}
		return nil
	})
}

var (
	_ core.Validatable = BoundedReceiveCall{}
	_ core.Validatable = StreamReceiveCall{}
	_ core.Validatable = ReceivedBytes{}
	_ core.Validatable = ReceivedStream{}
	_ core.Validatable = ServerStreamResponse{}
	_ core.Validatable = StreamWriteCall{}
	_ core.Validatable = ServerBoundedResponse{}
	_ core.Validatable = BoundedWriteCall{}
)
