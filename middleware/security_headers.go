package middleware

import (
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
)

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

var (
	indexScriptPattern    = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	indexScriptSrcPattern = regexp.MustCompile(`(?i)\bsrc\s*=\s*["']([^"']+)["']`)
	scriptHostPattern     = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]+)?$`)
)

// turnstileScriptOrigin serves the Turnstile widget the console loads on
// demand.
const turnstileScriptOrigin = "https://challenges.cloudflare.com"

// FrontendContentSecurityPolicy is the policy of the console pages. Scripts
// run only from the console's origin, the inline scripts of indexPage (by
// hash), the origins of indexPage's external scripts (the configured
// analytics) and Turnstile, so a markup injection cannot run script in the
// origin that holds the console's credentials.
func FrontendContentSecurityPolicy(indexPage []byte) string {
	sources := []string{"'self'", turnstileScriptOrigin}
	for _, script := range indexScriptPattern.FindAllSubmatch(indexPage, -1) {
		source := ""
		if src := indexScriptSrcPattern.FindSubmatch(script[1]); src == nil {
			sum := sha256.Sum256(script[2])
			source = "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		} else if u, err := url.Parse(string(src[1])); err == nil && scriptHostPattern.MatchString(u.Host) {
			switch u.Scheme {
			case "http", "https":
				source = u.Scheme + "://" + u.Host
			case "":
				source = u.Host
			}
		}
		if source != "" && !slices.Contains(sources, source) {
			sources = append(sources, source)
		}
	}
	return "script-src " + strings.Join(sources, " ") + "; object-src 'none'; base-uri 'self'; frame-ancestors 'self'"
}
