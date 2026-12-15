package gotoolchain_test

import (
	"context"
	"errors"
	"go/types"
	"testing"
	"time"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/gotoolchain"
	"golang.org/x/tools/go/ssa"
)

func TestSSATupleElementSchemaLayerTriad(t *testing.T) {
	t.Parallel()
	a := nativeSymbolSourceAnalysis(t, t.TempDir(), nativeTupleSource)
	err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
		var element *ssa.Extract
		for _, instruction := range v.Package.Func("Entry").Blocks[0].Instrs {
			if current, ok := instruction.(*ssa.Extract); ok {
				element = current
			}
		}
		if element == nil {
			t.Fatalf("schema source got=%v, want actual native extraction", element)
		}
		for _, row := range []struct {
			wantErr error
			in      gotoolchain.SSATupleElementObservation
			name    string
		}{
			{name: "first result", in: gotoolchain.SSATupleElementObservation{Tuple: element.Tuple, Index: 0}, wantErr: nil},
			{name: "last result", in: gotoolchain.SSATupleElementObservation{Tuple: element.Tuple, Index: 1}, wantErr: nil},
			{name: "empty projection", in: gotoolchain.SSATupleElementObservation{}, wantErr: nil},
			{name: "negative ordinal", in: gotoolchain.SSATupleElementObservation{Tuple: element.Tuple, Index: -1}, wantErr: core.ErrGoToolchainOutput},
			{name: "ordinal at width", in: gotoolchain.SSATupleElementObservation{Tuple: element.Tuple, Index: 2}, wantErr: core.ErrGoToolchainOutput},
			{name: "ordinal above width", in: gotoolchain.SSATupleElementObservation{Tuple: element.Tuple, Index: 3}, wantErr: core.ErrGoToolchainOutput},
			{name: "ordinal without tuple", in: gotoolchain.SSATupleElementObservation{Index: 1}, wantErr: core.ErrGoToolchainOutput},
			{name: "typed nil tuple", in: gotoolchain.SSATupleElementObservation{Tuple: (*ssa.Call)(nil)}, wantErr: core.ErrGoToolchainOutput},
			{name: "scalar interface tuple", in: gotoolchain.SSATupleElementObservation{Tuple: foreignConditionalScalar{}}, wantErr: core.ErrGoToolchainOutput},
			{name: "nontuple type", in: gotoolchain.SSATupleElementObservation{Tuple: ssa.NewConst(nil, types.Typ[types.Bool])}, wantErr: core.ErrGoToolchainOutput},
		} {
			queryErr := row.in.Validate()
			if row.wantErr == nil && queryErr != nil || row.wantErr != nil && !errors.Is(queryErr, row.wantErr) {
				t.Fatalf("%s schema got=%+v,%v, want %v", row.name, row.in, queryErr, row.wantErr)
			}
		}
		for _, row := range []struct {
			wantErr error
			in      gotoolchain.SSATupleElementRequest
			name    string
		}{
			{name: "actual extraction", in: gotoolchain.SSATupleElementRequest{Element: element}, wantErr: nil},
			{name: "absent extraction", in: gotoolchain.SSATupleElementRequest{}, wantErr: core.ErrGoToolchainContract},
			{name: "empty instruction", in: gotoolchain.SSATupleElementRequest{Element: &ssa.Extract{}}, wantErr: core.ErrGoToolchainContract},
		} {
			queryErr := row.in.Validate()
			if row.wantErr == nil && queryErr != nil || row.wantErr != nil && !errors.Is(queryErr, row.wantErr) {
				t.Fatalf("%s request got=%+v,%v, want %v", row.name, row.in, queryErr, row.wantErr)
			}
		}
		return nil
	}})
	if err != nil {
		t.Fatalf("WithSSAUnit got=%v, want nil", err)
	}
}

func TestSSATupleElementPreservesAbsentAndExpiredContexts(t *testing.T) {
	t.Parallel()
	a := nativeSymbolSourceAnalysis(t, t.TempDir(), nativeTupleSource)
	err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
		var element *ssa.Extract
		for _, instruction := range v.Package.Func("Entry").Blocks[0].Instrs {
			if current, ok := instruction.(*ssa.Extract); ok {
				element = current
			}
		}
		if element == nil {
			t.Fatalf("context fixture got=%v, want actual extraction", element)
		}
		deadline, stop := context.WithDeadlineCause(ctx, time.Time{}, errors.ErrUnsupported)
		defer stop()
		for _, row := range []struct {
			ctx        context.Context
			wantErr    error
			errorCause error
			name       string
		}{
			{name: "absent", ctx: nil, wantErr: core.ErrNilContext, errorCause: nil},
			{name: "expired", ctx: deadline, wantErr: context.DeadlineExceeded, errorCause: errors.ErrUnsupported},
		} {
			got, queryErr := v.TupleElement(row.ctx, gotoolchain.SSATupleElementRequest{Element: element})
			if got != (gotoolchain.SSATupleElementObservation{}) || !errors.Is(queryErr, row.wantErr) || row.errorCause != nil && !errors.Is(queryErr, row.errorCause) {
				t.Fatalf("%s context got=%+v,%v, want zero,%v with cause %v", row.name, got, queryErr, row.wantErr, row.errorCause)
			}
		}
		return nil
	}})
	if err != nil {
		t.Fatalf("WithSSAUnit got=%v, want nil", err)
	}
}
