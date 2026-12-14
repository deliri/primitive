//go:build linux

package hostfacts

import (
	"errors"
	"syscall"
)

func observeKernel() (KernelObservation, error) {
	var native syscall.Utsname
	if err := syscall.Uname(&native); err != nil {
		return KernelObservation{}, err
	}
	// Utsname uses signed chars on some architectures. Preserve the eight bits of each byte, including UTF-8 continuation bytes.
	var fields [3][65]byte
	for i := range native.Sysname {
		fields[0][i] = byte(int16(native.Sysname[i]) & 0xff)
		fields[1][i] = byte(int16(native.Release[i]) & 0xff)
		fields[2][i] = byte(int16(native.Machine[i]) & 0xff)
	}
	system, systemErr := admitKernelField(fields[0][:])
	release, releaseErr := admitKernelField(fields[1][:])
	machine, machineErr := admitKernelField(fields[2][:])
	if err := errors.Join(systemErr, releaseErr, machineErr); err != nil {
		return KernelObservation{}, err
	}
	return KernelObservation{System: system, Release: release, Machine: machine}, nil
}
