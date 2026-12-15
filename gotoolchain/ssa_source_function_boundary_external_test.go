package gotoolchain_test

import (
	"context"
	"errors"
	"go/ast"
	"go/types"
	"runtime"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/gotoolchain"
)

func TestSSASourceFunctionRefusesUnownedInputAndBrokenNativeOutput(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		want        error
		name        string
		damage      uint8
		nativePanic bool
	}{
		{name: "unknown selection", damage: 0, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "invalid selection", damage: 1, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "missing declaration", damage: 2, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "initializer with declaration", damage: 3, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "missing declaration name", damage: 4, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "copied declaration", damage: 5, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "copied declaration and identifier", damage: 6, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "foreign source declaration", damage: 7, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "missing view", damage: 8, want: core.ErrGoToolchainContract, nativePanic: false},
		{name: "missing native binding", damage: 9, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "typed nil native function", damage: 10, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "wrong native object kind", damage: 11, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "counterfeit function identity", damage: 12, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "foreign native object", damage: 13, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "different actual declaration object", damage: 14, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "missing source file", damage: 15, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "missing declaration population", damage: 16, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "native declaration search panic", damage: 17, want: core.ErrGoToolchainOutput, nativePanic: true},
		{name: "copied synthetic initializer", damage: 18, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "named function substituted for initializer", damage: 19, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "initializer block ordinal contradiction", damage: 20, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "nil initializer block", damage: 21, want: core.ErrGoToolchainOutput, nativePanic: false},
		{name: "nil context", damage: 22, want: core.ErrNilContext, nativePanic: false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			a := nativeSymbolSourceAnalysis(t, t.TempDir(), `package sample;var State int;func Entry(){};func Other(){}`)
			foreign := nativeSymbolSourceAnalysis(t, t.TempDir(), `package sample;func Entry(){}`)
			err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
				decl := v.Source.Syntax[0].Decls[1].(*ast.FuncDecl)
				original := v.Source.TypesInfo.Defs[decl.Name].(*types.Func)
				request := gotoolchain.SSASourceFunctionRequest{Kind: gotoolchain.SSASourceFunctionDeclaration, Declaration: decl}
				view := v
				switch row.damage {
				case 0:
					request.Kind = gotoolchain.SSASourceFunctionUnknown
				case 1:
					request.Kind = gotoolchain.SSASourceFunctionKind(255)
				case 2:
					request.Declaration = nil
				case 3:
					request.Kind = gotoolchain.SSASourceFunctionInitializer
				case 4:
					copy := *decl
					copy.Name = nil
					request.Declaration = &copy
				case 5:
					copy := *decl
					request.Declaration = &copy
				case 6:
					copy := *decl
					name := *decl.Name
					copy.Name = &name
					request.Declaration = &copy
				case 7:
					request.Declaration = foreign.Units[0].Syntax[0].Decls[0].(*ast.FuncDecl)
				case 8:
					view = gotoolchain.SSAUnitView{}
				case 9:
					delete(v.Source.TypesInfo.Defs, decl.Name)
				case 10:
					v.Source.TypesInfo.Defs[decl.Name] = (*types.Func)(nil)
				case 11:
					v.Source.TypesInfo.Defs[decl.Name] = v.Source.Types.Scope().Lookup("State")
				case 12:
					v.Source.TypesInfo.Defs[decl.Name] = types.NewFunc(original.Pos(), original.Pkg(), original.Name(), original.Signature())
				case 13:
					v.Source.TypesInfo.Defs[decl.Name] = foreign.Units[0].Types.Scope().Lookup("Entry")
				case 14:
					v.Source.TypesInfo.Defs[decl.Name] = v.Source.Types.Scope().Lookup("Other")
				case 15:
					v.Source.Syntax[0] = nil
				case 16:
					v.Source.Syntax[0].Decls = nil
				case 17:
					v.Source.Syntax[0].Decls[1] = nil
				case 18:
					request = gotoolchain.SSASourceFunctionRequest{Kind: gotoolchain.SSASourceFunctionInitializer}
					copy := *v.Package.Func("init")
					v.Package.Members["init"] = &copy
				case 19:
					request = gotoolchain.SSASourceFunctionRequest{Kind: gotoolchain.SSASourceFunctionInitializer}
					v.Package.Members["init"] = v.Package.Func("Other")
				case 20:
					request = gotoolchain.SSASourceFunctionRequest{Kind: gotoolchain.SSASourceFunctionInitializer}
					v.Package.Func("init").Blocks[0].Index += 100
				case 21:
					request = gotoolchain.SSASourceFunctionRequest{Kind: gotoolchain.SSASourceFunctionInitializer}
					v.Package.Func("init").Blocks[0] = nil
				case 22:
					ctx = nil
				}
				got, queryErr := view.SourceFunction(ctx, request)
				if got != (gotoolchain.SSASourceFunctionObservation{}) || !errors.Is(queryErr, row.want) {
					t.Fatalf("source custody %s loan=%+v,%v, want zero and %v", row.name, got, queryErr, row.want)
				}
				if row.nativePanic {
					if _, ok := errors.AsType[runtime.Error](queryErr); !ok {
						t.Fatalf("native declaration panic lost its runtime cause: %v", queryErr)
					}
				}
				return nil
			}})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
