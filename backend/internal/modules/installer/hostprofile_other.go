//go:build !linux && !darwin

package installer

import "runtime"

func readHostCPUCores() int {
	return resolveEffectiveCPUs(runtime.NumCPU(), 0)
}

func readHostMemoryBytes() int64 {
	return 0
}
