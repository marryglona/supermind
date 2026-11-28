package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every page load restores the session through /auth/refresh. Those calls
// must not use up the brute-force budget that protects sign-in.
func TestSessionRefreshDoesNotConsumeSignInRateLimit(t *testing.T) {
	previousEnable, previousGlobal, previousRedis := common.CriticalRateLimitEnable, common.GlobalApiRateLimitEnable, common.RedisEnabled
	common.CriticalRateLimitEnable, common.GlobalApiRateLimitEnable, common.RedisEnabled = true, false, false
	t.Cleanup(func() {
		common.CriticalRateLimitEnable, common.GlobalApiRateLimitEnable, common.RedisEnabled = previousEnable, previousGlobal, previousRedis
	})
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetApiRouter(engine)
	send := func(path string) int {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		request.RemoteAddr = "198.51.100.73:4321"
		request.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(recorder, request)
		return recorder.Code
	}

	reloads := common.CriticalRateLimitNum * 3
	for i := range reloads {
		require.NotEqual(t, http.StatusTooManyRequests, send("/api/user/auth/refresh"), "page load %d", i+1)
	}
	assert.NotEqual(t, http.StatusTooManyRequests, send("/api/user/login"))

	// Refresh keeps its own, larger limit.
	for range common.SessionRefreshRateLimitNum - reloads {
		send("/api/user/auth/refresh")
	}
	assert.Equal(t, http.StatusTooManyRequests, send("/api/user/auth/refresh"))
}
