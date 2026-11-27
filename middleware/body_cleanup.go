package middleware

import (
	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/service"
	"github.com/gin-gonic/gin"
)

// BodyStorageCleanup cleans request-body storage.
// Clean disk and memory caches after request processing.
func BodyStorageCleanup() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			// Clean up storage after the request finishes.
			common.CleanupBodyStorage(c)

			// Remove file caches, including files downloaded from URLs.
			service.CleanupFileSources(c)
		}()
		c.Next()
	}
}
