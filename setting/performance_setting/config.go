package performance_setting

import (
	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/setting/config"
)

// PerformanceSetting configures caching and resource monitoring.
type PerformanceSetting struct {
	// DiskCacheEnabled allows requests to use disk space instead of memory.
	DiskCacheEnabled bool `json:"disk_cache_enabled"`
	// DiskCacheThresholdMB is the request body size in MB above which the disk cache is used.
	DiskCacheThresholdMB int `json:"disk_cache_threshold_mb"`
	// DiskCacheMaxSizeMB limits the total disk cache size in MB.
	DiskCacheMaxSizeMB int `json:"disk_cache_max_size_mb"`
	// DiskCachePath is the cache directory.
	DiskCachePath string `json:"disk_cache_path"`

	// MonitorEnabled turns on performance monitoring.
	MonitorEnabled bool `json:"monitor_enabled"`
	// MonitorCPUThreshold is the CPU usage threshold (%).
	MonitorCPUThreshold int `json:"monitor_cpu_threshold"`
	// MonitorMemoryThreshold is the memory usage threshold (%).
	MonitorMemoryThreshold int `json:"monitor_memory_threshold"`
	// MonitorDiskThreshold is the disk usage threshold (%).
	MonitorDiskThreshold int `json:"monitor_disk_threshold"`
}

// Default configuration.
var performanceSetting = PerformanceSetting{
	DiskCacheEnabled:     false,
	DiskCacheThresholdMB: 10,   // Use disk for request bodies over 10 MB.
	DiskCacheMaxSizeMB:   1024, // Cap the disk cache at 1 GB.
	DiskCachePath:        "",   // An empty path selects the system temporary directory.

	MonitorEnabled:         true,
	MonitorCPUThreshold:    90,
	MonitorMemoryThreshold: 90,
	MonitorDiskThreshold:   95,
}

func init() {
	// Register with the global configuration manager.
	config.GlobalConfig.Register("performance_setting", &performanceSetting)
	// Copy the initial settings to the common package.
	syncToCommon()
}

// syncToCommon copies the settings to the common package.
func syncToCommon() {
	common.SetDiskCacheConfig(common.DiskCacheConfig{
		Enabled:     performanceSetting.DiskCacheEnabled,
		ThresholdMB: performanceSetting.DiskCacheThresholdMB,
		MaxSizeMB:   performanceSetting.DiskCacheMaxSizeMB,
		Path:        performanceSetting.DiskCachePath,
	})

	common.SetPerformanceMonitorConfig(common.PerformanceMonitorConfig{
		Enabled:         performanceSetting.MonitorEnabled,
		CPUThreshold:    performanceSetting.MonitorCPUThreshold,
		MemoryThreshold: performanceSetting.MonitorMemoryThreshold,
		DiskThreshold:   performanceSetting.MonitorDiskThreshold,
	})
}

// UpdateAndSync updates the settings used by the common package.
// Call it after loading configuration from the database.
func UpdateAndSync() {
	syncToCommon()
}
