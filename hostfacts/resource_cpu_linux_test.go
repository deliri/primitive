//go:build linux

package hostfacts

import (
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func TestLinuxResourceCPUUsesHostTickPopulation(t *testing.T) {
	t.Parallel()
	var before, after linuxCPUSample
	for _, row := range []struct {
		sample    *linuxCPUSample
		aggregate string
	}{{&before, "cpu  10 0 0 90 0 0 0 0"}, {&after, "cpu  60 0 0 240 0 0 0 0"}} {
		for _, line := range []string{row.aggregate, "cpu0 1 0 0 0 0 0 0 0", "cpu2 1 0 0 0 0 0 0 0", "cpu3 1 0 0 0 0 0 0 0", "cpu7 1 0 0 0 0 0 0 0", "intr 12"} {
			if err := row.sample.observe([]byte(line)); err != nil {
				t.Fatalf("observe(%q) = %v, want nil", line, err)
			}
		}
	}
	// 50 busy ticks out of 200 across four online CPUs equals one busy CPU.
	if busy, err := before.busyUntil(after); err != nil || busy != 1000 || before.cpus.Int() != 4 {
		t.Fatalf("CPUs, busy, error = %d, %d, %v, want 4, 1000, nil", before.cpus.Int(), busy, err)
	}
	if err := after.observe([]byte("cpu9 1 0 0 0 0 0 0 0")); err != nil {
		t.Fatalf("added CPU = %v, want nil", err)
	}
	if busy, err := before.busyUntil(after); !errors.Is(err, core.ErrHostFactsObservation) || busy != 0 {
		t.Fatalf("changed CPU count = %d, %v, want 0 and observation failure", busy, err)
	}
	for _, line := range []string{"cpu7 1", "cpu6 1", "cpuX 0", "cpu8", "cpu  1 0 0 0 0 0 0 0"} {
		snapshot := before
		if err := snapshot.observe([]byte(line)); !errors.Is(err, core.ErrHostFactsObservation) || snapshot != before {
			t.Fatalf("invalid row %q = %+v, %v, want unchanged sample and observation failure", line, snapshot, err)
		}
	}
}

func TestLinuxMemorySampleKeepsEachNativeFieldOnce(t *testing.T) {
	t.Parallel()
	var sample linuxMemorySample
	for _, line := range []string{"MemAvailable: 2 kB", "", "Cached: 99 kB", "AnonPages: 0 kB", "MemTotal: 3 kB"} {
		if err := sample.observe([]byte(line)); err != nil {
			t.Fatalf("observe(%q) = %v, want nil", line, err)
		}
	}
	want := linuxMemorySample{values: [3]uint64{3072, 2048, 0}, seen: [3]bool{true, true, true}}
	if sample != want {
		t.Fatalf("memory sample = %+v, want %+v", sample, want)
	}
	for _, line := range []string{"MemTotal: 5 kB", "MemAvailable: 3 kB", "AnonPages: 1 kB"} {
		if err := sample.observe([]byte(line)); !errors.Is(err, core.ErrHostFactsObservation) || sample != want {
			t.Fatalf("duplicate %q = %+v, %v, want unchanged sample and observation failure", line, sample, err)
		}
	}
	for _, line := range []string{"MemTotal:", "MemAvailable: 1 MB", "AnonPages: -1 kB", "MemTotal: 18014398509481984 kB"} {
		var empty linuxMemorySample
		if err := empty.observe([]byte(line)); !errors.Is(err, core.ErrHostFactsObservation) || empty != (linuxMemorySample{}) {
			t.Fatalf("invalid %q = %+v, %v, want empty sample and observation failure", line, empty, err)
		}
	}
}
