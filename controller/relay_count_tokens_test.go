package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/i18n"
	"github.com/SuperMind/supermind/service"
	"github.com/SuperMind/supermind/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCountClaudeTokensReturnsInputTokensWhenRelayCountingDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalCountToken := constant.CountToken
	constant.CountToken = false
	t.Cleanup(func() {
		constant.CountToken = originalCountToken
	})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/v1/messages/count_tokens?beta=true",
		strings.NewReader(`{
			"model":"gemini-3.6-flash",
			"messages":[{"role":"user","content":"count this prompt"}],
			"tools":[{"name":"lookup","description":"Look up a value","input_schema":{"type":"object","properties":{"query":{"type":"string"}}}}]
		}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(ctx, constant.ContextKeyOriginalModel, "gemini-3.6-flash")

	CountClaudeTokens(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		InputTokens int `json:"input_tokens"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.Positive(t, response.InputTokens)
}

func TestCountClaudeTokensRejectsMissingMessages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/v1/messages/count_tokens",
		strings.NewReader(`{"model":"gemini-3.6-flash"}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	CountClaudeTokens(ctx)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	var response struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.Equal(t, "error", response.Type)
	assert.Equal(t, "invalid_request_error", response.Error.Type)
	assert.Contains(t, response.Error.Message, "messages")
}

// A request over the remote media limit is the client's error on the
// count_tokens endpoint as on the relay, not a gateway failure.
func TestCountClaudeTokensRejectsTooManyRemoteMediaURLs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	fetchSetting := system_setting.GetFetchSetting()
	originalFetchSetting := *fetchSetting
	originalGetMediaToken, originalGetMediaTokenNotStream := constant.GetMediaToken, constant.GetMediaTokenNotStream
	originalMaxFileDownloadMB := constant.MaxFileDownloadMB
	t.Cleanup(func() {
		*fetchSetting = originalFetchSetting
		constant.GetMediaToken, constant.GetMediaTokenNotStream = originalGetMediaToken, originalGetMediaTokenNotStream
		constant.MaxFileDownloadMB = originalMaxFileDownloadMB
		service.InitHttpClient()
	})
	fetchSetting.EnableSSRFProtection = false
	constant.GetMediaToken, constant.GetMediaTokenNotStream = true, true
	constant.MaxFileDownloadMB = 1
	service.InitHttpClient()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("not really a png"))
	}))
	t.Cleanup(server.Close)

	images := make([]string, 0, 101)
	for i := range 101 {
		images = append(images, fmt.Sprintf(`{"type":"image","source":{"type":"url","url":"%s/%d.png"}}`, server.URL, i))
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", strings.NewReader(
		`{"model":"claude-test","messages":[{"role":"user","content":[`+strings.Join(images, ",")+`]}]}`,
	))
	ctx.Request.Header.Set("Content-Type", "application/json")
	t.Cleanup(func() { service.CleanupFileSources(ctx) })

	CountClaudeTokens(ctx)

	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	var response struct {
		Error struct {
			Type string `json:"type"`
		} `json:"error"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.Equal(t, "invalid_request_error", response.Error.Type)
}
