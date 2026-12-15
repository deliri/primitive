package gotoolchain_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/gotoolchain"
	"golang.org/x/tools/go/ssa"
)

func TestSSABlockLinksLendNativeRelations(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name     string
		want     []int
		selected int
		kind     gotoolchain.SSABlockLinkKind
	}{
		{name: "branch successors preserve Go edge order", kind: gotoolchain.SSABlockLinkSuccessors, selected: 0, want: []int{1, 2}},
		{name: "left edge reaches shared join", kind: gotoolchain.SSABlockLinkSuccessors, selected: 1, want: []int{3}},
		{name: "right edge reaches shared join", kind: gotoolchain.SSABlockLinkSuccessors, selected: 2, want: []int{3}},
		{name: "return has no successors", kind: gotoolchain.SSABlockLinkSuccessors, selected: 3, want: nil},
		{name: "entry ancestry includes self", kind: gotoolchain.SSABlockLinkDominatorAncestry, selected: 0, want: []int{0}},
		{name: "left ancestry reaches entry", kind: gotoolchain.SSABlockLinkDominatorAncestry, selected: 1, want: []int{1, 0}},
		{name: "right ancestry reaches entry", kind: gotoolchain.SSABlockLinkDominatorAncestry, selected: 2, want: []int{2, 0}},
		{name: "join ancestry excludes conditional arms", kind: gotoolchain.SSABlockLinkDominatorAncestry, selected: 3, want: []int{3, 0}},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			a := nativeSymbolSourceAnalysis(t, t.TempDir(), `package sample;func left(){};func right(){};func join(){};func Entry(flag bool){if flag{left()}else{right()};join()}`)
			err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
				fn := v.Package.Func("Entry")
				entry := fn.Blocks[0]
				if len(entry.Succs) != 2 || len(entry.Succs[0].Succs) != 1 || len(entry.Succs[1].Succs) != 1 || entry.Succs[0].Succs[0] != entry.Succs[1].Succs[0] {
					t.Fatal("native diamond shape absent, want two arms and shared join")
				}
				blocks := []*ssa.BasicBlock{entry, entry.Succs[0], entry.Succs[1], entry.Succs[0].Succs[0]}
				var got []*ssa.BasicBlock
				for block, queryErr := range v.BlockLinks(ctx, gotoolchain.SSABlockLinkRequest{Block: blocks[row.selected], Kind: row.kind}) {
					if queryErr != nil {
						t.Fatalf("native relation error=%v, want nil", queryErr)
					}
					got = append(got, block)
				}
				var want []*ssa.BasicBlock
				for _, index := range row.want {
					want = append(want, blocks[index])
				}
				if !slices.Equal(got, want) {
					t.Fatalf("native relations=%v, want %v", got, want)
				}
				return nil
			}})
			if err != nil {
				t.Fatalf("WithSSAUnit error=%v, want nil", err)
			}
		})
	}
}

func TestSSABlockLinksRefuseDamagedCustody(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		want   error
		mutate func(*gotoolchain.SSAUnitView, *gotoolchain.SSABlockLinkRequest)
		name   string
		prefix int
	}{
		{name: "absent loan", mutate: func(v *gotoolchain.SSAUnitView, _ *gotoolchain.SSABlockLinkRequest) { *v = gotoolchain.SSAUnitView{} }, want: core.ErrGoToolchainContract, prefix: 0},
		{name: "absent selected block", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) { r.Block = nil }, want: core.ErrGoToolchainContract, prefix: 0},
		{name: "parentless selected block", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) { r.Block = &ssa.BasicBlock{} }, want: core.ErrGoToolchainContract, prefix: 0},
		{name: "unknown relation", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			r.Kind = gotoolchain.SSABlockLinkUnknown
		}, want: core.ErrGoToolchainContract, prefix: 0},
		{name: "foreign program", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) { r.Block.Parent().Prog = nil }, want: core.ErrGoToolchainContract, prefix: 0},
		{name: "foreign package custody", mutate: func(v *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			r.Block.Parent().Pkg = &ssa.Package{Prog: v.Program, Pkg: v.Source.Types}
		}, want: core.ErrGoToolchainContract, prefix: 0},
		{name: "detached selector", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			copied := *r.Block
			r.Block = &copied
		}, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "negative selected ordinal", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) { r.Block.Index = -1 }, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "selected ordinal at extent", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			r.Block.Index = len(r.Block.Parent().Blocks)
		}, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "selected ordinal names sibling", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			r.Block.Index = r.Block.Succs[0].Index
		}, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "nil successor", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) { r.Block.Succs[0] = nil }, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "foreign successor", mutate: func(v *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			r.Block.Succs[0] = v.Package.Func("Other").Blocks[0]
		}, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "detached successor", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			copied := *r.Block.Succs[0]
			r.Block.Succs[0] = &copied
		}, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "negative successor ordinal", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) { r.Block.Succs[0].Index = -1 }, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "successor ordinal at extent", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			r.Block.Succs[0].Index = len(r.Block.Parent().Blocks)
		}, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "successor missing from owning slots", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			r.Block.Parent().Blocks[r.Block.Succs[0].Index] = nil
		}, want: core.ErrGoToolchainOutput, prefix: 0},
		// Since 3c2d9fe8 damaged branch ancestry is a typed refusal, not neutral:
		// whether a successor is an untaken branch cannot be decided when its
		// dominator's successors are damaged, so nothing is yielded first.
		{name: "damaged sibling successor refuses before any successor", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) { r.Block.Succs[1] = nil }, want: core.ErrGoToolchainOutput, prefix: 0},
		{name: "damaged ancestor refuses before the selected block", mutate: func(_ *gotoolchain.SSAUnitView, r *gotoolchain.SSABlockLinkRequest) {
			entry := r.Block
			r.Block = entry.Succs[0]
			r.Kind = gotoolchain.SSABlockLinkDominatorAncestry
			entry.Index = -1
		}, want: core.ErrGoToolchainOutput, prefix: 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			a := nativeSymbolSourceAnalysis(t, t.TempDir(), `package sample;func invoke(){};func Entry(flag bool){if flag{invoke()}else{invoke()};invoke()};func Other(){}`)
			err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
				r := gotoolchain.SSABlockLinkRequest{Block: v.Package.Func("Entry").Blocks[0], Kind: gotoolchain.SSABlockLinkSuccessors}
				row.mutate(&v, &r)
				observed, refusals := 0, 0
				for block, queryErr := range v.BlockLinks(ctx, r) {
					if queryErr == nil {
						if block == nil || refusals != 0 {
							t.Fatalf("prefix block=%v after %d refusals, want actual prefix", block, refusals)
						}
						observed++
						continue
					}
					if block != nil || !errors.Is(queryErr, row.want) || errors.Is(queryErr, core.ErrGoToolchainOutput) != errors.Is(row.want, core.ErrGoToolchainOutput) {
						t.Fatalf("relation refusal=%v,%v, want nil,%v", block, queryErr, row.want)
					}
					refusals++
				}
				if observed != row.prefix || refusals != 1 {
					t.Fatalf("relations/refusals=%d/%d, want %d/1", observed, refusals, row.prefix)
				}
				return nil
			}})
			if err != nil {
				t.Fatalf("WithSSAUnit error=%v, want nil", err)
			}
		})
	}
}

func TestSSABlockLinkKindIsClosed(t *testing.T) {
	t.Parallel()
	for value := range 256 {
		kind := gotoolchain.SSABlockLinkKind(value)
		want := kind == gotoolchain.SSABlockLinkSuccessors || kind == gotoolchain.SSABlockLinkDominatorAncestry || kind == gotoolchain.SSABlockLinkPredecessors || kind == gotoolchain.SSABlockLinkPossibleSuccessors
		if kind.IsValid() != want || (kind.Validate() == nil) != want || !want && (!errors.Is(kind.Validate(), core.ErrGoToolchainContract) || kind.String() != core.UnknownEnumDiagnostic) {
			t.Fatalf("relation kind=%d valid=%t error=%v string=%q, want closed domain", value, kind.IsValid(), kind.Validate(), kind.String())
		}
	}
	if gotoolchain.SSABlockLinkSuccessors.String() != "successors" || gotoolchain.SSABlockLinkDominatorAncestry.String() != "dominator_ancestry" || gotoolchain.SSABlockLinkPredecessors.String() != "predecessors" || gotoolchain.SSABlockLinkPossibleSuccessors.String() != "possible_successors" {
		t.Fatal("relation diagnostics got unexpected strings, want successors, dominator_ancestry, predecessors and possible_successors")
	}
}

func TestSSABlockLinksPreserveCancellationAndStop(t *testing.T) {
	t.Parallel()
	for _, kind := range []gotoolchain.SSABlockLinkKind{gotoolchain.SSABlockLinkSuccessors, gotoolchain.SSABlockLinkDominatorAncestry} {
		t.Run(kind.String(), func(t *testing.T) {
			t.Parallel()
			a := nativeSymbolSourceAnalysis(t, t.TempDir(), `package sample;func invoke(){};func Entry(flag bool){if flag{invoke()}else{invoke()};invoke()}`)
			err := a.WithSSAUnit(t.Context(), gotoolchain.SSAUnitRequest{Unit: a.Units[0], Use: func(ctx context.Context, v gotoolchain.SSAUnitView) error {
				entry := v.Package.Func("Entry").Blocks[0]
				r := gotoolchain.SSABlockLinkRequest{Block: entry, Kind: kind}
				if kind == gotoolchain.SSABlockLinkDominatorAncestry {
					r.Block = entry.Succs[0]
				}
				cancelled, cancel := context.WithCancelCause(ctx)
				cancel(io.ErrClosedPipe)
				deadline, stopDeadline := context.WithDeadlineCause(ctx, time.Time{}, io.ErrUnexpectedEOF)
				defer stopDeadline()
				for _, row := range []struct {
					ctx         context.Context
					want, cause error
				}{{nil, core.ErrNilContext, nil}, {cancelled, context.Canceled, io.ErrClosedPipe}, {deadline, context.DeadlineExceeded, io.ErrUnexpectedEOF}} {
					refusals := 0
					for block, queryErr := range v.BlockLinks(row.ctx, r) {
						if block != nil || !errors.Is(queryErr, row.want) || row.cause != nil && !errors.Is(queryErr, row.cause) {
							t.Fatalf("initial refusal=%v,%v, want nil,%v with %v", block, queryErr, row.want, row.cause)
						}
						refusals++
					}
					if refusals != 1 {
						t.Fatalf("initial refusals=%d, want 1", refusals)
					}
				}
				late, stop := context.WithCancelCause(ctx)
				defer stop(nil)
				observed, refusals := 0, 0
				for block, queryErr := range v.BlockLinks(late, r) {
					if queryErr != nil {
						if block != nil || !errors.Is(queryErr, context.Canceled) || !errors.Is(queryErr, io.ErrClosedPipe) {
							t.Fatalf("late refusal=%v,%v, want nil,cancelled with native cause", block, queryErr)
						}
						refusals++
						continue
					}
					observed++
					stop(io.ErrClosedPipe)
				}
				if observed != 1 || refusals != 1 {
					t.Fatalf("late observations/refusals=%d/%d, want 1/1", observed, refusals)
				}
				stopped, stopConsumer := context.WithCancelCause(ctx)
				defer stopConsumer(nil)
				observed = 0
				v.BlockLinks(stopped, r)(func(block *ssa.BasicBlock, queryErr error) bool {
					if block == nil || queryErr != nil {
						t.Fatalf("consumer prefix=%v,%v, want native block,nil", block, queryErr)
					}
					observed++
					stopConsumer(io.ErrClosedPipe)
					if kind == gotoolchain.SSABlockLinkSuccessors {
						entry.Succs[1] = nil
					} else {
						entry.Index = -1
					}
					return false
				})
				if observed != 1 {
					t.Fatalf("consumer prefix=%d, want 1", observed)
				}
				return nil
			}})
			if err != nil {
				t.Fatalf("WithSSAUnit error=%v, want nil", err)
			}
		})
	}
}
