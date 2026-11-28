package middleware

import "github.com/gin-gonic/gin"

// SecurityHeaders sets baseline response headers for every route: no MIME
// sniffing, no framing by other sites (clickjacking of the console), and no
// full URLs in cross-origin Referer headers. Handlers that need stricter values
// set them afterwards and override these.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.Writer.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "SAMEORIGIN")
		header.Set("Content-Security-Policy", "frame-ancestors 'self'")
		header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Next()
	}
}
