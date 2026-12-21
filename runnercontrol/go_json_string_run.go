//go:build !goexperiment.simd

package runnercontrol

func jsonStringRun(data []byte) int { return scalarJSONStringRun(data) }
