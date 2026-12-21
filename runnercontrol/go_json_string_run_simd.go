//go:build goexperiment.simd

package runnercontrol

import "simd"

// Most JSON strings end sooner than a vector pays for itself.
const goJSONStringScalarBytes = 16

// jsonStringRun is scalarJSONStringRun one vector at a time. It is built with
// GOEXPERIMENT=simd; every other build uses the scalar file.
func jsonStringRun(data []byte) int {
	n := scalarJSONStringRun(data[:min(len(data), goJSONStringScalarBytes)])
	if n < goJSONStringScalarBytes {
		return n
	}
	control, quote, backslash, ones := simd.BroadcastUint8s(0x1f), simd.BroadcastUint8s('"'), simd.BroadcastUint8s('\\'), simd.BroadcastUint8s(0xff)
	var stops [8]uint64 // The widest vector holds 512 bits.
	for width := control.Len(); len(data)-n >= width; n += width {
		block := simd.LoadUint8s(data[n:])
		stop := block.Min(control).Equal(block).Or(block.Equal(quote)).Or(block.Equal(backslash))
		ones.Masked(stop).ReshapeToUint64s().Store(stops[:])
		if stops[0]|stops[1]|stops[2]|stops[3]|stops[4]|stops[5]|stops[6]|stops[7] != 0 {
			break
		}
	}
	return n + scalarJSONStringRun(data[n:])
}
