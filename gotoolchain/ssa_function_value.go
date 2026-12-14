package gotoolchain

import (
	"context"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
	"go/token"
	"go/types"
	"golang.org/x/tools/go/ssa"
)

// SSAFunctionValueObservation borrows a source-backed target in this unit.
// Zero means that no such target is available: no argument, opaque/merged
// value, nil function, imported body or synthetic wrapper. It does not assert
// when or whether a caller executes the target.
type SSAFunctionValueObservation struct {
	Function *ssa.Function
	Value    ssa.Value
}

func (o SSAFunctionValueObservation) Validate() error {
	if o.Function == nil && o.Value == nil {
		return nil
	}
	if !sourceFunctionPresent(o.Function) || !nativeReceiverValuePresent(o.Value) {
		return core.ErrGoToolchainOutput
	}
	if _, function := types.Unalias(o.Value.Type()).Underlying().(*types.Signature); !function || !types.ConvertibleTo(o.Function.Type(), o.Value.Type()) {
		return core.ErrGoToolchainOutput
	}
	return nil
}

func sourceFunctionPresent(fn *ssa.Function) bool {
	return fn != nil && fn.Prog != nil && fn.Pkg != nil && fn.Signature != nil && fn.Syntax() != nil && len(fn.Blocks) > 0
}

func (SSAFunctionValueObservation) goToolchainInternalFlow() {}

// sourceFunctionValue follows native representation edges without retaining a graph.
func (v SSAUnitView) sourceFunctionValue(ctx context.Context, original ssa.Value, before ssa.Instruction, invocation *SSAArgumentInvocationFrame) (SSAFunctionValueObservation, *ssa.MakeClosure, error) {
	var empty SSAFunctionValueObservation
	if err := v.functionArgumentBefore(ctx, original, before); err != nil {
		return empty, nil, err
	}
	value := original
	for value != nil {
		if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
			return empty, nil, err
		}
		var err error
		switch operand := value.(type) {
		case *ssa.Parameter:
			if invocation == nil || !invocation.hasArgumentCaller() {
				return empty, nil, nil
			}
			value, err = v.callerArgument(ctx, invocation, SSAArgumentBindingObservation{Function: before.Parent(), Local: operand})
			before, original, invocation = invocation.call, value, invocation.caller
		case *ssa.UnOp:
			value, err = v.storedFunction(ctx, operand)
			before = operand
		case *ssa.ChangeType:
			err = v.validateFunctionChange(ctx, operand)
			before, value = operand, operand.X
		default:
			return v.observeFunctionSource(ctx, original, value, before)
		}
		if err != nil {
			return empty, nil, err
		}
	}
	return empty, nil, nil
}

func (f *SSAArgumentInvocationFrame) hasArgumentCaller() bool {
	return f.kind == SSAInvocationKindArgument && f.caller != nil
}

func (v SSAUnitView) callerArgument(ctx context.Context, f *SSAArgumentInvocationFrame, parameter SSAArgumentBindingObservation) (ssa.Value, error) {
	if f.owner != v.Program || parameter.Local.Parent() != f.binding.Function || parameter.Function != f.binding.Function || f.call == nil || f.call.Parent() != f.caller.binding.Function {
		return nil, core.ErrGoToolchainContract
	}
	if err := v.referrerInstructionMembership(f.call); err != nil {
		return nil, err
	}
	parent, _, err := v.sourceFunctionValue(ctx, f.call.Common().Value, f.call, f.caller)
	if err != nil {
		return nil, err
	}
	if parent.Function == nil || parent.Function != f.binding.Function {
		return nil, core.ErrGoToolchainOutput
	}
	return v.selectCallerArgument(ctx, f.call, parameter)
}

func (v SSAUnitView) selectCallerArgument(ctx context.Context, call *ssa.Call, parameter SSAArgumentBindingObservation) (ssa.Value, error) {
	args := call.Common().Args
	if len(args) != len(parameter.Function.Params) {
		return nil, core.ErrGoToolchainOutput
	}
	signature, signatureErr := nativeArgumentCallSignature(call.Common())
	if signatureErr != nil {
		return nil, signatureErr
	}
	if err := v.sourceCallArguments(ctx, call, signature); err != nil {
		return nil, err
	}
	for i, param := range parameter.Function.Params {
		if param == parameter.Local {
			if err := v.functionArgumentBefore(ctx, args[i], call); err != nil {
				return nil, err
			}
			return args[i], nil
		}
	}
	return nil, core.ErrGoToolchainOutput
}

func (v SSAUnitView) storedFunction(ctx context.Context, operand *ssa.UnOp) (ssa.Value, error) {
	if operand.Op != token.MUL {
		return nil, nil
	}
	if _, function := operand.Type().Underlying().(*types.Signature); !function {
		return nil, nil
	}
	stored, err := v.storedValue(ctx, operand)
	if stored == operand {
		return nil, err
	}
	return stored, err
}

func (v SSAUnitView) validateFunctionChange(ctx context.Context, operand *ssa.ChangeType) error {
	if err := v.functionArgumentBefore(ctx, operand.X, operand); err != nil {
		return err
	}
	if !types.ConvertibleTo(operand.X.Type(), operand.Type()) {
		return core.ErrGoToolchainOutput
	}
	return nil
}

func (v SSAUnitView) observeFunctionSource(ctx context.Context, original, value ssa.Value, before ssa.Instruction) (SSAFunctionValueObservation, *ssa.MakeClosure, error) {
	var empty SSAFunctionValueObservation
	closure, bound := value.(*ssa.MakeClosure)
	if bound {
		target, err := v.sourceClosure(ctx, closure)
		if err != nil || target == nil {
			return empty, nil, err
		}
		if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
			return empty, nil, err
		}
		before, value = closure, target
	}
	fn, ok := value.(*ssa.Function)
	if !ok {
		return empty, nil, nil
	}
	if err := v.functionArgumentBefore(ctx, fn, before); err != nil {
		return empty, nil, err
	}
	if fn.Pkg != v.Package || fn.Syntax() == nil || len(fn.Blocks) == 0 {
		return empty, nil, nil
	}
	out := SSAFunctionValueObservation{Function: fn, Value: original}
	return out, closure, out.Validate()
}

func (v SSAUnitView) sourceClosure(ctx context.Context, closure *ssa.MakeClosure) (*ssa.Function, error) {
	target, native := closure.Fn.(*ssa.Function)
	if !native || target == nil || target.Signature == nil || target.Prog != v.Program {
		return nil, core.ErrGoToolchainOutput
	}
	if target.Syntax() == nil {
		return nil, nil
	}
	if target.Parent() != closure.Parent() || !v.argumentBindingFunctionOwned(target) {
		return nil, core.ErrGoToolchainOutput
	}
	return target, v.validateCaptures(ctx, closure, target)
}

func (v SSAUnitView) functionArgumentBefore(ctx context.Context, value ssa.Value, before ssa.Instruction) error {
	if function, native := value.(*ssa.Function); native {
		if function == nil || function.Signature == nil || function.Prog != v.Program || function.Syntax() != nil && !v.argumentBindingFunctionOwned(function) {
			return core.ErrGoToolchainOutput
		}
		return temporal.Wait(temporal.WaitRequest{Context: ctx})
	}
	return v.fieldReadOperandBefore(ctx, value, before)
}

func (v SSAUnitView) sourceCallArguments(ctx context.Context, call ssa.CallInstruction, signature *types.Signature) error {
	common := call.Common()
	count := signature.Params().Len()
	if signature.Recv() != nil && !common.IsInvoke() {
		count++
	}
	if len(common.Args) != count {
		return core.ErrGoToolchainOutput
	}
	for index, argument := range common.Args {
		if err := v.functionArgumentBefore(ctx, argument, call); err != nil {
			return err
		}
		var parameter *types.Var
		if signature.Recv() != nil && !common.IsInvoke() {
			if index == 0 {
				parameter = signature.Recv()
			} else {
				parameter = signature.Params().At(index - 1)
			}
		} else {
			parameter = signature.Params().At(index)
		}
		if !types.AssignableTo(argument.Type(), parameter.Type()) {
			return core.ErrGoToolchainOutput
		}
	}
	return nil
}

var _ internalFlow = SSAFunctionValueObservation{}
