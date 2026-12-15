package gotoolchain_test

import (
	"errors"
	"go/constant"
	"go/types"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/gotoolchain"
	"golang.org/x/tools/go/ssa"
)

// Observation Validate checks shape. Native custody belongs to the producing
// query, so these use a genuine Go constant rather than claiming source identity.
func TestSSAScalarObservationRejectsPartialAndTypedNilLoans(t *testing.T) {
	t.Parallel()
	value := ssa.NewConst(constant.MakeInt64(1), types.Typ[types.Int])
	for _, row := range []struct {
		left  ssa.Value
		right ssa.Value
		want  error
		name  string
	}{
		{name: "absent pair", left: nil, right: nil, want: nil}, {name: "complete native pair", left: value, right: value, want: nil},
		{name: "left only", left: value, right: nil, want: core.ErrGoToolchainOutput}, {name: "right only", left: nil, right: value, want: core.ErrGoToolchainOutput},
		{name: "typed nil left", left: (*ssa.Parameter)(nil), right: value, want: core.ErrGoToolchainOutput},
		{name: "typed nil right", left: value, right: (*ssa.Parameter)(nil), want: core.ErrGoToolchainOutput},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			got := (gotoolchain.SSABinaryOperandsObservation{Left: row.left, Right: row.right}).Validate()
			if !errors.Is(got, row.want) {
				t.Fatalf("binary observation Validate got=%v, want %v", got, row.want)
			}
		})
	}
	for _, row := range []struct {
		operand ssa.Value
		want    error
		name    string
	}{
		{name: "absent conversion input", operand: nil, want: nil}, {name: "native conversion input", operand: value, want: nil}, {name: "typed nil conversion input", operand: (*ssa.Parameter)(nil), want: core.ErrGoToolchainOutput},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			got := (gotoolchain.SSAConversionOperandObservation{Operand: row.operand}).Validate()
			if !errors.Is(got, row.want) {
				t.Fatalf("conversion observation Validate got=%v, want %v", got, row.want)
			}
		})
	}
}
