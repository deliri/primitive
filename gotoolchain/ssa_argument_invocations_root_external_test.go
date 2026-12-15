package gotoolchain_test

import (
	"context"
	"errors"
	"go/token"
	"go/types"
	"io"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/gotoolchain"
	"golang.org/x/tools/go/ssa"
)

func TestSSAArgumentInvocationRootLayerTriadAndRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		want   error
		mutate func(*gotoolchain.SSAUnitView, *gotoolchain.SSAArgumentInvocationsRequest)
		name   string
	}{
		{name: "missing function", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) { r.Function = nil }, want: core.ErrGoToolchainContract},
		{name: "missing argument", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) { r.Argument = nil }, want: core.ErrGoToolchainContract},
		{name: "typed nil argument", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.Argument = (*ssa.Parameter)(nil)
		}, want: core.ErrGoToolchainContract},
		{name: "copied argument", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			copied := *r.Function.Params[0]
			r.Argument = &copied
		}, want: core.ErrGoToolchainContract},
		{name: "foreign argument", mutate: func(v *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.Argument = v.Package.Func("Foreign").Params[0]
		}, want: core.ErrGoToolchainContract},
		{name: "missing program", mutate: func(v *gotoolchain.SSAUnitView, _ *gotoolchain.SSAArgumentInvocationsRequest) { v.Program = nil }, want: core.ErrGoToolchainContract},
		{name: "missing package", mutate: func(v *gotoolchain.SSAUnitView, _ *gotoolchain.SSAArgumentInvocationsRequest) { v.Package = nil }, want: core.ErrGoToolchainContract},
		{name: "missing source", mutate: func(v *gotoolchain.SSAUnitView, _ *gotoolchain.SSAArgumentInvocationsRequest) { v.Source = nil }, want: core.ErrGoToolchainContract},
		{name: "detached function program", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) { r.Function.Prog = nil }, want: core.ErrGoToolchainContract},
		{name: "detached function package", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) { r.Function.Pkg = nil }, want: core.ErrGoToolchainContract},
		{name: "missing signature", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.Function.Signature = nil
		}, want: core.ErrGoToolchainOutput},
		{name: "missing entry block", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.Function.Blocks[0] = nil
		}, want: core.ErrGoToolchainOutput},
		{name: "wrong entry ordinal", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.Function.Blocks[0].Index = 9
		}, want: core.ErrGoToolchainOutput},
		{name: "foreign entry block", mutate: func(v *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.Function.Blocks[0] = v.Package.Func("Foreign").Blocks[0]
		}, want: core.ErrGoToolchainOutput},
		{name: "slot without callback", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.CallbackParameter = 1
		}, want: core.ErrGoToolchainContract},
		{name: "callback slot outside signature", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			selection, _ := types.LookupSelection(r.Argument.Type(), false, nil, "Run")
			r.CallbackMethod = selection.Obj().(*types.Func)
			r.CallbackParameter = 1
		}, want: core.ErrGoToolchainContract},
		{name: "callback without function argument", mutate: func(v *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.CallbackMethod = v.Package.Func("helper").Object().(*types.Func)
		}, want: core.ErrGoToolchainContract},
		{name: "callback without arguments", mutate: func(v *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			r.CallbackMethod = v.Package.Func("NoArgs").Object().(*types.Func)
		}, want: core.ErrGoToolchainContract},
		{name: "foreign callback object", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSAArgumentInvocationsRequest) {
			selection, _ := types.LookupSelection(r.Argument.Type(), false, nil, "Run")
			native := selection.Obj().(*types.Func)
			r.CallbackMethod = types.NewFunc(token.NoPos, types.NewPackage("foreign", "foreign"), "Run", native.Signature())
		}, want: core.ErrGoToolchainContract},
		{name: "canceled root", mutate: func(_ *gotoolchain.SSAUnitView, _ *gotoolchain.SSAArgumentInvocationsRequest) {}, want: io.ErrClosedPipe},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			a := nativeSymbolSourceAnalysis(t, t.TempDir(), argumentInvocationDeclarations+`func NoArgs(){};func Entry(a,b *Runner){helper(a)}`)
			err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
				fn := v.Package.Func("Entry")
				request := gotoolchain.SSAArgumentInvocationsRequest{Function: fn, Argument: fn.Params[0]}
				root, queryErr := v.ArgumentInvocationRoot(ctx, request)
				if queryErr != nil || root == nil || root.Binding().Function != fn || root.Binding().Local != fn.Params[0] || root.Kind() != gotoolchain.SSAInvocationKindRoot || root.Caller() != nil || root.Call() != nil {
					t.Fatalf("root loan=%v,%v lost exact selected native identity or invented an invocation", root, queryErr)
				}
				row.mutate(&v, &request)
				if row.name == "canceled root" {
					canceled, cancel := context.WithCancelCause(ctx)
					cancel(io.ErrClosedPipe)
					ctx = canceled
				}
				refused, queryErr := v.ArgumentInvocationRoot(ctx, request)
				if refused != nil || !errors.Is(queryErr, row.want) {
					t.Fatalf("root refusal=%v,%v want nil,%v", refused, queryErr, row.want)
				}
				if row.name == "canceled root" && !errors.Is(queryErr, context.Canceled) {
					t.Fatalf("root lost standard cancellation identity: %v", queryErr)
				}
				return nil
			}})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
