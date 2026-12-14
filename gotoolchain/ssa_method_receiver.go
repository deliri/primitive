package gotoolchain

import (
	"context"
	"errors"
	"go/types"
	"reflect"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
	"golang.org/x/tools/go/ssa"
)

// SSAMethodReceiverRequest selects one actual native call, defer or go instruction.
type SSAMethodReceiverRequest struct{ Call ssa.CallInstruction }

func (r SSAMethodReceiverRequest) Validate() error {
	if r.Call == nil || reflect.ValueOf(r.Call).IsNil() {
		return core.ErrGoToolchainContract
	}
	return nil
}
func (SSAMethodReceiverRequest) goToolchainInternalFlow() {}

// SSAMethodReceiverObservation lends the called method and its actual receiver
// operand. An ordinary function or opaque callable has neither. This describes
// the native call layout, without resolving storage or promoted field paths.
type SSAMethodReceiverObservation struct {
	Method   *types.Func
	Receiver ssa.Value
}

func (o SSAMethodReceiverObservation) Validate() error {
	if o.Method == nil && o.Receiver == nil {
		return nil
	}
	if o.Method == nil || o.Method.Signature() == nil || o.Method.Signature().Recv() == nil || !nativeReceiverValuePresent(o.Receiver) {
		return core.ErrGoToolchainOutput
	}
	return nil
}
func (SSAMethodReceiverObservation) goToolchainInternalFlow() {}

// MethodReceiver borrows Go's direct, interface or bound method receiver. It
// validates actual call and operand custody and retains no operand population.
// Native compiler construction remains owned by WithSSAUnit.
func (v SSAUnitView) MethodReceiver(ctx context.Context, r SSAMethodReceiverRequest) (out SSAMethodReceiverObservation, err error) {
	defer func() {
		if err == nil {
			err = temporal.Wait(temporal.WaitRequest{Context: ctx})
		}
		if err != nil {
			out = SSAMethodReceiverObservation{}
		}
	}()
	if err = errors.Join(temporal.Wait(temporal.WaitRequest{Context: ctx}), v.Validate(), r.Validate()); err != nil {
		return out, err
	}
	reachable, err := v.methodCallReachable(r.Call)
	if !reachable {
		return out, err
	}
	common, err := v.methodCall(ctx, r.Call)
	if err != nil || common == nil {
		return out, err
	}
	method, err := nativeReceiverMethod(common)
	if err != nil || method == nil {
		return out, err
	}
	receiver, err := nativeMethodOperand(common, method)
	if err != nil {
		return out, err
	}
	return SSAMethodReceiverObservation{Method: method, Receiver: receiver}, v.validateMethodOperand(receiver, r.Call)
}

func (v SSAUnitView) methodCallReachable(call ssa.CallInstruction) (bool, error) {
	block := call.Block()
	if block == nil || block.Parent() == nil {
		return false, core.ErrGoToolchainContract
	}
	if err := v.referrerInstructionMembership(call); err != nil {
		return false, err
	}
	untaken, err := argumentCallUntakenBlock(block)
	return !untaken && err == nil, err
}

func (v SSAUnitView) methodCall(ctx context.Context, call ssa.CallInstruction) (*ssa.CallCommon, error) {
	common := call.Common()
	if !nativeReceiverValuePresent(common.Value) {
		return nil, core.ErrGoToolchainOutput
	}
	signature, signatureErr := nativeArgumentCallSignature(common)
	if signatureErr != nil {
		return nil, signatureErr
	}
	if err := v.sourceCallArguments(ctx, call, signature); err != nil {
		return nil, err
	}
	if _, builtin := common.Value.(*ssa.Builtin); builtin {
		return nil, nil
	}
	if err := v.functionArgumentBefore(ctx, common.Value, call); err != nil {
		return nil, err
	}
	if closure, bound := common.Value.(*ssa.MakeClosure); bound {
		if target, native := closure.Fn.(*ssa.Function); !native || target == nil {
			return nil, core.ErrGoToolchainOutput
		} else if len(closure.Bindings) != len(target.FreeVars) {
			return nil, core.ErrGoToolchainOutput
		}
	}
	return common, nil
}

func nativeReceiverMethod(common *ssa.CallCommon) (*types.Func, error) {
	method := common.Method
	if target := common.StaticCallee(); target != nil {
		if target.Signature == nil {
			return nil, core.ErrGoToolchainOutput
		}
		method, _ = target.Object().(*types.Func)
	}
	if method == nil {
		return nil, nil
	}
	if method.Signature() == nil {
		return nil, core.ErrGoToolchainOutput
	}
	if method.Signature().Recv() == nil {
		if common.IsInvoke() {
			return nil, core.ErrGoToolchainOutput
		}
		return nil, nil
	}
	return method, nil
}

func nativeMethodOperand(common *ssa.CallCommon, method *types.Func) (ssa.Value, error) {
	if common.IsInvoke() {
		return checkedMethodOperand(common.Value, method.Signature().Recv().Type())
	}
	if closure, bound := common.Value.(*ssa.MakeClosure); bound {
		return boundMethodOperand(closure)
	}
	callee := common.StaticCallee()
	if callee == nil || callee.Signature == nil || len(common.Args) == 0 {
		return nil, core.ErrGoToolchainOutput
	}
	signature := callee.Signature
	if signature.Recv() != nil {
		return checkedMethodOperand(common.Args[0], signature.Recv().Type())
	}
	if signature.Params().Len() == 0 {
		return nil, core.ErrGoToolchainOutput
	}
	return checkedMethodOperand(common.Args[0], signature.Params().At(0).Type())
}

func boundMethodOperand(closure *ssa.MakeClosure) (ssa.Value, error) {
	target, ok := closure.Fn.(*ssa.Function)
	if !ok || target == nil || len(closure.Bindings) != 1 || len(target.FreeVars) != 1 || target.FreeVars[0] == nil {
		return nil, core.ErrGoToolchainOutput
	}
	return checkedMethodOperand(closure.Bindings[0], target.FreeVars[0].Type())
}

func checkedMethodOperand(receiver ssa.Value, expected types.Type) (ssa.Value, error) {
	if !nativeReceiverValuePresent(receiver) || expected == nil || !types.AssignableTo(receiver.Type(), expected) {
		return nil, core.ErrGoToolchainOutput
	}
	return receiver, nil
}

func (v SSAUnitView) validateMethodOperand(receiver ssa.Value, call ssa.CallInstruction) error {
	if receiver == nil || receiver.Parent() != nil && receiver.Parent() != call.Parent() {
		return core.ErrGoToolchainOutput
	}
	if instruction, native := receiver.(ssa.Instruction); native {
		if err := v.referrerInstructionMembership(instruction); err != nil {
			return errors.Join(core.ErrGoToolchainOutput, err)
		}
	} else if !v.ownsStorageValue(receiver) {
		return core.ErrGoToolchainOutput
	}
	if global, native := receiver.(*ssa.Global); native && v.Program.Package(global.Pkg.Pkg) != global.Pkg {
		return core.ErrGoToolchainOutput
	}
	return nil
}

var _ internalFlow = SSAMethodReceiverRequest{}
var _ internalFlow = SSAMethodReceiverObservation{}
