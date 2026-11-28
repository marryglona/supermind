package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestSecurityHeadersProtectPagesAndLetHandlersTighten(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(SecurityHeaders())
	engine.GET("/page", func(c *gin.Context) { c.Data(http.StatusOK, "text/html", []byte("<html></html>")) })
	engine.GET("/media", func(c *gin.Context) {
		c.Header("Referrer-Policy", "no-referrer")
		c.Status(http.StatusOK)
	})

	page := httptest.NewRecorder()
	engine.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/page", nil))
	assert.Equal(t, "nosniff", page.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "SAMEORIGIN", page.Header().Get("X-Frame-Options"))
	assert.Equal(t, "frame-ancestors 'self'", page.Header().Get("Content-Security-Policy"))
	assert.Equal(t, "strict-origin-when-cross-origin", page.Header().Get("Referrer-Policy"))

	media := httptest.NewRecorder()
	engine.ServeHTTP(media, httptest.NewRequest(http.MethodGet, "/media", nil))
	assert.Equal(t, "no-referrer", media.Header().Get("Referrer-Policy"))
}
