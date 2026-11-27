package coze

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newCozeTestContext(t *testing.T, requestContext context.Context) *gin.Context {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequestWithContext(requestContext, http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"messages":[{"role":"user","content":"hello"}]}`))
	return c
}

func newCozeTestInfo(baseURL string) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl: baseURL,
			ApiKey:         "test-key",
		},
	}
}

func TestDoRequestNonStreamParsesCreateResponseAndClosesBody(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		switch r.URL.Path {
		case "/v3/chat":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"code":0,"data":{"conversation_id":"conv-1","id":"chat-1"}}`))
		case "/v3/chat/retrieve":
			_, _ = w.Write([]byte(`{"code":0,"data":{"status":"completed","usage":{"token_count":3,"input_count":2,"output_count":1}}}`))
		case "/v3/chat/message/list":
			_, _ = w.Write([]byte(`{"code":0,"data":[{"type":"answer","content":"hello","created_at":123}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	c := newCozeTestContext(t, context.Background())
	info := newCozeTestInfo(server.URL)
	info.IsStream = false
	resp, err := (&Adaptor{}).DoRequest(c, info, strings.NewReader(`{"bot_id":"bot-1"}`))

	require.NoError(t, err)
	messageResponse, ok := resp.(*http.Response)
	require.True(t, ok)
	assert.Equal(t, "/v3/chat/message/list", messageResponse.Request.URL.Path)
	assert.Equal(t, []string{"/v3/chat", "/v3/chat/retrieve", "/v3/chat/message/list"}, requests)

	usage, responseErr := (&Adaptor{}).DoResponse(c, messageResponse, info)
	require.Nil(t, responseErr)
	assert.Equal(t, &dto.Usage{PromptTokens: 2, CompletionTokens: 1, TotalTokens: 3}, usage)
}

func TestDoRequestNonStreamReturnsCreateHTTPErrorAndClosesBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v3/chat", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":401,"msg":"invalid token"}`))
	}))
	defer server.Close()

	c := newCozeTestContext(t, context.Background())
	_, err := (&Adaptor{}).DoRequest(c, newCozeTestInfo(server.URL), strings.NewReader(`{}`))

	require.Error(t, err)
	assert.ErrorContains(t, err, "invalid token")
	assert.ErrorContains(t, err, "401")
}

func TestDoRequestNonStreamRejectsMalformedCreateResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"code":`)
	}))
	defer server.Close()

	c := newCozeTestContext(t, context.Background())
	_, err := (&Adaptor{}).DoRequest(c, newCozeTestInfo(server.URL), strings.NewReader(`{}`))

	require.Error(t, err)
	assert.ErrorContains(t, err, "parse create chat response")
}

func TestDoRequestNonStreamReturnsTerminalChatError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v3/chat":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"conversation_id":"conv-1","id":"chat-1"}}`)
		case "/v3/chat/retrieve":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"status":"failed","last_error":{"message":"model unavailable"}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	c := newCozeTestContext(t, context.Background())
	_, err := (&Adaptor{}).DoRequest(c, newCozeTestInfo(server.URL), strings.NewReader(`{}`))

	require.Error(t, err)
	assert.ErrorContains(t, err, "chat status: failed")
	assert.ErrorContains(t, err, "model unavailable")
}

func TestDoRequestNonStreamPollingHonorsCancellation(t *testing.T) {
	requestContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v3/chat":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"conversation_id":"conv-1","id":"chat-1"}}`)
		case "/v3/chat/retrieve":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"status":"in_progress"}}`)
			cancel()
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	c := newCozeTestContext(t, requestContext)

	_, err := (&Adaptor{}).DoRequest(c, newCozeTestInfo(server.URL), strings.NewReader(`{}`))

	require.ErrorIs(t, err, context.Canceled)
}
