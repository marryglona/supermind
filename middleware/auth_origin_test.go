package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/setting/operation_setting"
	"github.com/SuperMind/supermind/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func runOriginGuardRequest(t *testing.T, origin, referer string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/user/auth/refresh", SessionCookieOriginGuard(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodPost, "https://panel.example.com/api/user/auth/refresh", nil)
	request.Host = "panel.example.com"
	request.Header.Set("Origin", origin)
	if origin == "" {
		request.Header.Del("Origin")
	}
	if referer != "" {
		request.Header.Set("Referer", referer)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestSessionCookieOriginGuard(t *testing.T) {
	previousSecure := common.SessionCookieSecure
	previousTrustedURLs := common.SessionCookieTrustedURLs
	common.SessionCookieSecure = true
	common.SessionCookieTrustedURLs = []string{"https://trusted.example.com"}
	t.Cleanup(func() {
		common.SessionCookieSecure = previousSecure
		common.SessionCookieTrustedURLs = previousTrustedURLs
	})

	tests := []struct {
		name     string
		origin   string
		referer  string
		expected int
	}{
		{name: "same origin", origin: "https://panel.example.com", expected: http.StatusNoContent},
		{name: "trusted exact origin", origin: "https://trusted.example.com", expected: http.StatusNoContent},
		{name: "referer fallback", referer: "https://panel.example.com/profile", expected: http.StatusNoContent},
		{name: "missing both", expected: http.StatusForbidden},
		{name: "null origin", origin: "null", expected: http.StatusForbidden},
		{name: "suffix attack", origin: "https://trusted.example.com.evil.test", expected: http.StatusForbidden},
		{name: "scheme mismatch", origin: "http://panel.example.com", expected: http.StatusForbidden},
		{name: "path in origin", origin: "https://panel.example.com/profile", expected: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := runOriginGuardRequest(t, test.origin, test.referer)
			assert.Equal(t, test.expected, response.Code)
			assert.Empty(t, response.Header().Get("Access-Control-Allow-Origin"))
		})
	}
}

func TestSessionCookieOriginGuardDevelopmentCompatibility(t *testing.T) {
	previousSecure := common.SessionCookieSecure
	previousTrustedURLs := common.SessionCookieTrustedURLs
	t.Cleanup(func() {
		common.SessionCookieSecure = previousSecure
		common.SessionCookieTrustedURLs = previousTrustedURLs
	})
	common.SessionCookieTrustedURLs = nil

	tests := []struct {
		name     string
		secure   bool
		origin   string
		expected int
	}{
		{name: "insecure mode allows mismatched development origins", origin: "http://localhost:3001", expected: http.StatusNoContent},
		{name: "insecure mode allows missing origin", expected: http.StatusNoContent},
		{name: "secure mode rejects mismatched development origins", secure: true, origin: "http://localhost:3001", expected: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			common.SessionCookieSecure = test.secure

			gin.SetMode(gin.TestMode)
			router := gin.New()
			router.POST("/api/user/auth/refresh", SessionCookieOriginGuard(), func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodPost, "http://localhost:3000/api/user/auth/refresh", nil)
			request.Host = "localhost:3000"
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			assert.Equal(t, test.expected, response.Code)
			assert.Empty(t, response.Header().Get("Access-Control-Allow-Origin"))
		})
	}
}

func TestSessionCookieOriginGuardDoesNotTrustForwardedProtoFromClient(t *testing.T) {
	previousSecure := common.SessionCookieSecure
	previousTrustedURLs := common.SessionCookieTrustedURLs
	common.SessionCookieSecure = true
	common.SessionCookieTrustedURLs = nil
	t.Cleanup(func() {
		common.SessionCookieSecure = previousSecure
		common.SessionCookieTrustedURLs = previousTrustedURLs
	})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/user/auth/refresh", SessionCookieOriginGuard(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/user/auth/refresh", nil)
	request.Host = "panel.example.com"
	request.Header.Set("Origin", "https://panel.example.com")
	request.Header.Set("X-Forwarded-Proto", "https")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	assert.Equal(t, http.StatusForbidden, response.Code)
}

// A DNS-rebinding page reaches a loopback-only server under its own host
// name. With ALLOWED_HOSTS set, only the listed names and the host names of
// the Server Address and payment callback address settings are served,
// whatever the port and letter case. The settings are read per request, so a
// changed Server Address applies without a restart.
func TestAllowedHostsRefusesOtherHostNames(t *testing.T) {
	gin.SetMode(gin.TestMode)
	serverAddress, callbackAddress := system_setting.ServerAddress, operation_setting.CustomCallbackAddress
	t.Cleanup(func() {
		system_setting.ServerAddress, operation_setting.CustomCallbackAddress = serverAddress, callbackAddress
	})
	t.Setenv("ALLOWED_HOSTS", " 127.0.0.1, localhost ")
	router := gin.New()
	router.Use(AllowedHosts())
	router.GET("/api/status", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	serve := func(host string) int {
		request := httptest.NewRequest(http.MethodGet, "/api/status", nil)
		request.Host = host
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response.Code
	}

	cases := []struct {
		name            string
		serverAddress   string
		callbackAddress string
		served          map[string]int
	}{
		{
			name:          "loopback names only",
			serverAddress: "http://localhost:3000",
			served: map[string]int{
				"127.0.0.1:3000":           http.StatusNoContent,
				"LOCALHOST:3000":           http.StatusNoContent,
				"localhost":                http.StatusNoContent,
				"rebind.evil.example:3000": http.StatusMisdirectedRequest,
				"127.0.0.1.nip.io:3000":    http.StatusMisdirectedRequest,
				"[::1]:3000":               http.StatusMisdirectedRequest,
				"":                         http.StatusMisdirectedRequest,
			},
		},
		{
			name:            "server address and payment callback hosts",
			serverAddress:   " https://Gateway.Tunnel.example/ ",
			callbackAddress: "https://pay-callback.example:8443",
			served: map[string]int{
				"gateway.tunnel.example":      http.StatusNoContent,
				"supermind.test:3000":         http.StatusMisdirectedRequest,
				"pay-callback.example":        http.StatusNoContent,
				"127.0.0.1:3000":              http.StatusNoContent,
				"rebind.evil.example:3000":    http.StatusMisdirectedRequest,
				"tunnel.example":              http.StatusMisdirectedRequest,
				"gateway.tunnel.example.evil": http.StatusMisdirectedRequest,
			},
		},
		{
			name:          "hosts-file alias",
			serverAddress: "http://supermind.test:3000",
			served: map[string]int{
				"supermind.test:3000":    http.StatusNoContent,
				"gateway.tunnel.example": http.StatusMisdirectedRequest,
				"pay-callback.example":   http.StatusMisdirectedRequest,
				"localhost:3000":         http.StatusNoContent,
			},
		},
		{
			name:          "unusable server address adds nothing",
			serverAddress: "not a url",
			served: map[string]int{
				"localhost:3000": http.StatusNoContent,
				"":               http.StatusMisdirectedRequest,
				"not a url":      http.StatusMisdirectedRequest,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			system_setting.ServerAddress, operation_setting.CustomCallbackAddress = tc.serverAddress, tc.callbackAddress
			served := map[string]int{}
			for host := range tc.served {
				served[host] = serve(host)
			}
			assert.Equal(t, tc.served, served)
		})
	}

	t.Setenv("ALLOWED_HOSTS", "")
	unrestricted := gin.New()
	unrestricted.Use(AllowedHosts())
	unrestricted.GET("/api/status", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	request := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	request.Host = "rebind.evil.example:3000"
	response := httptest.NewRecorder()
	unrestricted.ServeHTTP(response, request)
	assert.Equal(t, http.StatusNoContent, response.Code, "unset serves every host")
}
