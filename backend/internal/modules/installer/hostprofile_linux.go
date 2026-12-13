//go:build linux

package installer

import (
	"os"
	"runtime"
)

func readHostCPUCores() int {
	host := runtime.NumCPU()
	if raw, err := os.ReadFile("/sys/fs/cgroup/cpu.max"); err == nil {
		if limit := parseCgroupV2CPUMax(string(raw)); limit > 0 {
			return resolveEffectiveCPUs(host, limit)
		}
	}
	quotaRaw, quotaErr := os.ReadFile("/sys/fs/cgroup/cpu/cpu.cfs_quota_us")
	periodRaw, periodErr := os.ReadFile("/sys/fs/cgroup/cpu/cpu.cfs_period_us")
	if quotaErr == nil && periodErr == nil {
		if limit := parseCgroupV1CPU(string(quotaRaw), string(periodRaw)); limit > 0 {
			return resolveEffectiveCPUs(host, limit)
		}
	}
	return resolveEffectiveCPUs(host, 0)
}

func readHostMemoryBytes() int64 {
	var hostBytes int64
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		hostBytes = parseMemInfoBytes(string(raw))
	}
	var cgroupBytes int64
	if raw, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		cgroupBytes = parseCgroupMemoryLimit(string(raw))
	}
	if cgroupBytes == 0 {
		if raw, err := os.ReadFile("/sys/fs/cgroup/memory/memory.limit_in_bytes"); err == nil {
			cgroupBytes = parseCgroupMemoryLimit(string(raw))
		}
	}
	return resolveEffectiveMemory(hostBytes, cgroupBytes)
}
