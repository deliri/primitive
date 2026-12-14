package gotoolchain

import (
	"context"
	"errors"
	"go/token"
	"go/types"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
	"golang.org/x/tools/go/ssa"
)

// SSAArgumentOperandRequest borrows operands from one native frame. Path is
// the field portion of Go's Selection.Index, excluding its final method slot.
// An empty path compares the argument itself, including explicit native
// representations and capture-cell reads. No runtime alias claim is made.
type SSAArgumentOperandRequest struct {
	Function *ssa.Function
	Value    ssa.Value
	Argument ssa.Value
	Path     []int
}

func (r SSAArgumentOperandRequest) Validate() error {
	if r.Function == nil || !nativeReceiverValuePresent(r.Value) || !nativeReceiverValuePresent(r.Argument) {
		return core.ErrGoToolchainContract
	}
	for _, index := range r.Path {
		if index < 0 {
			return core.ErrGoToolchainContract
		}
	}
	return nil
}
func (SSAArgumentOperandRequest) goToolchainInternalFlow() {}

// ArgumentOperand observes the same native operand relation used by
// ArgumentCall and ReceiverParameter. Later stores do not replace an already
// loaded value; a prior possible replacement supplies no identity proof.
// Input population is never retained or copied.
func (v SSAUnitView) ArgumentOperand(ctx context.Context, r SSAArgumentOperandRequest) (out SSARelationObservation, err error) {
	defer func() {
		err = errors.Join(err, temporal.Wait(temporal.WaitRequest{Context: ctx}))
		if err != nil {
			out = SSARelationObservation{}
		}
	}()
	proceed, err := v.admitArgumentOperand(ctx, r)
	if err != nil || !proceed {
		return out, err
	}
	reachable, err := v.authenticateArgumentRepresentations(ctx, r.Value)
	if err != nil || !reachable {
		return out, err
	}
	out.Proven, err = argumentCallReceiver(r.Value, r.Argument, r.Path)
	return out, err
}

func (v SSAUnitView) admitArgumentOperand(ctx context.Context, r SSAArgumentOperandRequest) (bool, error) {
	if err := v.validateArgumentFrame(ctx, r); err != nil {
		return false, err
	}
	// A native function declaration is a legal operand, but cannot identify a
	// parameter or capture. Authenticate the compiler object before declining.
	if function, native := r.Value.(*ssa.Function); native {
		if function == nil || function.Pkg != v.Package || !v.argumentBindingFunctionOwned(function) {
			return false, core.ErrGoToolchainContract
		}
		return false, nil
	}
	if !v.ownsStorageValue(r.Value) || r.Value.Parent() != nil && r.Value.Parent() != r.Function {
		return false, core.ErrGoToolchainContract
	}
	return true, nil
}

func (v SSAUnitView) validateArgumentFrame(ctx context.Context, r SSAArgumentOperandRequest) error {
	if err := errors.Join(temporal.Wait(temporal.WaitRequest{Context: ctx}), v.Validate(), r.Validate()); err != nil {
		return err
	}
	if r.Function.Prog != v.Program || r.Function.Pkg != v.Package ||
		!v.ownsStorageValue(r.Argument) || r.Argument.Parent() != r.Function {
		return core.ErrGoToolchainContract
	}
	return nil
}

// Authenticate each borrowed representation before the shared matcher reads
// it. Native instruction ordering also refuses forged operand cycles.
func (v SSAUnitView) authenticateArgumentRepresentations(ctx context.Context, value ssa.Value) (bool, error) {
	for {
		if err := v.authenticateArgumentCell(ctx, value); err != nil {
			return false, err
		}
		instruction, native := value.(ssa.Instruction)
		if !native {
			return true, nil
		}
		untaken, err := argumentCallUntakenBlock(instruction.Block())
		if err != nil || untaken {
			return false, err
		}
		operand, follow, err := unwrapArgumentOperand(value)
		if err != nil || !follow {
			return err == nil, err
		}
		if operand == nil {
			return false, core.ErrGoToolchainOutput
		}
		if err := v.fieldReadOperandBefore(ctx, operand, instruction); err != nil {
			return false, err
		}
		value = operand
	}
}

func (v SSAUnitView) authenticateArgumentCell(ctx context.Context, value ssa.Value) error {
	if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
		return err
	}
	switch value.(type) {
	case *ssa.Alloc, *ssa.FreeVar:
		return v.argumentOperandCellCustody(ctx, value)
	default:
		return nil
	}
}

func unwrapArgumentOperand(value ssa.Value) (ssa.Value, bool, error) {
	switch operation := value.(type) {
	case *ssa.MakeInterface:
		return operation.X, true, nil
	case *ssa.ChangeInterface:
		return operation.X, true, nil
	case *ssa.ChangeType:
		return operation.X, true, nil
	case *ssa.UnOp:
		return operation.X, operation.Op == token.MUL, nil
	case *ssa.FieldAddr:
		return operation.X, true, authenticateArgumentFieldAddress(operation)
	case *ssa.Field:
		return operation.X, true, authenticateArgumentField(operation)
	default:
		return nil, false, nil
	}
}

func authenticateArgumentFieldAddress(operation *ssa.FieldAddr) error {
	if !nativeReceiverValuePresent(operation.X) {
		return core.ErrGoToolchainOutput
	}
	member := nativeSSAField(operation.X.Type(), operation.Field, true)
	pointer, ok := types.Unalias(operation.Type()).Underlying().(*types.Pointer)
	if member == nil || !ok || !types.Identical(pointer.Elem(), member.Type()) {
		return core.ErrGoToolchainOutput
	}
	return nil
}

func authenticateArgumentField(operation *ssa.Field) error {
	if !nativeReceiverValuePresent(operation.X) {
		return core.ErrGoToolchainOutput
	}
	member := nativeSSAField(operation.X.Type(), operation.Field, false)
	if member == nil || !types.Identical(operation.Type(), member.Type()) {
		return core.ErrGoToolchainOutput
	}
	return nil
}

// The shared matcher observes stores through Go's use list. Authenticate the
// same borrowed stores before allowing that list to lend identity.
func (v SSAUnitView) argumentOperandCellCustody(ctx context.Context, cell ssa.Value) error {
	if references := cell.Referrers(); references != nil {
		for _, reference := range *references {
			if err := temporal.Wait(temporal.WaitRequest{Context: ctx}); err != nil {
				return err
			}
			if err := v.referrerInstructionMembership(reference); err != nil {
				return errors.Join(core.ErrGoToolchainOutput, err)
			}
			if reference.Parent() != cell.Parent() {
				return core.ErrGoToolchainOutput
			}
			if store, ok := reference.(*ssa.Store); ok {
				if err := v.validateCellStore(ctx, cell, store); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (v SSAUnitView) validateCellStore(ctx context.Context, cell ssa.Value, store *ssa.Store) error {
	if store.Addr != cell && store.Val != cell {
		return core.ErrGoToolchainOutput
	}
	if err := v.fieldReadOperandBefore(ctx, store.Addr, store); err != nil {
		return err
	}
	return v.functionArgumentBefore(ctx, store.Val, store)
}

var _ internalFlow = SSAArgumentOperandRequest{}
