//go:build darwin

package installer

import (
	"math"
	"runtime"

	"golang.org/x/sys/unix"
)

func readHostCPUCores() int {
	return resolveEffectiveCPUs(runtime.NumCPU(), 0)
}

func readHostMemoryBytes() int64 {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	if total > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(total)
}
