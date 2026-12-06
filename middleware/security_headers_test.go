package middleware

import (
	"crypto/sha256"
	"encoding/base64"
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

// The console runs only its own scripts, the inline scripts of the served
// index page and the external scripts that page names (the configured
// analytics), plus the Turnstile widget it loads on demand.
func TestFrontendContentSecurityPolicyAllowsOnlyTheIndexPageScripts(t *testing.T) {
	inline := "\n      ;(function () { document.documentElement.classList.add('dark') })()\n    "
	sum := sha256.Sum256([]byte(inline))
	inlineHash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	page := `<!doctype html><html><head><script>` + inline + `</script>` +
		`<script defer src="https://umami.example.com:8443/script.js" data-website-id="site"></script>` +
		`<script async src="https://www.googletagmanager.com/gtag/js?id=G-1"></script>` +
		`<script async src="//cdn.example.org/a.js"></script>` +
		`<script src="https://bad host/x.js; script-src *"></script>` +
		`<SCRIPT defer src="/static/js/index.js"></SCRIPT></head><body></body></html>`

	assert.Equal(t, "script-src 'self' https://challenges.cloudflare.com "+inlineHash+
		" https://umami.example.com:8443 https://www.googletagmanager.com cdn.example.org; object-src 'none'; base-uri 'self'; frame-ancestors 'self'",
		FrontendContentSecurityPolicy([]byte(page)))
	assert.Equal(t, "script-src 'self' https://challenges.cloudflare.com; object-src 'none'; base-uri 'self'; frame-ancestors 'self'",
		FrontendContentSecurityPolicy([]byte("dashboard")))
}
