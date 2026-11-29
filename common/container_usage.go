package common

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Resource sampling for the current container.
//
// Host-wide /proc/stat and /proc/meminfo include other workloads on the same node.
// Using them alone caused the overload check to reject healthy relay traffic with 503s.
// Prefer the current container's cgroup limits and usage. Callers fall back to host metrics
// only when cgroup data is unavailable.

const (
	defaultCgroupRoot = "/sys/fs/cgroup"
	// cgroup v1 represents an unlimited value with a number near the int64 maximum.
	unlimitedMemoryBytes = uint64(1) << 60
)

// containerUsage keeps the previous sample to calculate CPU usage over the interval.
type containerUsage struct {
	cgroupRoot string
	// schedulableCPUs counts the logical CPUs available to the process, including Linux cpuset and affinity limits.
	schedulableCPUs float64
	cpuLastUsec     uint64
	cpuLastSampled  time.Time
}

func newContainerUsage() *containerUsage {
	// On Linux, runtime.NumCPU reflects sched_getaffinity at startup, independently of GOMAXPROCS.
	return &containerUsage{cgroupRoot: defaultCgroupRoot, schedulableCPUs: float64(runtime.NumCPU())}
}

// cpuSaturation returns CPU usage as a percentage of the capacity available to the container.
// Use the smaller of the cgroup quota and the schedulable CPU count. If the quota exceeds the cpuset
// or the node's core count, using the quota alone would hide saturation.
// If ok is false, cgroup CPU data is unavailable and the caller should use host metrics.
func (u *containerUsage) cpuSaturation(now time.Time) (float64, bool) {
	limitCores, ok := u.readCgroupCPUQuotaCores()
	if !ok {
		return 0, false
	}
	if u.schedulableCPUs > 0 {
		limitCores = min(limitCores, u.schedulableCPUs)
	}
	usageUsec, ok := u.readCgroupCPUUsageUsec()
	if !ok {
		return 0, false
	}
	if u.cpuLastSampled.IsZero() || usageUsec < u.cpuLastUsec || !now.After(u.cpuLastSampled) {
		u.cpuLastUsec = usageUsec
		u.cpuLastSampled = now
		return 0, false
	}
	elapsed := now.Sub(u.cpuLastSampled)
	if elapsed < time.Second {
		return 0, false
	}
	deltaUsec := usageUsec - u.cpuLastUsec
	u.cpuLastUsec = usageUsec
	u.cpuLastSampled = now

	usedCores := float64(deltaUsec) / 1e6 / elapsed.Seconds()
	return usedCores / limitCores * 100, true
}

// memoryUsage returns the container's working set as a percentage of its memory limit.
// Like docker stats and kubelet, subtract inactive file cache from usage. Reclaimable page cache can
// keep usage near the limit long after a file or log write without indicating memory pressure.
// Fall back to host metrics (also excluding cache) if memory is unlimited, files are unreadable, or
// memory.stat lacks the inactive cache field. In these cases ok is false.
func (u *containerUsage) memoryUsage() (float64, bool) {
	usagePath := filepath.Join(u.cgroupRoot, "memory.current")
	limitPath := filepath.Join(u.cgroupRoot, "memory.max")
	statPath := filepath.Join(u.cgroupRoot, "memory.stat")
	inactiveFileKey := "inactive_file"
	if _, err := os.Stat(usagePath); err != nil {
		v1Dir := filepath.Join(u.cgroupRoot, "memory")
		usagePath = filepath.Join(v1Dir, "memory.usage_in_bytes")
		limitPath = filepath.Join(v1Dir, "memory.limit_in_bytes")
		statPath = filepath.Join(v1Dir, "memory.stat")
		inactiveFileKey = "total_inactive_file"
	}

	// On cgroup v2, an unlimited memory.max contains "max", which does not parse as a limit.
	limit, ok := readCgroupUint(limitPath)
	if !ok || limit == 0 || limit >= unlimitedMemoryBytes {
		return 0, false
	}
	usage, ok := readCgroupUint(usagePath)
	if !ok {
		return 0, false
	}
	inactiveFile, ok := readCgroupStatValue(statPath, inactiveFileKey)
	if !ok {
		return 0, false
	}
	// The two files are sampled separately. Clamp at zero if cache briefly exceeds usage to avoid underflow.
	workingSet := usage - min(inactiveFile, usage)
	return float64(workingSet) / float64(limit) * 100, true
}

// readCgroupCPUQuotaCores returns the CPU quota in cores, or ok=false if unlimited or unreadable.
func (u *containerUsage) readCgroupCPUQuotaCores() (float64, bool) {
	if raw, err := os.ReadFile(filepath.Join(u.cgroupRoot, "cpu.max")); err == nil {
		quotaText, periodText, found := strings.Cut(strings.TrimSpace(string(raw)), " ")
		if !found || quotaText == "max" {
			return 0, false
		}
		quota, err := strconv.ParseUint(quotaText, 10, 64)
		if err != nil || quota == 0 {
			return 0, false
		}
		period, err := strconv.ParseUint(strings.TrimSpace(periodText), 10, 64)
		if err != nil || period == 0 {
			return 0, false
		}
		return float64(quota) / float64(period), true
	}

	// On cgroup v1, an unlimited cfs_quota_us is -1 and cannot be parsed as an unsigned value.
	v1Dir := filepath.Join(u.cgroupRoot, "cpu")
	quota, ok := readCgroupUint(filepath.Join(v1Dir, "cpu.cfs_quota_us"))
	if !ok || quota == 0 {
		return 0, false
	}
	period, ok := readCgroupUint(filepath.Join(v1Dir, "cpu.cfs_period_us"))
	if !ok || period == 0 {
		return 0, false
	}
	return float64(quota) / float64(period), true
}

func (u *containerUsage) readCgroupCPUUsageUsec() (uint64, bool) {
	statPath := filepath.Join(u.cgroupRoot, "cpu.stat")
	if _, err := os.Stat(statPath); err == nil {
		return readCgroupStatValue(statPath, "usage_usec")
	}
	// cgroup v1 reports cpuacct.usage in nanoseconds.
	nanos, ok := readCgroupUint(filepath.Join(u.cgroupRoot, "cpuacct", "cpuacct.usage"))
	return nanos / 1000, ok
}

// readCgroupUint reads a cgroup file containing a single unsigned integer.
func readCgroupUint(path string) (uint64, bool) {
	// #nosec G304 -- path is one of the fixed cgroup files
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	return value, err == nil
}

// readCgroupStatValue looks up a key in a line-oriented cgroup statistics file such as cpu.stat or memory.stat.
func readCgroupStatValue(path string, key string) (uint64, bool) {
	// #nosec G304 -- path is one of the fixed cgroup files
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		name, valueText, found := strings.Cut(line, " ")
		if !found || name != key {
			continue
		}
		value, err := strconv.ParseUint(strings.TrimSpace(valueText), 10, 64)
		return value, err == nil
	}
	return 0, false
}
