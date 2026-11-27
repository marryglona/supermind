package controller

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/logger"
	"github.com/gin-gonic/gin"
)

// PerformanceStats summarizes system and cache performance.
type PerformanceStats struct {
	// Cache statistics
	CacheStats common.DiskCacheStats `json:"cache_stats"`
	// System memory statistics
	MemoryStats MemoryStats `json:"memory_stats"`
	// Disk cache directory details
	DiskCacheInfo DiskCacheInfo `json:"disk_cache_info"`
	// Disk space usage
	DiskSpaceInfo common.DiskSpaceInfo `json:"disk_space_info"`
	// Configuration
	Config PerformanceConfig `json:"config"`
}

// MemoryStats summarizes memory usage.
type MemoryStats struct {
	// Currently allocated memory in bytes
	Alloc uint64 `json:"alloc"`
	// Total bytes allocated over time
	TotalAlloc uint64 `json:"total_alloc"`
	// Bytes obtained from the system
	Sys uint64 `json:"sys"`
	// Number of garbage collections
	NumGC uint32 `json:"num_gc"`
	// Number of goroutines
	NumGoroutine int `json:"num_goroutine"`
}

// DiskCacheInfo describes the disk cache directory.
type DiskCacheInfo struct {
	// Cache directory path
	Path string `json:"path"`
	// Whether the directory exists
	Exists bool `json:"exists"`
	// Number of files
	FileCount int `json:"file_count"`
	// Total size in bytes
	TotalSize int64 `json:"total_size"`
}

// PerformanceConfig holds the performance settings.
type PerformanceConfig struct {
	// Whether the disk cache is enabled
	DiskCacheEnabled bool `json:"disk_cache_enabled"`
	// Disk cache threshold in MB
	DiskCacheThresholdMB int `json:"disk_cache_threshold_mb"`
	// Maximum disk cache size in MB
	DiskCacheMaxSizeMB int `json:"disk_cache_max_size_mb"`
	// Disk cache path
	DiskCachePath string `json:"disk_cache_path"`
	// Whether the process runs in a container
	IsRunningInContainer bool `json:"is_running_in_container"`

	// MonitorEnabled indicates whether performance monitoring is enabled.
	MonitorEnabled bool `json:"monitor_enabled"`
	// MonitorCPUThreshold is the CPU usage threshold (%).
	MonitorCPUThreshold int `json:"monitor_cpu_threshold"`
	// MonitorMemoryThreshold is the memory usage threshold (%).
	MonitorMemoryThreshold int `json:"monitor_memory_threshold"`
	// MonitorDiskThreshold is the disk usage threshold (%).
	MonitorDiskThreshold int `json:"monitor_disk_threshold"`
}

// GetPerformanceStats returns performance statistics.
func GetPerformanceStats(c *gin.Context) {
	// Use atomic counters instead of scanning the disk for every stats request.
	// Synchronize them only at startup or during explicit cleanup.
	cacheStats := common.GetDiskCacheStats()

	// Read memory statistics.
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	// Read disk cache directory details.
	diskCacheInfo := getDiskCacheInfo()

	// Read the configuration.
	diskConfig := common.GetDiskCacheConfig()
	monitorConfig := common.GetPerformanceMonitorConfig()
	config := PerformanceConfig{
		DiskCacheEnabled:       diskConfig.Enabled,
		DiskCacheThresholdMB:   diskConfig.ThresholdMB,
		DiskCacheMaxSizeMB:     diskConfig.MaxSizeMB,
		DiskCachePath:          diskConfig.Path,
		IsRunningInContainer:   common.IsRunningInContainer(),
		MonitorEnabled:         monitorConfig.Enabled,
		MonitorCPUThreshold:    monitorConfig.CPUThreshold,
		MonitorMemoryThreshold: monitorConfig.MemoryThreshold,
		MonitorDiskThreshold:   monitorConfig.DiskThreshold,
	}

	diskSpaceInfo := common.GetDiskSpaceInfo()

	stats := PerformanceStats{
		CacheStats: cacheStats,
		MemoryStats: MemoryStats{
			Alloc:        memStats.Alloc,
			TotalAlloc:   memStats.TotalAlloc,
			Sys:          memStats.Sys,
			NumGC:        memStats.NumGC,
			NumGoroutine: runtime.NumGoroutine(),
		},
		DiskCacheInfo: diskCacheInfo,
		DiskSpaceInfo: diskSpaceInfo,
		Config:        config,
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    stats,
	})
}

// ClearDiskCache removes inactive disk cache files.
func ClearDiskCache(c *gin.Context) {
	// Clean up files unused for more than ten minutes.
	// The grace period protects files used by active requests.
	err := common.CleanupOldDiskCacheFiles(10 * time.Minute)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	common.ApiSuccessT(c, "Inactive disk cache cleared", nil)
}

// ResetPerformanceStats resets performance statistics.
func ResetPerformanceStats(c *gin.Context) {
	common.ResetDiskCacheStats()

	common.ApiSuccessT(c, "Statistics reset", nil)
}

// ForceGC forces a garbage collection.
func ForceGC(c *gin.Context) {
	runtime.GC()

	common.ApiSuccessT(c, "GC executed", nil)
}

// LogFileInfo describes a log file.
type LogFileInfo struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

// LogFilesResponse contains the list of log files.
type LogFilesResponse struct {
	LogDir     string        `json:"log_dir"`
	Enabled    bool          `json:"enabled"`
	FileCount  int           `json:"file_count"`
	TotalSize  int64         `json:"total_size"`
	OldestTime *time.Time    `json:"oldest_time,omitempty"`
	NewestTime *time.Time    `json:"newest_time,omitempty"`
	Files      []LogFileInfo `json:"files"`
}

// getLogFiles reads the list of files in the log directory.
func getLogFiles() ([]LogFileInfo, error) {
	if *common.LogDir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(*common.LogDir)
	if err != nil {
		return nil, err
	}
	var files []LogFileInfo
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "oneapi-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, LogFileInfo{
			Name:    name,
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	// Sort by descending filename, newest first.
	sort.Slice(files, func(i, j int) bool {
		return files[i].Name > files[j].Name
	})
	return files, nil
}

// GetLogFiles lists the log files.
func GetLogFiles(c *gin.Context) {
	if *common.LogDir == "" {
		common.ApiSuccess(c, LogFilesResponse{Enabled: false})
		return
	}
	files, err := getLogFiles()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var totalSize int64
	var oldest, newest time.Time
	for i, f := range files {
		totalSize += f.Size
		if i == 0 || f.ModTime.Before(oldest) {
			oldest = f.ModTime
		}
		if i == 0 || f.ModTime.After(newest) {
			newest = f.ModTime
		}
	}
	resp := LogFilesResponse{
		LogDir:    *common.LogDir,
		Enabled:   true,
		FileCount: len(files),
		TotalSize: totalSize,
		Files:     files,
	}
	if len(files) > 0 {
		resp.OldestTime = &oldest
		resp.NewestTime = &newest
	}
	common.ApiSuccess(c, resp)
}

// CleanupLogFiles removes expired log files.
func CleanupLogFiles(c *gin.Context) {
	mode := c.Query("mode")
	valueStr := c.Query("value")
	if mode != "by_count" && mode != "by_days" {
		common.ApiErrorMsg(c, "invalid mode, must be by_count or by_days")
		return
	}
	value, err := strconv.Atoi(valueStr)
	if err != nil || value < 1 {
		common.ApiErrorMsg(c, "invalid value, must be a positive integer")
		return
	}
	if *common.LogDir == "" {
		common.ApiErrorMsg(c, "log directory not configured")
		return
	}

	files, err := getLogFiles()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	activeLogPath := logger.GetCurrentLogPath()
	var toDelete []LogFileInfo

	switch mode {
	case "by_count":
		// Files are sorted by descending name (newest first); keep the first value entries.
		for i, f := range files {
			if i < value {
				continue
			}
			fullPath := filepath.Join(*common.LogDir, f.Name)
			if fullPath == activeLogPath {
				continue
			}
			toDelete = append(toDelete, f)
		}
	case "by_days":
		cutoff := time.Now().AddDate(0, 0, -value)
		for _, f := range files {
			if f.ModTime.Before(cutoff) {
				fullPath := filepath.Join(*common.LogDir, f.Name)
				if fullPath == activeLogPath {
					continue
				}
				toDelete = append(toDelete, f)
			}
		}
	}

	var deletedCount int
	var freedBytes int64
	var failedFiles []string
	for _, f := range toDelete {
		fullPath := filepath.Join(*common.LogDir, f.Name)
		if err := os.Remove(fullPath); err != nil {
			failedFiles = append(failedFiles, f.Name)
			continue
		}
		deletedCount++
		freedBytes += f.Size
	}

	result := gin.H{
		"deleted_count": deletedCount,
		"freed_bytes":   freedBytes,
		"failed_files":  failedFiles,
	}

	if len(failedFiles) > 0 {
		msg := common.NewMessage("Some files could not be deleted ({{failed}}/{{total}})", map[string]any{
			"failed": len(failedFiles),
			"total":  len(toDelete),
		})
		common.ApiErrorStatus(c, http.StatusOK, msg, gin.H{"data": result})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    result,
	})
}

// getDiskCacheInfo returns information about the disk cache directory.
func getDiskCacheInfo() DiskCacheInfo {
	// Use the shared cache directory.
	dir := common.GetDiskCacheDir()

	info := DiskCacheInfo{
		Path:   dir,
		Exists: false,
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return info
	}

	info.Exists = true
	info.FileCount = 0
	info.TotalSize = 0

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info.FileCount++
		if fileInfo, err := entry.Info(); err == nil {
			info.TotalSize += fileInfo.Size()
		}
	}

	return info
}
