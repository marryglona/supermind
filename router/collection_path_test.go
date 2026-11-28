package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestCollectionRootsAnswerWithoutTrailingSlashRedirect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	tokens := engine.Group("/api/token")
	tokens.GET("/", func(c *gin.Context) { c.String(http.StatusOK, "list "+c.FullPath()) })
	tokens.POST("/", func(c *gin.Context) { c.String(http.StatusOK, "create "+c.FullPath()) })
	tokens.GET("/:id", func(c *gin.Context) { c.String(http.StatusOK, "one") })
	engine.GET("/api/status", func(c *gin.Context) { c.String(http.StatusOK, "status") })
	handler := CollectionPathHandler(engine)
	serve := func(method, path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(`{}`)))
		return recorder
	}

	list := serve(http.MethodGet, "/api/token?p=1")
	assert.Equal(t, http.StatusOK, list.Code)
	assert.Equal(t, "list /api/token/", list.Body.String())
	create := serve(http.MethodPost, "/api/token")
	assert.Equal(t, http.StatusOK, create.Code)
	assert.Equal(t, "create /api/token/", create.Body.String())
	assert.Equal(t, "one", serve(http.MethodGet, "/api/token/5").Body.String())
	assert.Equal(t, "status", serve(http.MethodGet, "/api/status").Body.String())
	assert.Equal(t, http.StatusNotFound, serve(http.MethodDelete, "/api/token").Code)
}
