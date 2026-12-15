package gotoolchain_test

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/deliri/primitive/v2026/capabilities"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/gotoolchain"
	"golang.org/x/tools/go/ssa"
)

const nativeArgumentOperandPrelude = `package sample
type Runner struct{};type Owner struct{*Runner; Other *Runner};type Named *Runner
type Invoker interface{Invoke()};func(*Runner)Invoke(){}
func sink(any){};func opaque(**Runner){};var flag bool;var saved **Runner
`

func TestSSAArgumentOperandUsesPrimitiveCatalogOwner(t *testing.T) {
	t.Parallel()
	owner, err := capabilities.Resolve(capabilities.ForPackage(capabilities.ScopeProduction, core.PackageGoToolchain))
	if err != nil {
		t.Fatalf("operand owner got=%+v,%v, want compiler capability,nil", owner, err)
	}
	path, err := owner.Capability.ImportPath()
	if err != nil || reflect.TypeFor[gotoolchain.SSAArgumentOperandRequest]().PkgPath() != path {
		t.Fatalf("operand owner got=%s,%v, want %s,nil", reflect.TypeFor[gotoolchain.SSAArgumentOperandRequest]().PkgPath(), err, path)
	}
}

func TestSSAArgumentOperandPreservesNativeRepresentations(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name       string
		parameters string
		body       string
		path       []int
		capture    bool
		want       bool
	}{
		{name: "direct parameter", parameters: "r,other *Runner", body: `sink(r)`, capture: false, path: nil, want: true},
		{name: "copied parameter", parameters: "r,other *Runner", body: `copy:=r;sink(copy)`, capture: false, path: nil, want: true},
		{name: "named representation", parameters: "r,other *Runner", body: `sink(Named(r))`, capture: false, path: nil, want: true},
		{name: "interface representation", parameters: "r,other *Runner", body: `var i Invoker=r;sink(i)`, capture: false, path: nil, want: true},
		{name: "read only cell", parameters: "r,other *Runner", body: `_=func(){_=r};sink(r)`, capture: false, path: nil, want: true},
		{name: "closure read", parameters: "r,other *Runner", body: `func(){sink(r)}()`, capture: true, path: nil, want: true},
		{name: "read before replacement", parameters: "r,other *Runner", body: `func(){sink(r);r=other}()`, capture: true, path: nil, want: true},
		{name: "read before conditional replacement", parameters: "r,other *Runner", body: `func(){sink(r);if flag{r=other}}()`, capture: true, path: nil, want: true},
		{name: "untaken prior replacement", parameters: "r,other *Runner", body: `func(){if false{r=other};sink(r)}()`, capture: true, path: nil, want: true},
		{name: "promoted pointer field", parameters: "r,other *Owner", body: `sink(r.Runner)`, capture: false, path: []int{0}, want: true},
		{name: "foreign parameter", parameters: "r,other *Runner", body: `sink(other)`, capture: false, path: nil, want: false},
		{name: "replaced parameter", parameters: "r,other *Runner", body: `r=other;sink(r)`, capture: false, path: nil, want: false},
		{name: "new allocation", parameters: "r,other *Runner", body: `sink(new(Runner))`, capture: false, path: nil, want: false},
		{name: "nil pointer", parameters: "r,other *Runner", body: `sink((*Runner)(nil))`, capture: false, path: nil, want: false},
		{name: "numeric constant", parameters: "r,other *Runner", body: `sink(17)`, capture: false, path: nil, want: false},
		{name: "stored cell escape", parameters: "r,other *Runner", body: `saved=&r;sink(r)`, capture: false, path: nil, want: false},
		{name: "opaque cell escape", parameters: "r,other *Runner", body: `opaque(&r);sink(r)`, capture: false, path: nil, want: false},
		{name: "stored captured cell escape", parameters: "r,other *Runner", body: `func(){saved=&r;sink(r)}()`, capture: true, path: nil, want: false},
		{name: "opaque captured cell escape", parameters: "r,other *Runner", body: `func(){opaque(&r);sink(r)}()`, capture: true, path: nil, want: false},
		{name: "replacement before read", parameters: "r,other *Runner", body: `func(){r=other;sink(r)}()`, capture: true, path: nil, want: false},
		{name: "conditional replacement before read", parameters: "r,other *Runner", body: `func(){if flag{r=other};sink(r)}()`, capture: true, path: nil, want: false},
		{name: "neighboring field", parameters: "r,other *Owner", body: `sink(r.Other)`, capture: false, path: []int{0}, want: false},
		{name: "foreign promoted field", parameters: "r,other *Owner", body: `sink(other.Runner)`, capture: false, path: []int{0}, want: false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			a := nativeSymbolSourceAnalysis(t, t.TempDir(), nativeArgumentOperandPrelude+`func Entry(`+row.parameters+`){`+row.body+`}`)
			err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
				fn := v.Package.Func("Entry")
				var argument ssa.Value = fn.Params[0]
				if row.capture {
					if len(fn.AnonFuncs) != 1 || len(fn.AnonFuncs[0].FreeVars) == 0 {
						t.Fatalf("capture fixture got=%v, want one native captured frame", fn)
					}
					fn = fn.AnonFuncs[0]
					argument = fn.FreeVars[0]
				}
				call := nativeArgumentOperandSink(t, fn)
				value := call.Common().Args[0]
				// sink(any) adds boxing outside a promoted field. The relation's native
				// selection path starts at the selected receiver, before that boxing.
				if len(row.path) > 0 {
					if box, ok := value.(*ssa.MakeInterface); ok {
						value = box.X
					}
				}
				got, err := v.ArgumentOperand(ctx, gotoolchain.SSAArgumentOperandRequest{Function: fn, Value: value, Argument: argument, Path: row.path})
				if err != nil || got.Proven != row.want {
					t.Fatalf("native operand got=%+v,%v, want proven=%t,nil", got, err, row.want)
				}
				return nil
			}})
			if err != nil {
				t.Fatalf("WithSSAUnit got=%v, want nil", err)
			}
		})
	}
}

func nativeArgumentOperandSink(t testing.TB, fn *ssa.Function) *ssa.Call {
	t.Helper()
	for _, b := range fn.Blocks {
		for _, instruction := range b.Instrs {
			if call, ok := instruction.(*ssa.Call); ok {
				target := call.Common().StaticCallee()
				if target != nil && target.Name() == "sink" {
					return call
				}
			}
		}
	}
	t.Fatalf("operand fixture got no sink in %v, want native argument call", fn)
	return nil
}

func TestSSAArgumentOperandLayerTriad(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name string
		mode uint8
	}{{"native argument identity", 0}, {"detached native parameter", 1}, {"different native argument", 2}} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			a := nativeSymbolSourceAnalysis(t, t.TempDir(), nativeArgumentOperandPrelude+`func Entry(r,other *Runner){sink(r)}`)
			err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
				fn := v.Package.Func("Entry")
				r := gotoolchain.SSAArgumentOperandRequest{Function: fn, Value: fn.Params[0], Argument: fn.Params[0]}
				if row.mode == 1 {
					copy := *fn.Params[0]
					r.Argument = &copy
				}
				if row.mode == 2 {
					r.Value = fn.Params[1]
				}
				got, err := v.ArgumentOperand(ctx, r)
				if row.mode == 1 {
					if got != (gotoolchain.SSARelationObservation{}) || !errors.Is(err, core.ErrGoToolchainContract) || errors.Is(err, core.ErrGoToolchainOutput) {
						t.Fatalf("operand refusal got=%+v,%v, want zero,contract", got, err)
					}
				} else if err != nil || got.Proven != (row.mode == 0) {
					t.Fatalf("operand triad got=%+v,%v, want proven=%t,nil", got, err, row.mode == 0)
				}
				return nil
			}})
			if err != nil {
				t.Fatalf("WithSSAUnit got=%v, want nil", err)
			}
		})
	}
}

func TestSSAArgumentOperandRefusesBrokenCustody(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		want error
		name string
		mode uint8
	}{
		{name: "missing function", mode: 0, want: core.ErrGoToolchainContract}, {name: "missing value", mode: 1, want: core.ErrGoToolchainContract}, {name: "missing argument", mode: 2, want: core.ErrGoToolchainContract},
		{name: "typed nil value", mode: 3, want: core.ErrGoToolchainContract}, {name: "typed nil argument", mode: 4, want: core.ErrGoToolchainContract}, {name: "foreign function", mode: 5, want: core.ErrGoToolchainContract},
		{name: "cloned value", mode: 6, want: core.ErrGoToolchainContract}, {name: "cloned argument", mode: 7, want: core.ErrGoToolchainContract}, {name: "missing loan", mode: 8, want: core.ErrGoToolchainContract},
		{name: "negative path", mode: 9, want: core.ErrGoToolchainContract}, {name: "native cancellation cause", mode: 10, want: io.ErrClosedPipe},
		{name: "missing boxed operand", mode: 11, want: core.ErrGoToolchainOutput}, {name: "typed nil boxed operand", mode: 12, want: core.ErrGoToolchainOutput}, {name: "foreign boxed operand", mode: 13, want: core.ErrGoToolchainOutput},
		{name: "cloned boxed operand", mode: 14, want: core.ErrGoToolchainOutput}, {name: "self boxed cycle", mode: 15, want: core.ErrGoToolchainOutput},
		{name: "foreign selected argument", mode: 16, want: core.ErrGoToolchainContract}, {name: "foreign selected value", mode: 17, want: core.ErrGoToolchainContract},
		{name: "detached boxed instruction", mode: 18, want: core.ErrGoToolchainContract}, {name: "cloned function", mode: 19, want: core.ErrGoToolchainContract},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			a := nativeSymbolSourceAnalysis(t, t.TempDir(), nativeArgumentOperandPrelude+`func Entry(r,other *Runner){sink(r)};func Other(r *Runner){sink(r)}`)
			err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
				fn := v.Package.Func("Entry")
				other := v.Package.Func("Other")
				box := nativeArgumentOperandSink(t, fn).Common().Args[0].(*ssa.MakeInterface)
				r := gotoolchain.SSAArgumentOperandRequest{Function: fn, Value: box, Argument: fn.Params[0]}
				switch row.mode {
				case 0:
					r.Function = nil
				case 1:
					r.Value = nil
				case 2:
					r.Argument = nil
				case 3:
					r.Value = (*ssa.Parameter)(nil)
				case 4:
					r.Argument = (*ssa.Parameter)(nil)
				case 5:
					r.Function = other
				case 6:
					copy := *fn.Params[0]
					r.Value = &copy
				case 7:
					copy := *fn.Params[0]
					r.Argument = &copy
				case 8:
					v = gotoolchain.SSAUnitView{}
				case 9:
					r.Path = []int{-1}
				case 10:
					cancelled, cancel := context.WithCancelCause(ctx)
					cancel(io.ErrClosedPipe)
					ctx = cancelled
				case 11:
					box.X = nil
				case 12:
					box.X = (*ssa.Parameter)(nil)
				case 13:
					box.X = other.Params[0]
				case 14:
					copy := *fn.Params[0]
					box.X = &copy
				case 15:
					box.X = box
				case 16:
					r.Argument = other.Params[0]
				case 17:
					r.Value = other.Params[0]
				case 18:
					copy := *box
					r.Value = &copy
				case 19:
					copy := *fn
					r.Function = &copy
				default:
					t.Fatalf("custody mode got=%d, want declared damage", row.mode)
				}
				got, err := v.ArgumentOperand(ctx, r)
				if got != (gotoolchain.SSARelationObservation{}) || !errors.Is(err, row.want) || row.want == core.ErrGoToolchainContract && errors.Is(err, core.ErrGoToolchainOutput) {
					t.Fatalf("operand custody got=%+v,%v, want zero,%v", got, err, row.want)
				}
				return nil
			}})
			if err != nil {
				t.Fatalf("WithSSAUnit got=%v, want nil", err)
			}
		})
	}
}
