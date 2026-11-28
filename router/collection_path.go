package router

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// CollectionPathHandler serves collection roots registered with a trailing
// slash (for example "/api/token/") when a client requests them without it.
// Gin would otherwise answer with a 301/307 redirect, doubling every such
// request; a reverse proxy that rewrites paths can also send the redirect to
// the wrong place. The route keeps its registered path, so route-keyed
// permissions still apply. Only routes registered before the call are known.
func CollectionPathHandler(engine *gin.Engine) http.Handler {
	registered := map[string]bool{}
	for _, route := range engine.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path != "" && !strings.HasSuffix(path, "/") &&
			!registered[r.Method+" "+path] && registered[r.Method+" "+path+"/"] {
			r.URL.Path = path + "/"
			if r.URL.RawPath != "" {
				r.URL.RawPath += "/"
			}
		}
		engine.ServeHTTP(w, r)
	})
}
