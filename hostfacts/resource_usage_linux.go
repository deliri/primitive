//go:build linux

package hostfacts

import (
	"bytes"
	"context"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

func observeResourceUsage(ctx context.Context, r ResourceUsageRequest) (ResourceUsage, error) {
	var out ResourceUsage
	mounts, err := procSelfMountsPath()
	if err != nil {
		return out, err
	}
	cgroups, err := resolveScopeCgroups(ctx, mounts, r.Scopes)
	if err != nil {
		return out, err
	}
	if err := out.observeCPUWindow(ctx, r.Interval, cgroups); err != nil {
		return ResourceUsage{}, err
	}
	out.total, out.available, out.process, err = readResourceMemory(ctx)
	if err != nil {
		return out, err
	}
	out.ioPressure, err = readResourcePressure(ctx, "/proc/pressure/io")
	if err != nil {
		return out, err
	}
	out.memoryPressure, err = readResourcePressure(ctx, "/proc/pressure/memory")
	return out, err
}

func (out *ResourceUsage) observeCPUWindow(ctx context.Context, interval temporal.Duration, cgroups []scopeCgroup) error {
	// Scope samples sit strictly inside the two host samples, and the clock
	// brackets both host samples, so no scope can claim more than its window.
	start, err := temporal.Observe()
	if err != nil {
		return err
	}
	before, err := readResourceCPU(ctx)
	if err != nil {
		return err
	}
	scopeBefore, err := readScopesCPU(ctx, cgroups)
	if err != nil {
		return err
	}
	if err = temporal.Wait(temporal.WaitRequest{Context: ctx, Duration: interval}); err != nil {
		return err
	}
	scopeAfter, err := readScopesCPU(ctx, cgroups)
	if err != nil {
		return err
	}
	after, err := readResourceCPU(ctx)
	if err != nil {
		return err
	}
	end, err := temporal.Observe()
	if err != nil {
		return err
	}
	window, err := end.Since(start)
	if err != nil {
		return err
	}
	out.window = window
	out.cpus = before.cpus
	out.busy, err = before.busyUntil(after)
	if err != nil {
		return err
	}
	out.scopes, err = scopesBusy(cgroups, scopeBefore, scopeAfter, window.Nanoseconds())
	return err
}

// Linux reports aggregate ticks for the host even when the caller has a
// narrower affinity mask. Count the online processors in that same read.
// CPU IDs may have gaps, so the highest ID does not determine the count.
type linuxCPUSample struct {
	counters resourceCPUCounters
	cpus     LogicalCPUCount
	lastID   uint64
}

func readResourceCPU(ctx context.Context) (linuxCPUSample, error) {
	var sample linuxCPUSample
	if err := resourceFile(ctx, "/proc/stat", sample.observe); err != nil {
		return linuxCPUSample{}, errors.Join(core.ErrHostFactsObservation, err)
	}
	if sample.counters.total == 0 || sample.cpus.Validate() != nil {
		return linuxCPUSample{}, core.ErrHostFactsObservation
	}
	return sample, nil
}

func (s *linuxCPUSample) observe(line []byte) error {
	label, _, ok := bytes.Cut(line, []byte(" "))
	if !bytes.HasPrefix(label, []byte("cpu")) {
		return nil
	}
	if !ok {
		return core.ErrHostFactsObservation
	}
	if len(label) == 3 {
		if s.counters.total != 0 {
			return core.ErrHostFactsObservation
		}
		aggregate, err := parseResourceCPU(line)
		if err != nil {
			return err
		}
		s.counters = aggregate
		return nil
	}
	id, err := strconv.ParseUint(string(label[3:]), 10, 32)
	if err != nil || s.counters.total == 0 || s.cpus.count != 0 && id <= s.lastID {
		return core.ErrHostFactsObservation
	}
	s.lastID = id
	s.cpus.count++
	return nil
}

func (s linuxCPUSample) busyUntil(after linuxCPUSample) (uint64, error) {
	if s.cpus != after.cpus {
		return 0, core.ErrHostFactsObservation
	}
	return resourceBusy(s.counters, after.counters, s.cpus)
}

type linuxMemorySample struct {
	values [3]uint64
	seen   [3]bool
}

func (s *linuxMemorySample) observe(line []byte) error {
	fields := strings.Fields(string(line))
	if len(fields) == 0 {
		return nil
	}
	var index int
	switch fields[0] {
	case "MemTotal:":
		index = 0
	case "MemAvailable:":
		index = 1
	case "AnonPages:":
		index = 2
	default:
		return nil
	}
	if len(fields) != 3 || fields[2] != "kB" || s.seen[index] {
		return core.ErrHostFactsObservation
	}
	n, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil || n > math.MaxUint64/1024 {
		return errors.Join(core.ErrHostFactsObservation, err)
	}
	s.values[index], s.seen[index] = n*1024, true
	return nil
}

func readResourceMemory(ctx context.Context) (core.ByteLength, core.ByteLength, core.ByteLength, error) {
	var sample linuxMemorySample
	err := resourceFile(ctx, "/proc/meminfo", sample.observe)
	total, available, process := sample.values[0], sample.values[1], sample.values[2]
	if err != nil || sample.seen != [3]bool{true, true, true} || total == 0 || available > total || process > total {
		return core.ByteLength{}, core.ByteLength{}, core.ByteLength{}, errors.Join(core.ErrHostFactsObservation, err)
	}
	totalBytes, err := core.NewByteLength(total)
	if err != nil {
		return core.ByteLength{}, core.ByteLength{}, core.ByteLength{}, err
	}
	availableBytes, err := core.NewByteLength(available)
	if err != nil {
		return core.ByteLength{}, core.ByteLength{}, core.ByteLength{}, err
	}
	processBytes, err := core.NewByteLength(process)
	return totalBytes, availableBytes, processBytes, err
}

func readResourcePressure(ctx context.Context, path string) (uint32, error) {
	var pressure uint32
	found := false
	err := resourceFile(ctx, path, func(line []byte) error {
		if !bytes.HasPrefix(line, []byte("some ")) {
			return nil
		}
		if found {
			return core.ErrHostFactsObservation
		}
		found = true
		var err error
		pressure, err = parseResourcePressure(ctx, bytes.NewReader(line))
		return err
	})
	if err != nil || !found {
		return 0, errors.Join(core.ErrHostFactsObservation, err)
	}
	return pressure, nil
}
