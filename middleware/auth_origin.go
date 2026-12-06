package middleware

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/setting/operation_setting"
	"github.com/SuperMind/supermind/setting/system_setting"
	"github.com/gin-gonic/gin"
)

// SessionCookieOriginGuard protects cookie-authenticated refresh/logout
// endpoints when secure cookie mode is enabled. In insecure local development
// mode it preserves the legacy behavior and intentionally performs no Origin
// validation. It never adds CORS response headers and must not be installed on
// relay routes.
func SessionCookieOriginGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !common.SessionCookieSecure {
			c.Next()
			return
		}
		origin, ok := RequestBrowserOrigin(c.Request)
		if !ok || !isAllowedSessionOrigin(c.Request, origin) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"code":    "AUTH_ORIGIN_FORBIDDEN",
				"message": "request origin is not allowed",
			})
			return
		}
		c.Next()
	}
}

// RequestBrowserOrigin returns the normalized origin a browser request names in
// its single Origin header, or else in its Referer.
func RequestBrowserOrigin(request *http.Request) (string, bool) {
	originValues := request.Header.Values("Origin")
	if len(originValues) > 1 {
		return "", false
	}
	if len(originValues) == 1 {
		if strings.Contains(originValues[0], ",") {
			return "", false
		}
		origin, err := common.NormalizeOrigin(originValues[0])
		return origin, err == nil
	}
	refererValues := request.Header.Values("Referer")
	if len(refererValues) != 1 {
		return "", false
	}
	referer, err := url.Parse(strings.TrimSpace(refererValues[0]))
	if err != nil || referer.Scheme == "" || referer.Host == "" || referer.User != nil {
		return "", false
	}
	origin, err := common.NormalizeOrigin(referer.Scheme + "://" + referer.Host)
	return origin, err == nil
}

func isAllowedSessionOrigin(request *http.Request, origin string) bool {
	requestScheme := "http"
	if request.TLS != nil {
		requestScheme = "https"
	}
	requestOrigin, err := common.NormalizeOrigin(requestScheme + "://" + request.Host)
	if err == nil && subtle.ConstantTimeCompare([]byte(origin), []byte(requestOrigin)) == 1 {
		return true
	}
	for _, trustedOrigin := range common.SessionCookieTrustedURLs {
		if subtle.ConstantTimeCompare([]byte(origin), []byte(trustedOrigin)) == 1 {
			return true
		}
	}
	return false
}

// SameSiteRequest refuses state-changing browser requests that another site
// sends, such as a form post or a no-cors fetch from a page the user has open
// elsewhere. Browsers mark such requests with Sec-Fetch-Site, or, without it,
// with an Origin whose host differs from the Host header. Requests without
// either header, such as scripts and command-line clients, pass.
func SameSiteRequest() gin.HandlerFunc {
	protection := http.NewCrossOriginProtection()
	return func(c *gin.Context) {
		if err := protection.Check(c.Request); err != nil {
			common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("The request came from another site"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// AllowedHosts refuses requests whose Host header names a host outside
// ALLOWED_HOSTS, a comma-separated list of host names, and outside the host
// names of the Server Address and payment callback address settings. A
// DNS-rebinding page reaches a loopback-only server under its own host name and
// is then same-origin with it, but it cannot choose those settings. The
// settings are read per request, so a changed address applies at once. The
// desktop app sets the list to its loopback names. Unset, every host is served.
func AllowedHosts() gin.HandlerFunc {
	allowed := map[string]bool{}
	for host := range strings.SplitSeq(common.GetEnvOrDefaultString("ALLOWED_HOSTS", ""), ",") {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			allowed[host] = true
		}
	}
	return func(c *gin.Context) {
		if len(allowed) == 0 {
			c.Next()
			return
		}
		host := c.Request.Host
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		}
		host = strings.ToLower(strings.Trim(host, "[]"))
		if allowed[host] {
			c.Next()
			return
		}
		for _, address := range []string{system_setting.ServerAddress, operation_setting.CustomCallbackAddress} {
			configured, err := url.Parse(strings.TrimSpace(address))
			if err == nil && configured.Hostname() != "" && strings.EqualFold(configured.Hostname(), host) {
				c.Next()
				return
			}
		}
		common.ApiErrorStatus(c, http.StatusMisdirectedRequest, common.NewMessage("This server does not serve the requested host"))
		c.Abort()
	}
}
