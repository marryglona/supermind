package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/relaykit/types"
	"github.com/gin-gonic/gin"
)

// SystemPerformanceCheck rejects relay requests when the system is overloaded.
func SystemPerformanceCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Relay routes use the path prefix to choose the error format.
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/v1/messages") {
			if err := checkSystemPerformance(); err != nil {
				c.JSON(err.StatusCode, gin.H{
					"error": err.ToClaudeError(),
				})
				c.Abort()
				return
			}
		} else {
			if err := checkSystemPerformance(); err != nil {
				c.JSON(err.StatusCode, gin.H{
					"error": err.ToOpenAIError(),
				})
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

// checkSystemPerformance checks whether system load exceeds the configured thresholds.
func checkSystemPerformance() *types.SuperMindError {
	// The sampler measures CPU and memory against cgroup quotas and flags repeated threshold violations.
	// At decision time, recheck the current thresholds and ignore stale samples.
	overload := common.CheckSystemOverload(common.GetSystemStatus(), common.GetPerformanceMonitorConfig(), time.Now())
	if overload == nil {
		return nil
	}
	return types.NewErrorWithStatusCode(overload, types.ErrorCode(overload.Code), http.StatusServiceUnavailable)
}
