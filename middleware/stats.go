package middleware

import (
	"sync/atomic"

	"github.com/gin-gonic/gin"
)

// HTTPStats stores HTTP request statistics.
type HTTPStats struct {
	activeConnections int64
}

var globalStats = &HTTPStats{}

// StatsMiddleware tracks active connections.
func StatsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Increment the active connection count.
		atomic.AddInt64(&globalStats.activeConnections, 1)

		// Decrement it when the request finishes.
		defer func() {
			atomic.AddInt64(&globalStats.activeConnections, -1)
		}()

		c.Next()
	}
}

// StatsInfo is a snapshot of HTTP statistics.
type StatsInfo struct {
	ActiveConnections int64 `json:"active_connections"`
}

// GetStats returns current HTTP statistics.
func GetStats() StatsInfo {
	return StatsInfo{
		ActiveConnections: atomic.LoadInt64(&globalStats.activeConnections),
	}
}
