package background

import (
	"context"
	"errors"
	"runtime"
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/temporal"
)

// runtime.Goexit ends the goroutine that calls it, and testing.T.FailNow calls
// it. A callback that does so must not take the fixed worker set down with it.
func TestBackgroundGoexitCallbacksLayerTriad(t *testing.T) {
	t.Parallel()
	returns := func(context.Context) error { return nil }
	exits := func(context.Context) error { runtime.Goexit(); return nil }
	for _, tc := range []struct {
		run          func(context.Context) error
		wantAction   error
		wantStop     error
		name         string
		completeExit bool
	}{
		{name: "neutral returning callbacks settle cleanly", run: returns},
		{name: "negative exiting action completes as stopped", run: exits, wantAction: core.ErrBackgroundStopped},
		{name: "negative exiting completion is retained by Stop", run: returns, completeExit: true, wantStop: core.ErrBackgroundStopped},
		{name: "negative both callbacks exit", run: exits, completeExit: true, wantAction: core.ErrBackgroundStopped, wantStop: core.ErrBackgroundStopped},
		{name: "negative exit from a deferred call after a panic still completes", run: func(context.Context) error {
			defer runtime.Goexit()
			panic(core.ErrReportConflict)
		}, wantAction: core.ErrBackgroundStopped},
		{name: "negative exit after work observed its own cancellation", run: func(ctx context.Context) error {
			if ctx.Err() == nil {
				runtime.Goexit()
			}
			return nil
		}, wantAction: core.ErrBackgroundStopped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			const concurrent, accepted = 2, 16
			duration, err := temporal.DurationFromSeconds(600)
			if err != nil {
				t.Fatal(err)
			}
			e, err := Open(OpenRequest{Parent: t.Context(), Policy: Policy{concurrent, accepted, duration}})
			if err != nil {
				t.Fatal(err)
			}
			attempts := make(chan context.Context, accepted)
			settled := make(chan error, accepted)
			// More exits than workers: a set that loses one per exit cannot finish.
			for range accepted {
				if err := e.Submit(Work{
					Run: func(ctx context.Context) error { attempts <- ctx; return tc.run(ctx) },
					Complete: func(err error) {
						settled <- err
						if tc.completeExit {
							runtime.Goexit()
						}
					},
				}); err != nil {
					t.Fatal(err)
				}
			}
			for index := range accepted {
				select {
				case got := <-settled:
					if !errors.Is(got, tc.wantAction) || (got == nil) != (tc.wantAction == nil) {
						t.Fatalf("completion %d = %v, want %v", index, got, tc.wantAction)
					}
				case <-t.Context().Done():
					t.Fatalf("completion %d never arrived", index)
				}
			}
			// Before Stop: its own cancellation would hide a leaked attempt.
			for range accepted {
				if ctx := <-attempts; ctx.Err() == nil {
					t.Fatal("attempt deadline outlived its action, want its timer released")
				}
			}
			if err := e.Stop(t.Context()); !errors.Is(err, tc.wantStop) || (err == nil) != (tc.wantStop == nil) {
				t.Fatalf("Stop = %v, want joined %v", err, tc.wantStop)
			}
			select {
			case got := <-settled:
				t.Fatalf("work completed twice, second with %v", got)
			default:
			}
		})
	}
}

func TestBackgroundGoexitDuringStopStillJoins(t *testing.T) {
	t.Parallel()
	duration, err := temporal.DurationFromSeconds(600)
	if err != nil {
		t.Fatal(err)
	}
	e, err := Open(OpenRequest{Parent: t.Context(), Policy: Policy{1, 2, duration}})
	if err != nil {
		t.Fatal(err)
	}
	started, settled := make(chan struct{}), make(chan error, 2)
	complete := func(err error) { settled <- err }
	if err := e.Submit(Work{Run: func(ctx context.Context) error { close(started); <-ctx.Done(); runtime.Goexit(); return nil }, Complete: complete}); err != nil {
		t.Fatal(err)
	}
	<-started
	ran := false
	if err := e.Submit(Work{Run: func(context.Context) error { ran = true; return nil }, Complete: complete}); err != nil {
		t.Fatal(err)
	}
	if err := e.Stop(t.Context()); err != nil {
		t.Fatalf("Stop = %v, want joined nil", err)
	}
	if first := <-settled; !errors.Is(first, core.ErrBackgroundStopped) {
		t.Fatalf("exited work completed with %v, want stopped", first)
	}
	if second := <-settled; !errors.Is(second, context.Canceled) || ran {
		t.Fatalf("queued work ran=%t completed with %v, want unexecuted cancellation", ran, second)
	}
}
