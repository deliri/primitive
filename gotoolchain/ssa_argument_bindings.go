package gotoolchain

import (
	"context"
	"errors"
	"go/types"
	"iter"
	"slices"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
	"golang.org/x/tools/go/ssa"
)

// SSAArgumentBindingsRequest selects one actual synchronous invocation and one
// value in its caller. It does not request a call graph or helper traversal.
type SSAArgumentBindingsRequest struct {
	Call     *ssa.Call
	Argument ssa.Value
}

func (r SSAArgumentBindingsRequest) Validate() error {
	if r.Call == nil || !nativeReceiverValuePresent(r.Argument) {
		return core.ErrGoToolchainContract
	}
	return nil
}
func (SSAArgumentBindingsRequest) goToolchainInternalFlow() {}

// SSAArgumentBindingObservation lends a native callee parameter or free variable
// bound to the selected caller value. Multiple observations remain distinct;
// no binding, alias, or function population is retained.
type SSAArgumentBindingObservation struct {
	Function *ssa.Function
	Local    ssa.Value
}

func (o SSAArgumentBindingObservation) Validate() error {
	if o.Function == nil || !nativeReceiverValuePresent(o.Local) || o.Local.Parent() != o.Function {
		return core.ErrGoToolchainOutput
	}
	switch o.Local.(type) {
	case *ssa.Parameter, *ssa.FreeVar:
		return nil
	default:
		return core.ErrGoToolchainOutput
	}
}
func (SSAArgumentBindingObservation) goToolchainInternalFlow() {}

// ArgumentBindings follows only this call's native argument and closure layout.
// Opaque calls, imported bodies, compiler wrappers and known untaken calls lend
// no source binding. All native operand custody is checked before the first
// observation, so a malformed later argument cannot lend a valid prefix.
func (v SSAUnitView) ArgumentBindings(ctx context.Context, r SSAArgumentBindingsRequest) iter.Seq2[SSAArgumentBindingObservation, error] {
	return v.argumentBindings(ctx, r, nil)
}

func (v SSAUnitView) argumentBindings(ctx context.Context, r SSAArgumentBindingsRequest, invocation *SSAArgumentInvocationFrame) iter.Seq2[SSAArgumentBindingObservation, error] {
	return func(yield func(SSAArgumentBindingObservation, error) bool) {
		refuse := func(err error) { yield(SSAArgumentBindingObservation{}, err) }
		common, err := v.bindingCall(ctx, r)
		if err != nil {
			refuse(err)
			return
		}
		if common == nil {
			return
		}
		source, closure, sourceErr := v.sourceFunctionValue(ctx, common.Value, r.Call, invocation)
		if sourceErr != nil {
			refuse(sourceErr)
			return
		}
		target := source.Function
		if target == nil {
			return
		}
		if len(common.Args) != len(target.Params) {
			refuse(core.ErrGoToolchainOutput)
			return
		}
		selectedCapture, captureErr := argumentCaptureSource(ctx, r, invocation, closure)
		if captureErr != nil {
			refuse(captureErr)
			return
		}
		// Validate the complete native layout before lending any match.
		if validationErr := v.validateArgumentBindingOperands(ctx, r.Call, target, closure); validationErr != nil {
			refuse(validationErr)
			return
		}
		yieldArgumentBindings(ctx, argumentBindingInputs{request: r, target: target, closure: closure, capture: selectedCapture}, yield)
	}
}

func (v SSAUnitView) bindingCall(ctx context.Context, r SSAArgumentBindingsRequest) (*ssa.CallCommon, error) {
	if err := errors.Join(temporal.Wait(temporal.WaitRequest{Context: ctx}), v.Validate(), r.Validate()); err != nil {
		return nil, err
	}
	if err := v.referrerInstructionMembership(r.Call); err != nil {
		return nil, err
	}
	if r.Argument.Parent() != r.Call.Parent() || !v.ownsStorageValue(r.Argument) {
		return nil, core.ErrGoToolchainContract
	}
	untaken, err := argumentCallUntakenBlock(r.Call.Block())
	if err != nil || untaken {
		return nil, err
	}
	common := r.Call.Common()
	if !nativeReceiverValuePresent(common.Value) {
		return nil, core.ErrGoToolchainOutput
	}
	if _, builtin := common.Value.(*ssa.Builtin); builtin {
		return nil, nil
	}
	return common, nil
}

type argumentBindingInputs struct {
	request SSAArgumentBindingsRequest
	target  *ssa.Function
	closure *ssa.MakeClosure
	capture ssa.Value
}

func (argumentBindingInputs) goToolchainInternalFlow() {}

func yieldArgumentBindings(ctx context.Context, inputs argumentBindingInputs, yield func(SSAArgumentBindingObservation, error) bool) {
	visit := func(operand, selected, local ssa.Value) bool {
		if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
			yield(SSAArgumentBindingObservation{}, err)
			return false
		}
		matched, err := argumentCallOperand(operand, selected)
		if err != nil {
			yield(SSAArgumentBindingObservation{}, err)
			return false
		}
		return !matched || yield(SSAArgumentBindingObservation{Function: inputs.target, Local: local}, nil)
	}
	if inputs.closure != nil {
		for i, operand := range inputs.closure.Bindings {
			if !visit(operand, inputs.capture, inputs.target.FreeVars[i]) {
				return
			}
		}
	}
	for i, operand := range inputs.request.Call.Common().Args {
		if !visit(operand, inputs.request.Argument, inputs.target.Params[i]) {
			return
		}
	}
	if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
		yield(SSAArgumentBindingObservation{}, err)
	}
}

// Borrow the selected capture from the existing native caller chain. Captures
// and ordinary arguments may originate in different native functions; neither
// a copied binding environment nor a second ancestry population is required.
func argumentCaptureSource(ctx context.Context, request SSAArgumentBindingsRequest, invocation *SSAArgumentInvocationFrame, closure *ssa.MakeClosure) (ssa.Value, error) {
	if closure == nil || closure.Parent() == request.Call.Parent() {
		return request.Argument, nil
	}
	for invocation != nil && invocation.binding.Function != closure.Parent() {
		if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
			return nil, err
		}
		invocation = invocation.caller
	}
	if invocation == nil {
		return nil, core.ErrGoToolchainOutput
	}
	return invocation.binding.Local, nil
}

// Native declaration lookup and the compiler's lexical parent loan authenticate
// function identity without copying a function registry.
func (v SSAUnitView) argumentBindingFunctionOwned(fn *ssa.Function) bool {
	for fn != nil && fn.Prog == v.Program {
		// Go owns the synthetic initializer even though it has no types.Func.
		// Exact package-member identity authenticates its lexical children.
		if fn == v.Package.Func("init") {
			return true
		}
		if object, ok := fn.Object().(*types.Func); ok {
			return v.ownsBindingDeclaration(fn, object)
		}
		parent := fn.Parent()
		if parent == nil {
			return false
		}
		present := slices.Contains(parent.AnonFuncs, fn)
		if !present {
			return false
		}
		fn = parent
	}
	return false
}

func (v SSAUnitView) ownsBindingDeclaration(fn *ssa.Function, object *types.Func) bool {
	owned := v.Program.FuncValue(object.Origin())
	if owned == fn {
		return true
	}
	// Go gives generic method instances their own object. Its origin
	// binds the declaration; the private block parent binds this exact
	// native instance and refuses a copied function or block.
	return owned != nil && fn.Origin() == owned && fn.Syntax() == owned.Syntax() &&
		len(fn.Blocks) != 0 && fn.Blocks[0] != nil && fn.Blocks[0].Parent() == fn && fn.Blocks[0].Index == 0
}

// Authenticate one native binding without creating an operand index. Entry and
// capture values have no instruction position; instructions must precede the
// actual loan boundary.
func (v SSAUnitView) argumentBindingOperand(ctx context.Context, operand ssa.Value, binding SSAArgumentBindingObservation, before ssa.Instruction) error {
	if !nativeReceiverValuePresent(operand) || binding.Validate() != nil || !types.AssignableTo(operand.Type(), binding.Local.Type()) {
		return core.ErrGoToolchainOutput
	}
	owned := false
	switch native := operand.(type) {
	case *ssa.Function:
		owned = v.argumentBindingFunctionOwned(native)
	case *ssa.Parameter, *ssa.FreeVar, *ssa.Const, *ssa.Global:
		owned = v.ownsStorageValue(operand)
	case *ssa.Alloc:
		return v.bindingCellBefore(ctx, native, before)
	default:
		return v.fieldReadOperandBefore(ctx, operand, before)
	}
	if !owned || operand.Parent() != nil && operand.Parent() != before.Parent() {
		return core.ErrGoToolchainOutput
	}
	return nil
}

// A capture cell is already a concrete instruction. The dominance check
// authenticates both block and instruction identities in the current unit.
func (v SSAUnitView) bindingCellBefore(ctx context.Context, cell *ssa.Alloc, before ssa.Instruction) error {
	if cell.Block() == nil || before.Block() == nil || cell == before || cell.Parent() != before.Parent() {
		return core.ErrGoToolchainOutput
	}
	order, err := v.InstructionDominates(ctx, SSAInstructionOrderRequest{Before: cell, After: before})
	if err != nil {
		return errors.Join(core.ErrGoToolchainOutput, err)
	}
	if !order.Proven {
		return core.ErrGoToolchainOutput
	}
	return nil
}

var _ internalFlow = SSAArgumentBindingsRequest{}
var _ internalFlow = SSAArgumentBindingObservation{}

// Validate both borrowed native lanes before the first observation. A closure's
// captures are authenticated at their actual creation, including when the
// invocation later occurs in a helper's distinct native function.
func (v SSAUnitView) validateArgumentBindingOperands(ctx context.Context, call *ssa.Call, target *ssa.Function, closure *ssa.MakeClosure) error {
	if err := v.validateCaptures(ctx, closure, target); err != nil {
		return err
	}
	for i, operand := range call.Common().Args {
		if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
			return err
		}
		if err := v.argumentBindingOperand(ctx, operand, SSAArgumentBindingObservation{Function: target, Local: target.Params[i]}, call); err != nil {
			return err
		}
	}
	return nil
}

func (v SSAUnitView) validateCaptures(ctx context.Context, closure *ssa.MakeClosure, target *ssa.Function) error {
	var captures []ssa.Value
	if closure != nil {
		captures = closure.Bindings
	}
	if len(captures) != len(target.FreeVars) {
		return core.ErrGoToolchainOutput
	}
	for i, operand := range captures {
		if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
			return err
		}
		if err := v.argumentBindingOperand(ctx, operand, SSAArgumentBindingObservation{Function: target, Local: target.FreeVars[i]}, closure); err != nil {
			return err
		}
	}
	return nil
}
