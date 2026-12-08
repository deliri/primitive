package shutdown

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"

	"github.com/deliri/primitive/v2026/contextstate"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

const (
	// signalTransitionCapacity buffers the first signal and the one signal that
	// may escalate it. Delivery follows os/signal: bursts may be coalesced or
	// dropped when the bounded channel is full. This is not a lossless queue.
	signalTransitionCapacity = 2
	// escalationCapacity retains the single escalation fact a run can publish,
	// so the owning goroutine never blocks on an absent consumer.
	escalationCapacity = 1
	// controllerChannelCapacity makes the two closed notification channels'
	// fixed ownership explicit to structural analysis.
	controllerChannelCapacity = 1
)

// SignalPolicy owns the two possible escalation triggers.
type SignalPolicy struct {
	GracePeriod  temporal.Duration
	GraceExpiry  GraceExpiryAction
	SecondSignal SecondSignalAction
}

func (p SignalPolicy) Validate() error {
	if err := p.GraceExpiry.Validate(); err != nil {
		return err
	}
	if err := p.SecondSignal.Validate(); err != nil {
		return err
	}
	if err := p.GracePeriod.Validate(); err != nil {
		return contractError(diagnosticGracePeriodInvalid, err)
	}
	if (p.GraceExpiry == GraceExpiryEscalate) != !p.GracePeriod.IsZero() {
		return contractError(diagnosticGracePeriodCoupling)
	}
	return nil
}

// Escalation is one immutable request for composition-root policy.
type Escalation struct {
	reason  EscalationReason
	first   SignalKind
	trigger SignalKind
	valid   bool
}

func (e Escalation) Reason() EscalationReason  { return e.reason }
func (e Escalation) FirstSignal() SignalKind   { return e.first }
func (e Escalation) TriggerSignal() SignalKind { return e.trigger }

func (e Escalation) Validate() error {
	if !e.valid {
		return contractError(diagnosticEscalationUnset)
	}
	if err := e.reason.Validate(); err != nil {
		return err
	}
	if err := e.first.Validate(); err != nil {
		return err
	}
	if e.reason == EscalationSecondSignal {
		return e.trigger.Validate()
	}
	if e.trigger != SignalKindUnknown {
		return contractError(diagnosticGraceEscalationTrigger)
	}
	return nil
}

// SignalCause is the authentic first signal attached to Controller.Context.
type SignalCause struct {
	kind      SignalKind
	authentic bool
}

func (e SignalCause) Kind() SignalKind { return e.kind }

func (e SignalCause) Validate() error {
	if !e.authentic {
		return contractError(diagnosticSignalCauseUnauthentic)
	}
	return e.kind.Validate()
}

func (e SignalCause) Error() string {
	if e.Validate() != nil {
		return core.ErrShutdownContract.Error()
	}
	return fmt.Sprintf("shutdown: received %s signal", e.kind)
}

func (e SignalCause) Unwrap() error {
	if e.Validate() != nil {
		return core.ErrShutdownContract
	}
	return core.ErrShutdownSignalReceived
}

// WatchRequest starts one owned OS-signal observation.
type WatchRequest struct {
	Parent context.Context
	Policy SignalPolicy
	Set    SignalSet
}

func (r WatchRequest) Validate() error {
	if err := contextstate.Validate(r.Parent); err != nil {
		return contractError(diagnosticParentContext, err)
	}
	if err := r.Policy.Validate(); err != nil {
		return err
	}
	return r.Set.Validate()
}

type signalSource struct {
	events  <-chan os.Signal
	release func()
}

// Controller owns one signal subscription and its sole goroutine.
type Controller struct {
	ctx         context.Context
	parentDone  <-chan struct{}
	runErr      error
	closeErr    error
	cancel      context.CancelCauseFunc
	source      signalSource
	stop        chan struct{}
	done        chan struct{}
	escalated   chan Escalation
	closeOnce   sync.Once
	releaseOnce sync.Once
}

// Watch registers the requested platform signal set.
func Watch(request WatchRequest) (*Controller, error) {
	if err := request.Validate(); err != nil {
		return nil, err
	}
	registered := operatingSystemSignals(request.Set)
	if len(registered) == 0 {
		return nil, contractError(diagnosticSignalProjectionEmpty)
	}
	events := make(chan os.Signal, signalTransitionCapacity)
	signal.Notify(events, registered...)
	source := signalSource{
		events:  events,
		release: func() { signal.Stop(events) },
	}
	controller, err := watchValidatedSource(request, source)
	if err != nil {
		source.release()
		return nil, err
	}
	return controller, nil
}

func watchSource(request WatchRequest, source signalSource) (*Controller, error) {
	if err := request.Validate(); err != nil {
		return nil, err
	}
	return watchValidatedSource(request, source)
}

func watchValidatedSource(request WatchRequest, source signalSource) (controller *Controller, err error) {
	var cancel context.CancelCauseFunc
	defer func() {
		if err != nil {
			if cancel != nil {
				err = errors.Join(err, cancelContext(cancel, context.Canceled))
			}
			controller = nil
		}
	}()
	defer recoverContextPanic(&err)
	if source.events == nil || source.release == nil {
		return nil, contractError(diagnosticSignalSourceIncomplete)
	}
	// Acquire the observer's channel while construction is contained. Go still
	// owns cancellation propagation; the observer never re-enters parent.Done.
	parentDone := request.Parent.Done()
	var ctx context.Context
	ctx, cancel = context.WithCancelCause(request.Parent)
	controller = &Controller{
		ctx:        ctx,
		parentDone: parentDone,
		cancel:     cancel,
		source:     source,
		stop:       make(chan struct{}, controllerChannelCapacity),
		done:       make(chan struct{}, controllerChannelCapacity),
		escalated:  make(chan Escalation, escalationCapacity),
	}
	go controller.run(request.Policy)
	return controller, nil
}

func (c *Controller) Context() context.Context {
	if c == nil {
		return nil
	}
	return c.ctx
}

func (c *Controller) Done() <-chan struct{} {
	if c == nil {
		return nil
	}
	return c.done
}

func (c *Controller) Escalated() <-chan Escalation {
	if c == nil {
		return nil
	}
	return c.escalated
}

func (c *Controller) Close() error {
	if c == nil {
		return contractError(diagnosticControllerNil)
	}
	// A zero Controller holds no channels and no cancel: closing it would
	// close a nil channel and then wait on one forever. Watch is the one
	// constructor, and skipping it is a caller defect to report loudly.
	if c.stop == nil || c.done == nil || c.cancel == nil {
		return contractError(diagnosticControllerUnconstructed)
	}
	c.closeOnce.Do(func() {
		close(c.stop)
		// The observer ends the subscription and admits a signal it had
		// already been handed, so its cause is settled before this one.
		<-c.done
		c.closeErr = cancelContext(c.cancel, context.Canceled)
	})
	return errors.Join(c.closeErr, c.runErr)
}

func (c *Controller) release() {
	c.releaseOnce.Do(c.source.release)
}

func (c *Controller) run(policy SignalPolicy) {
	defer close(c.done)
	defer close(c.escalated)
	defer c.release()
	defer recoverContextPanic(&c.runErr)
	first, ok := c.waitFirst()
	if !ok {
		return
	}
	grace, stopGrace, err := escalationGrace(c.ctx, policy)
	if err != nil {
		c.cancel(contractError(diagnosticGraceProjection, err))
		return
	}
	defer stopGrace()
	c.cancel(SignalCause{kind: first, authentic: true})
	if policy.SecondSignal == SecondSignalRelease {
		c.release()
	}
	if policy.SecondSignal == SecondSignalRelease &&
		policy.GraceExpiry == GraceExpiryDisabled {
		return
	}
	c.waitEscalation(escalationWait{
		grace: grace, policy: policy, first: first,
	})
}

func escalationGrace(parent context.Context, policy SignalPolicy) (<-chan struct{}, context.CancelFunc, error) {
	if policy.GraceExpiry == GraceExpiryDisabled {
		return nil, func() {}, nil
	}
	grace, cancel, err := temporal.WithTimeout(temporal.TimeoutRequest{
		Parent:   context.WithoutCancel(parent),
		Duration: policy.GracePeriod,
	})
	if err != nil {
		return nil, func() {}, err
	}
	return grace.Done(), cancel, nil
}

func (c *Controller) waitFirst() (SignalKind, bool) {
	for {
		select {
		case <-c.stop:
			c.admitDelivered()
			return SignalKindUnknown, false
		case <-c.ctx.Done():
			return SignalKindUnknown, false
		case observed, open := <-c.source.events:
			if !open {
				c.cancel(signalSourceError(diagnosticSignalSourceClosed))
				return SignalKindUnknown, false
			}
			kind := classifyOperatingSystemSignal(observed)
			if kind.IsValid() {
				return kind, true
			}
		}
	}
}

// admitDelivered ends the subscription and cancels with a first signal that
// reached the source before it ended. os/signal either delivers a signal to
// the channel or leaves it to the default action, so a delivered signal that
// Close discarded would be lost to the process and to any image that
// replaces it. Close ends the observation, so nothing escalates afterwards.
func (c *Controller) admitDelivered() {
	c.release()
	for {
		select {
		case observed, open := <-c.source.events:
			if !open {
				return
			}
			kind := classifyOperatingSystemSignal(observed)
			if kind.IsValid() {
				c.cancel(SignalCause{kind: kind, authentic: true})
				return
			}
		default:
			return
		}
	}
}

type escalationWait struct {
	grace  <-chan struct{}
	policy SignalPolicy
	first  SignalKind
}

func (c *Controller) waitEscalation(request escalationWait) {
	events := c.source.events
	if request.policy.SecondSignal == SecondSignalRelease {
		events = nil
	}
	for {
		// c.parentDone is the captured parent Done channel and c.stop joins Close; calling parent.Done here reintroduces the reviewed panic.
		select {
		case <-c.stop:
			return
		case <-c.parentDone:
			return
		case <-request.grace:
			c.publish(newGraceEscalation(request.first))
			return
		case observed, open := <-events:
			if !open {
				return
			}
			kind := classifyOperatingSystemSignal(observed)
			if !kind.IsValid() {
				continue
			}
			c.publish(newSignalEscalation(request.first, kind))
			return
		}
	}
}

func (c *Controller) publish(escalation Escalation) {
	c.release()
	c.escalated <- escalation
}

func newSignalEscalation(first, trigger SignalKind) Escalation {
	return Escalation{
		reason:  EscalationSecondSignal,
		first:   first,
		trigger: trigger,
		valid:   true,
	}
}

func newGraceEscalation(first SignalKind) Escalation {
	return Escalation{
		reason: EscalationGraceExpired,
		first:  first,
		valid:  true,
	}
}

var (
	_ core.Validatable = SignalPolicy{}
	_ core.Validatable = Escalation{}
	_ core.Validatable = SignalCause{}
	_ core.Validatable = WatchRequest{}
	_ core.Validatable = ContextPanicError{}
	_ core.OffWireEnum = PhaseUnknown
	_ core.OffWireEnum = StepOutcomeUnknown
	_ core.OffWireEnum = SignalKindUnknown
	_ core.OffWireEnum = SignalSetUnknown
	_ core.OffWireEnum = SecondSignalActionUnknown
	_ core.OffWireEnum = GraceExpiryActionUnknown
	_ core.OffWireEnum = EscalationReasonUnknown
)

// cancelContext contains parent-method panics from Go's removeChild path. The
// standard child is already canceled before Go unlinks it from the parent.
func cancelContext(cancel context.CancelCauseFunc, cause error) error {
	var err error
	func() {
		defer recoverContextPanic(&err)
		cancel(cause)
	}()
	return err
}
