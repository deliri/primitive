package hostfacts

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/process"
)

func TestSystemdScopeObservationLayerTriad(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		wantErr error
		name    string
		text    string
		want    process.Liveness
	}{
		{name: "loaded scope remains charged regardless of process groups", text: "loaded\n", want: process.LivenessAlive, wantErr: nil},
		{name: "collected scope is absent", text: "not-found\n", want: process.LivenessGone, wantErr: nil},
		{name: "empty command output is unknown rather than gone", text: "", want: process.LivenessUnknown, wantErr: core.ErrHostFactsObservation},
		{name: "failed loading cannot imply absence", text: "error\n", want: process.LivenessUnknown, wantErr: core.ErrHostFactsObservation},
		{name: "masked unit is outside transient scope contract", text: "masked\n", want: process.LivenessUnknown, wantErr: core.ErrHostFactsObservation},
		{name: "truncated state is refused", text: "not-foun", want: process.LivenessUnknown, wantErr: core.ErrHostFactsObservation},
		{name: "multiple replies cannot hide a surviving scope", text: "not-found\nloaded\n", want: process.LivenessUnknown, wantErr: core.ErrHostFactsObservation},
		{name: "duplicate records are refused", text: "loaded\nloaded\n", want: process.LivenessUnknown, wantErr: core.ErrHostFactsObservation},
		{name: "unknown future state is refused", text: "future\n", want: process.LivenessUnknown, wantErr: core.ErrHostFactsObservation},
		{name: "NUL cannot disappear from a state", text: "not-found\x00\n", want: process.LivenessUnknown, wantErr: core.ErrHostFactsObservation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseSystemdScopePresence([]byte(tc.text))
			if got != tc.want || tc.wantErr == nil && err != nil || tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("scope=(%v,%v), want (%v,%v)", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestSystemdScopeRequestRefusesBeforeEffects(t *testing.T) {
	t.Parallel()
	unit, err := core.ParsePathComponent("primitive-observation.scope")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := ObserveSystemdScope(ctx, SystemdScopeRequest{Unit: unit, UserManager: true})
	if got != process.LivenessUnknown || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled scope=(%v,%v), want unknown and cancellation", got, err)
	}
	got, err = ObserveSystemdScope(t.Context(), SystemdScopeRequest{})
	if got != process.LivenessUnknown || !errors.Is(err, core.ErrHostFactsContract) {
		t.Fatalf("zero scope=(%v,%v), want unknown and contract refusal", got, err)
	}
	platform, err := CurrentPlatform()
	if err != nil {
		t.Fatal(err)
	}
	if platform.OperatingSystem != core.OperatingSystemLinux {
		got, err = ObserveSystemdScope(t.Context(), SystemdScopeRequest{Unit: unit, UserManager: true})
		if got != process.LivenessUnknown || !errors.Is(err, core.ErrHostFactsUnsupported) {
			t.Fatalf("unsupported scope=(%v,%v), want explicit unsupported and no observation", got, err)
		}
	}
}

func FuzzSystemdScopePresenceSemanticClosure(f *testing.F) {
	f.Add([]byte(systemdLoaded + "\n"))
	f.Add([]byte(systemdNotFound + "\n"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := parseSystemdScopePresence(data)
		if err != nil {
			if got != process.LivenessUnknown || !errors.Is(err, core.ErrHostFactsObservation) {
				t.Fatalf("rejected scope=(%v,%v), want zero observation and typed refusal", got, err)
			}
			return
		}
		text := strings.TrimSpace(string(data))
		if got == process.LivenessAlive && text != "loaded" || got == process.LivenessGone && text != "not-found" || got != process.LivenessAlive && got != process.LivenessGone {
			t.Fatalf("admitted scope=(%v,%q), want exact native state meaning", got, data)
		}
		if mutated, err := parseSystemdScopePresence(append(append([]byte{}, data...), '!')); err == nil || mutated != process.LivenessUnknown {
			t.Fatal("one load-bearing state mutation was admitted")
		}
	})
}
