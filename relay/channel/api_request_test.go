package channel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTaskAPIRequestInheritsClientCancellation(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	requestContext, cancel := context.WithCancel(context.Background())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(requestContext)

	upstream, err := newTaskAPIRequest(c, "https://provider.example/tasks", nil)
	require.NoError(t, err)
	cancel()

	require.ErrorIs(t, upstream.Context().Err(), context.Canceled)
}

func TestProcessHeaderOverride_ChannelTestSkipsPassthroughRules(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: true,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"*": "",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Empty(t, headers)
}

func TestProcessHeaderOverride_ChannelTestSkipsClientHeaderPlaceholder(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: true,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Upstream-Trace": "{client_header:X-Trace-Id}",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	_, ok := headers["x-upstream-trace"]
	require.False(t, ok)
}

func TestProcessHeaderOverride_NonTestKeepsClientHeaderPlaceholder(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Upstream-Trace": "{client_header:X-Trace-Id}",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "trace-123", headers["x-upstream-trace"])
}

func TestProcessHeaderOverride_RuntimeOverrideIsFinalHeaderMap(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	info := &relaycommon.RelayInfo{
		IsChannelTest:             false,
		UseRuntimeHeadersOverride: true,
		RuntimeHeadersOverride: map[string]any{
			"x-static":  "runtime-value",
			"x-runtime": "runtime-only",
		},
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Static": "legacy-value",
				"X-Legacy": "legacy-only",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "runtime-value", headers["x-static"])
	require.Equal(t, "runtime-only", headers["x-runtime"])
	_, exists := headers["x-legacy"]
	require.False(t, exists)
}

func TestProcessHeaderOverride_PassthroughSkipsAcceptEncoding(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")
	ctx.Request.Header.Set("Accept-Encoding", "gzip")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"*": "",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "trace-123", headers["x-trace-id"])

	_, hasAcceptEncoding := headers["accept-encoding"]
	require.False(t, hasAcceptEncoding)
}

func TestProcessHeaderOverride_PassthroughSkipsGatewayKeyHeaders(t *testing.T) {
	t.Parallel()

	for _, override := range []map[string]any{{"*": ""}, {"re:.*": ""}} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/realtime", nil)
		ctx.Request.Header.Set("X-Trace-Id", "trace-123")
		ctx.Request.Header.Set("Authorization", "Bearer sk-USERGATEWAYKEY")
		ctx.Request.Header.Set("X-Api-Key", "sk-USERGATEWAYKEY")
		ctx.Request.Header.Set("X-Goog-Api-Key", "sk-USERGATEWAYKEY")
		ctx.Request.Header.Set("Mj-Api-Secret", "sk-USERGATEWAYKEY")
		ctx.Request.Header.Set("Sec-WebSocket-Protocol", "realtime, openai-insecure-api-key.sk-USERGATEWAYKEY")

		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{HeadersOverride: override},
		}

		headers, err := processHeaderOverride(info, ctx)
		require.NoError(t, err)
		assert.Equal(t, "trace-123", headers["x-trace-id"])
		for name, value := range headers {
			assert.NotContains(t, value, "USERGATEWAYKEY", "header %s forwarded the client's gateway key", name)
		}
	}
}

// A rule that names a header carrying the client's gateway credentials, a
// {client_header:...} placeholder or a parameter override that copies, syncs
// or tests it, forwards nothing of it upstream, in the headers or the body,
// also when the request has no token key (the playground's console session).
func TestProcessHeaderOverride_ExplicitRulesSkipGatewayKey(t *testing.T) {
	t.Parallel()

	clientHeaders := map[string]string{
		"Authorization": "Bearer sk-USERGATEWAYKEY-7",
		"Cookie":        "session=CONSOLESESSIONSECRET",
		"X-Api-Key":     "sk-USERGATEWAYKEY-7",
		"X-Mirror":      "copy of sk-USERGATEWAYKEY-7",
		"X-Trace-Id":    "trace-123",
	}
	newContext := func() *gin.Context {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		for name, value := range clientHeaders {
			ctx.Request.Header.Set(name, value)
		}
		return ctx
	}

	for _, tokenKey := range []string{"USERGATEWAYKEY", ""} {
		placeholders := &relaycommon.RelayInfo{
			TokenKey: tokenKey,
			ChannelMeta: &relaycommon.ChannelMeta{HeadersOverride: map[string]any{
				"X-Forwarded-Key":    "{client_header:Authorization}",
				"X-Forwarded-Cookie": "{client_header:Cookie}",
				"X-Forwarded-Api":    "{client_header:x-api-key}",
				"X-Trace-Id":         "{client_header:X-Trace-Id}",
				"Authorization":      "Bearer {api_key}",
			}, ApiKey: "channel-key"},
		}
		headers, err := processHeaderOverride(placeholders, newContext())
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"x-trace-id": "trace-123", "authorization": "Bearer channel-key"}, headers, "token key %q", tokenKey)
	}

	copies := &relaycommon.RelayInfo{
		TokenKey:       "USERGATEWAYKEY",
		RequestHeaders: clientHeaders,
		ChannelMeta: &relaycommon.ChannelMeta{ParamOverride: map[string]any{"operations": []any{
			map[string]any{"mode": "copy_header", "from": "Authorization", "to": "X-Upstream-Auth"},
			map[string]any{"mode": "pass_headers", "value": []any{"Authorization", "Cookie", "X-Mirror", "X-Trace-Id"}},
			map[string]any{"mode": "sync_fields", "from": "header:Authorization", "to": "json:metadata.auth"},
			map[string]any{"mode": "sync_fields", "from": "header:Cookie", "to": "json:metadata.cookie"},
			map[string]any{"mode": "sync_fields", "from": "header:X-Mirror", "to": "json:metadata.mirror"},
			map[string]any{"mode": "sync_fields", "from": "header:X-Trace-Id", "to": "json:metadata.trace"},
			map[string]any{"mode": "set", "path": "metadata.probe", "value": "matched", "conditions": []any{
				map[string]any{"path": "request_headers.authorization", "mode": "prefix", "value": "Bearer sk-U"},
			}},
		}}},
	}
	body, err := relaycommon.ApplyParamOverrideWithRelayInfo([]byte(`{"model":"gpt-4.1"}`), copies)
	require.NoError(t, err)
	assert.JSONEq(t, `{"model":"gpt-4.1","metadata":{"trace":"trace-123"}}`, string(body))
	headers, err := processHeaderOverride(copies, newContext())
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"x-trace-id": "trace-123"}, headers)
	assert.Equal(t, "Bearer sk-USERGATEWAYKEY-7", copies.RequestHeaders["Authorization"], "billing expressions still read the client's headers")

	// A request path that still carries the key (the Gemini "?key=" form)
	// keeps its path for rules but not the query with the key.
	pathProbe := func(requestPath string) string {
		info := &relaycommon.RelayInfo{
			TokenKey:       "USERGATEWAYKEY",
			RequestURLPath: requestPath,
			ChannelMeta: &relaycommon.ChannelMeta{ParamOverride: map[string]any{"operations": []any{
				map[string]any{"mode": "set", "path": "metadata.key_probe", "value": "matched", "conditions": []any{
					map[string]any{"path": "request_path", "mode": "contains", "value": "key=sk-USERG"},
				}},
				map[string]any{"mode": "set", "path": "metadata.route", "value": "gemini", "conditions": []any{
					map[string]any{"path": "request_path", "mode": "contains", "value": ":generateContent"},
				}},
			}}},
		}
		body, err := relaycommon.ApplyParamOverrideWithRelayInfo([]byte(`{"model":"x"}`), info)
		require.NoError(t, err)
		return string(body)
	}
	assert.JSONEq(t, `{"model":"x","metadata":{"route":"gemini"}}`,
		pathProbe("/v1beta/models/gemini-2.5-pro:generateContent?key=sk-USERGATEWAYKEY&alt=sse"))
	assert.JSONEq(t, `{"model":"x"}`, pathProbe("/v1beta/models/sk-USERGATEWAYKEY:generateContent"))
}

func TestProcessHeaderOverride_PassHeadersTemplateSetsRuntimeHeaders(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	ctx.Request.Header.Set("Originator", "Codex CLI")
	ctx.Request.Header.Set("Session_id", "sess-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		RequestHeaders: map[string]string{
			"Originator": "Codex CLI",
			"Session_id": "sess-123",
		},
		ChannelMeta: &relaycommon.ChannelMeta{
			ParamOverride: map[string]any{
				"operations": []any{
					map[string]any{
						"mode":  "pass_headers",
						"value": []any{"Originator", "Session_id", "X-Codex-Beta-Features"},
					},
				},
			},
			HeadersOverride: map[string]any{
				"X-Static": "legacy-value",
			},
		},
	}

	_, err := relaycommon.ApplyParamOverrideWithRelayInfo([]byte(`{"model":"gpt-4.1"}`), info)
	require.NoError(t, err)
	require.True(t, info.UseRuntimeHeadersOverride)
	require.Equal(t, "Codex CLI", info.RuntimeHeadersOverride["originator"])
	require.Equal(t, "sess-123", info.RuntimeHeadersOverride["session_id"])
	_, exists := info.RuntimeHeadersOverride["x-codex-beta-features"]
	require.False(t, exists)
	require.Equal(t, "legacy-value", info.RuntimeHeadersOverride["x-static"])

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "Codex CLI", headers["originator"])
	require.Equal(t, "sess-123", headers["session_id"])
	_, exists = headers["x-codex-beta-features"]
	require.False(t, exists)

	upstreamReq := httptest.NewRequest(http.MethodPost, "https://example.com/v1/responses", nil)
	applyHeaderOverrideToRequest(upstreamReq, headers)
	require.Equal(t, "Codex CLI", upstreamReq.Header.Get("Originator"))
	require.Equal(t, "sess-123", upstreamReq.Header.Get("Session_id"))
	require.Empty(t, upstreamReq.Header.Get("X-Codex-Beta-Features"))
}

// header() billing rules read RequestHeaders, so every path that forwards a
// client header must send that same value, also for a header sent on several
// lines.
func TestProcessHeaderOverride_RepeatedClientHeaderForwardsBilledValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	copyHeader := map[string]any{"operations": []any{map[string]any{"mode": "copy_header", "from": "X-Priority", "to": "X-Upstream-Priority"}}}
	passHeaders := map[string]any{"operations": []any{map[string]any{"mode": "pass_headers", "value": []any{"X-Priority"}}}}
	for _, tc := range []struct {
		name           string
		headerOverride map[string]any
		paramOverride  map[string]any
		upstreamHeader string
	}{
		{name: "passthrough all", headerOverride: map[string]any{"*": ""}, upstreamHeader: "X-Priority"},
		{name: "passthrough regex", headerOverride: map[string]any{"re:(?i)^x-priority$": ""}, upstreamHeader: "X-Priority"},
		{name: "client_header placeholder", headerOverride: map[string]any{"X-Upstream-Priority": "{client_header:X-Priority}"}, upstreamHeader: "X-Upstream-Priority"},
		{name: "param override pass_headers", paramOverride: passHeaders, upstreamHeader: "X-Priority"},
		{name: "param override copy_header", paramOverride: copyHeader, upstreamHeader: "X-Upstream-Priority"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			ctx.Request.Header.Add("X-Priority", "high")
			ctx.Request.Header.Add("X-Priority", "low")
			info := relaycommon.GenRelayInfoOpenAI(ctx, &dto.GeneralOpenAIRequest{})
			require.Equal(t, "high,low", info.RequestHeaders["X-Priority"])
			info.ChannelMeta = &relaycommon.ChannelMeta{HeadersOverride: tc.headerOverride, ParamOverride: tc.paramOverride}
			if tc.paramOverride != nil {
				_, err := relaycommon.ApplyParamOverrideWithRelayInfo([]byte(`{"model":"gpt-4.1"}`), info)
				require.NoError(t, err)
			}

			headers, err := processHeaderOverride(info, ctx)
			require.NoError(t, err)
			upstreamReq := httptest.NewRequest(http.MethodPost, "https://example.com/v1/chat/completions", nil)
			applyHeaderOverrideToRequest(upstreamReq, headers)
			assert.Equal(t, []string{info.RequestHeaders["X-Priority"]}, upstreamReq.Header.Values(tc.upstreamHeader))
		})
	}
}

func TestToWebSocketURL(t *testing.T) {
	for input, want := range map[string]string{
		"https://api.openai.com/v1/responses":             "wss://api.openai.com/v1/responses",
		"http://127.0.0.1:3000/v1/responses":              "ws://127.0.0.1:3000/v1/responses",
		"wss://chatgpt.com/backend-api/codex/responses":   "wss://chatgpt.com/backend-api/codex/responses",
		"ws://127.0.0.1:3000/backend-api/codex/responses": "ws://127.0.0.1:3000/backend-api/codex/responses",
	} {
		assert.Equal(t, want, toWebSocketURL(input), input)
	}
}
