package router

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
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

// One exhausted sensitive action group, such as password reset, must not
// block sign-in from the same IP.
func TestCriticalRateLimitScopesDoNotShareBudget(t *testing.T) {
	previousEnable, previousGlobal, previousRedis := common.CriticalRateLimitEnable, common.GlobalApiRateLimitEnable, common.RedisEnabled
	common.CriticalRateLimitEnable, common.GlobalApiRateLimitEnable, common.RedisEnabled = true, false, false
	t.Cleanup(func() {
		common.CriticalRateLimitEnable, common.GlobalApiRateLimitEnable, common.RedisEnabled = previousEnable, previousGlobal, previousRedis
	})
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetApiRouter(engine)
	send := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		request.RemoteAddr = "198.51.100.74:4321"
		request.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(recorder, request)
		return recorder
	}

	for range common.CriticalRateLimitNum {
		send("/api/user/reset")
	}
	rejected := send("/api/user/reset")
	require.Equal(t, http.StatusTooManyRequests, rejected.Code)
	retryAfter, err := strconv.ParseInt(rejected.Header().Get("Retry-After"), 10, 64)
	require.NoError(t, err)
	assert.Positive(t, retryAfter)
	assert.LessOrEqual(t, retryAfter, common.CriticalRateLimitDuration)

	for range common.CriticalRateLimitNum {
		require.NotEqual(t, http.StatusTooManyRequests, send("/api/user/login").Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, send("/api/user/login").Code)
}

// Management routes cap request bodies at MAX_REQUEST_BODY_MB before any
// handler decodes them.
func TestApiRoutesRejectOversizedBodies(t *testing.T) {
	previousMaxMB := constant.MaxRequestBodyMB
	constant.MaxRequestBodyMB = 1
	t.Cleanup(func() { constant.MaxRequestBodyMB = previousMaxMB })
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetApiRouter(engine)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(`{"username":"`+strings.Repeat("a", 2<<20)+`"}`))
	request.RemoteAddr = "198.51.100.75:4321"
	request.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusRequestEntityTooLarge, recorder.Code)
}
