package installer

import (
	"bufio"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
)

// unlimitedCgroupMemoryThreshold filters out cgroup v1 sentinel values (such as
// 9223372036854771712) that kernels emit when no memory limit is configured.
const unlimitedCgroupMemoryThreshold = int64(1) << 60

// detectHostProfile inspects the current machine's CPU, memory, free disk
// space, and execution environment purely in Go without spawning subprocesses.
func detectHostProfile(configPath string) installapi.InstallHostProfile {
	return installapi.InstallHostProfile{
		CpuCores:      readHostCPUCores(),
		MemoryBytes:   readHostMemoryBytes(),
		DiskFreeBytes: readDiskFreeBytes(resolveDiskPath(configPath)),
		Runtime:       detectHostRuntime(os.Getenv, os.Stat),
		Os:            runtime.GOOS,
		Arch:          runtime.GOARCH,
	}
}

// detectHostRuntime classifies the execution environment using the same rules
// as modules/system.DetectRuntime without importing another domain module.
func detectHostRuntime(
	getenv func(string) string,
	stat func(string) (os.FileInfo, error),
) installapi.ClusterRuntime {
	if strings.TrimSpace(getenv("KUBERNETES_SERVICE_HOST")) != "" {
		return installapi.ClusterRuntimeKubernetes
	}
	if strings.EqualFold(strings.TrimSpace(getenv("ELGO_RUNTIME")), "container") {
		return installapi.ClusterRuntimeContainer
	}
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := stat(marker); err == nil {
			return installapi.ClusterRuntimeContainer
		}
	}
	return installapi.ClusterRuntimeBareMetal
}

// resolveDiskPath picks the nearest existing directory of configPath (where
// local uploads and elgo.yaml live), falling back to the current directory.
func resolveDiskPath(configPath string) string {
	trimmed := strings.TrimSpace(configPath)
	if trimmed == "" {
		return "."
	}
	dir := filepath.Dir(trimmed)
	for dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "."
}

// parseMemInfoBytes extracts MemTotal from Linux /proc/meminfo contents in bytes.
func parseMemInfoBytes(raw string) int64 {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kb <= 0 {
			return 0
		}
		if kb > math.MaxInt64/1024 {
			return math.MaxInt64
		}
		return kb * 1024
	}
	return 0
}

// parseCgroupV2CPUMax parses Linux cgroup v2 cpu.max ("<quota> <period>").
// Returns 0 when unlimited ("max") or unparseable.
func parseCgroupV2CPUMax(raw string) int {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) < 2 || fields[0] == "max" {
		return 0
	}
	quota, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || quota <= 0 {
		return 0
	}
	period, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || period <= 0 {
		return 0
	}
	return quotaToCores(quota, period)
}

// parseCgroupV1CPU parses Linux cgroup v1 cpu.cfs_quota_us and cpu.cfs_period_us.
// Returns 0 when unlimited (quota <= 0) or unparseable.
func parseCgroupV1CPU(quotaRaw, periodRaw string) int {
	quota, err := strconv.ParseInt(strings.TrimSpace(quotaRaw), 10, 64)
	if err != nil || quota <= 0 {
		return 0
	}
	period, err := strconv.ParseInt(strings.TrimSpace(periodRaw), 10, 64)
	if err != nil || period <= 0 {
		return 0
	}
	return quotaToCores(quota, period)
}

func quotaToCores(quota, period int64) int {
	cores := int(math.Ceil(float64(quota) / float64(period)))
	if cores < 1 {
		return 1
	}
	return cores
}

// parseCgroupMemoryLimit parses cgroup v2 memory.max or cgroup v1
// memory.limit_in_bytes. Returns 0 when unlimited or unparseable.
func parseCgroupMemoryLimit(raw string) int64 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "max" {
		return 0
	}
	limit, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || limit <= 0 || limit >= unlimitedCgroupMemoryThreshold {
		return 0
	}
	return limit
}

func resolveEffectiveCPUs(hostCPUs, cgroupCPUs int) int {
	if hostCPUs < 1 {
		hostCPUs = 1
	}
	if cgroupCPUs > 0 && cgroupCPUs < hostCPUs {
		return cgroupCPUs
	}
	return hostCPUs
}

func resolveEffectiveMemory(hostBytes, cgroupBytes int64) int64 {
	if hostBytes <= 0 {
		if cgroupBytes > 0 {
			return cgroupBytes
		}
		return 0
	}
	if cgroupBytes > 0 && cgroupBytes < hostBytes {
		return cgroupBytes
	}
	return hostBytes
}

func safeUint64ProductToInt64(a, b uint64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	if a > uint64(math.MaxInt64)/b {
		return math.MaxInt64
	}
	prod := a * b
	if prod > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(prod)
}
