package helper

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/i18n"
	"github.com/SuperMind/supermind/pkg/billingexpr"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveIncomingBillingExprRequestInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{"service_tier":"fast"}`)
	for _, tc := range []struct {
		name      string
		frozen    *billingexpr.RequestInput
		readsBody bool
		wantBody  []byte
	}{
		{name: "param expression reads the body", readsBody: true, wantBody: body},
		{name: "expression without param leaves the body unread"},
		{name: "later param expression reads a body the snapshot skipped", frozen: &billingexpr.RequestInput{}, readsBody: true, wantBody: body},
		{name: "frozen body is kept", frozen: &billingexpr.RequestInput{Body: []byte(`{"service_tier":"flex"}`)}, readsBody: true, wantBody: []byte(`{"service_tier":"flex"}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(ctx) })
			info := &relaycommon.RelayInfo{
				RequestHeaders:      map[string]string{"Content-Type": "application/json"},
				BillingRequestInput: tc.frozen,
			}

			input, err := ResolveIncomingBillingExprRequestInput(ctx, info, tc.readsBody)
			require.NoError(t, err)
			assert.Equal(t, tc.wantBody, input.Body)
			assert.Equal(t, "application/json", input.Headers["Content-Type"])
		})
	}
}

// param() reads the first of two repeated keys while the decoded, forwarded
// request keeps the last, so a body an expression reads must name each key of
// each object once.
func TestResolveIncomingBillingExprRequestInputRepeatedKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	for _, tc := range []struct {
		name      string
		body      string
		readsBody bool
		rejected  bool
	}{
		{name: "nested object repeats a key", body: `{"reasoning":{"effort":"low","effort":"high"}}`, readsBody: true, rejected: true},
		{name: "object in an array repeats a key", body: `{"messages":[{"role":"user","role":"system"}]}`, readsBody: true, rejected: true},
		{name: "escaped spelling repeats a key", body: `{"é":1,"\u00e9":2}`, readsBody: true, rejected: true},
		{name: "sibling objects share key names", body: `{"a":{"x":1},"b":{"x":2},"c":[{"x":1},{"x":2}],"x":3}`, readsBody: true},
		{name: "key text inside strings", body: `{"a":"\",\"a\":","b":"{\"b\":1,\"b\":2}","c\"d":1,"c\"e":2}`, readsBody: true},
		{name: "expression without param does not read the body", body: `{"service_tier":"flex","service_tier":"priority"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader([]byte(tc.body)))
			ctx.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(ctx) })

			input, err := ResolveIncomingBillingExprRequestInput(ctx, &relaycommon.RelayInfo{}, tc.readsBody)
			if tc.rejected {
				var apiErr *types.SuperMindError
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
				assert.Equal(t, types.ErrorCodeInvalidRequest, apiErr.GetErrorCode())
				return
			}
			require.NoError(t, err)
			if tc.readsBody {
				assert.Equal(t, []byte(tc.body), input.Body)
			} else {
				assert.Nil(t, input.Body)
			}
		})
	}
}

// The overlay of the decoded request on the client body must cost time linear
// in the body: deep nesting in a member the DTO keeps as raw JSON, written with
// the whitespace real clients send, and objects with many unknown members once
// took seconds of CPU for a request of about 100 KB.
// Reading the body for param() takes time and memory linear in the body:
// deep nesting, many members and many upper-case names cost no more than
// decoding the request does.
func TestResolveIncomingBillingExprRequestInputIsLinear(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	const depth = 9000
	chain := strings.Repeat("[ ", depth) + strings.Repeat("] ", depth)
	var unknown, upper, upperObjects strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&unknown, `, "x%d": %d`, i, i)
		fmt.Fprintf(&upper, `, "X%d": %d`, i, i)
		if i > 0 {
			upperObjects.WriteString(", ")
		}
		fmt.Fprintf(&upperObjects, `{"A": %d}`, i)
	}
	for _, tc := range []struct {
		name string
		body string
		// maxAlloc bounds what reading allocates; 0 means 12 times the body.
		maxAlloc int
	}{
		// Folding the letter case of a name longer than any field, a table
		// lookup per rune, once cost seconds for a body of 100 MB.
		{name: "one long non-ASCII name", body: `{"model": "m", "messages": [], "service_tier": "flex", "` + strings.Repeat("θ", 1<<20) + `": 1}`, maxAlloc: 1 << 18},
		{name: "deep nesting", body: `{"model": "m", "messages": [], "service_tier": "flex", "metadata": [` + strings.Join([]string{chain, chain, chain, chain}, ", ") + `]}`},
		{name: "many unknown members", body: `{"model": "m", "messages": [], "service_tier": "flex"` + unknown.String() + `}`},
		{name: "many upper-case unknown members", body: `{"model": "m", "messages": [], "service_tier": "flex"` + upper.String() + `}`},
		{name: "many upper-case names in a map", body: `{"model": "m", "messages": [], "service_tier": "flex", "metadata": {"items": [` + upperObjects.String() + `]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tc.body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(ctx) })
			request := &dto.GeneralOpenAIRequest{}
			decodeAlloc := allocatedBy(t, func() { require.NoError(t, common.Unmarshal([]byte(tc.body), &dto.GeneralOpenAIRequest{})) })
			require.NoError(t, common.UnmarshalBodyReusable(ctx, request))

			var input billingexpr.RequestInput
			var err error
			started := time.Now()
			readAlloc := allocatedBy(t, func() {
				input, err = ResolveIncomingBillingExprRequestInput(ctx, &relaycommon.RelayInfo{Request: request}, true)
			})
			elapsed := time.Since(started)
			require.NoError(t, err)
			assert.Less(t, elapsed, 2*time.Second)
			// Reading copies the body and encodes the decoded request; the
			// scan adds a frame per nesting level and a few words per member
			// name of the decoded request. Building a tree of the body cost
			// 50 to 90 times its size.
			maxAlloc := tc.maxAlloc
			if maxAlloc == 0 {
				maxAlloc = 12 * len(tc.body)
			}
			assert.LessOrEqual(t, readAlloc, uint64(maxAlloc), "read allocated %d bytes for a %d-byte body; decoding allocated %d", readAlloc, len(tc.body), decodeAlloc)
			assert.Equal(t, "flex", ojson.GetBytes(input.Body, "service_tier").String())
			assert.Equal(t, "flex", ojson.GetBytes(input.DecodedBody, "service_tier").String())
		})
	}
}

// allocatedBy reports the bytes fn allocates.
func allocatedBy(t *testing.T, fn func()) uint64 {
	t.Helper()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// param() reads what the decoded request forwards and, for members the request
// type does not model, what the client sent. A member name the decoder took
// for a field spelled differently, in letter case or underscores, is rejected;
// names a map keeps as written, and snake_case aliases the request type
// accepts, pass.
func TestResolveIncomingBillingExprRequestInputReadsDecodedRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	chat := func() dto.Request { return &dto.GeneralOpenAIRequest{} }
	claude := func() dto.Request { return &dto.ClaudeRequest{} }
	gemini := func() dto.Request { return &dto.GeminiChatRequest{} }
	const geminiContents = `"contents":[{"role":"user","parts":[{"text":"x"}]}]`
	// Shorter than the names the scan takes as their own fold.
	longName := strings.Repeat("Ab", 60)
	tooLongForAField := strings.Repeat("Ab", 100)
	for _, tc := range []struct {
		name    string
		request func() dto.Request
		body    string
		path    string
		want    string
		wantErr string
	}{
		{name: "unknown member keeps its value", body: `{"model":"m","messages":[],"big":1e400}`, path: "big", want: `1e400`},
		{name: "upper-case unknown member is read as sent", body: `{"model":"m","messages":[],"X_Tier":"gold"}`, path: "X_Tier", want: `"gold"`},
		{name: "tool schema properties differing in case", body: `{"model":"m","messages":[],"tools":[{"type":"function","function":{"name":"f","parameters":{"type":"object","properties":{"ID":{"type":"string"},"id":{"type":"integer"},"user_id":{"type":"string"},"userId":{"type":"string"}}}}}]}`, path: "tools.0.function.parameters.properties.ID.type", want: `"string"`},
		{name: "map key with invalid UTF-8", body: "{\"model\":\"m\",\"messages\":[{\"role\":\"user\",\"content\":{\"a\xff\":1}}],\"metadata\":{\"b\xff\":1}}", path: "model", want: `"m"`},
		{name: "field in upper case", body: `{"model":"m","messages":[],"SERVICE_TIER":"flex"}`, wantErr: "letter case"},
		{name: "field and its case variant", body: `{"model":"m","messages":[],"service_tier":"flex","Service_Tier":"priority"}`, wantErr: "letter case"},
		{name: "nested field in upper case", body: `{"model":"m","messages":[{"ROLE":"user","content":"hi"}]}`, wantErr: "letter case"},
		{name: "camelCase field in lower case", body: `{"model":"m","messages":[],"imageconfig":{"imageSize":"4K"}}`, wantErr: "letter case"},
		{name: "long rejected name is cut", body: `{"model":"m","messages":[],"` + longName + `":1,"` + strings.ToLower(longName) + `":2}`, wantErr: strings.Repeat("ab", 32) + "…"},
		{name: "names longer than any field are read as sent", body: `{"model":"m","messages":[],"` + tooLongForAField + `":1,"` + strings.ToLower(tooLongForAField) + `":2}`, path: strings.ToLower(tooLongForAField), want: `2`},
		{name: "claude thinking type in other case beside its own", request: claude, body: `{"model":"c","max_tokens":1,"messages":[],"thinking":{"type":"enabled","Type":"disabled","budget_tokens":2048}}`, wantErr: "letter case"},
		{name: "claude thinking type in upper case alone", request: claude, body: `{"model":"c","max_tokens":1,"messages":[],"thinking":{"TYPE":"enabled","budget_tokens":2048}}`, wantErr: "letter case"},
		{name: "claude unknown thinking member passes", request: claude, body: `{"model":"c","max_tokens":1,"messages":[],"thinking":{"type":"adaptive","Future_Field":1}}`, path: "thinking.Future_Field", want: `1`},
		{name: "gemini snake_case aliases pass", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"max_output_tokens":100,"thinking_config":{"thinking_budget":1024}}}`, path: "generationConfig.thinkingConfig.thinkingBudget", want: `1024`},
		{name: "gemini alias in mixed case beside the field", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"imageConfig":{"imageSize":"4K"},"Image_Config":{"imageSize":"1K"}}}`, wantErr: "Image_Config"},
		{name: "gemini alias in mixed case alone", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"thinkingConfig":{"Thinking_Budget":0}}}`, wantErr: "Thinking_Budget"},
		{name: "gemini field beside its snake_case alias", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"responseJsonSchema":{"type":"object"},"response_json_schema":{"type":"string"}}}`, wantErr: "response_json_schema"},
		{name: "gemini generation_config is the generation config", request: gemini, body: `{` + geminiContents + `,"generation_config":{"imageConfig":{"imageSize":"4K"}}}`, path: "generationConfig.imageConfig.imageSize", want: `"4K"`},
		{name: "gemini image config members in snake_case", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"image_config":{"image_size":"4K","image_output_options":{"mime_type":"image/png"}}}}`, path: "generationConfig.imageConfig.imageOutputOptions.mimeType", want: `"image/png"`},
		{name: "gemini image size in snake_case under imageConfig", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"imageConfig":{"image_size":"4K"}}}`, path: "generationConfig.imageConfig.imageSize", want: `"4K"`},
		{name: "gemini image size with an escaped underscore", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"imageConfig":{"image\u005fsize":"4K"}}}`, path: "generationConfig.imageConfig.imageSize", want: `"4K"`},
		{name: "gemini image size in both spellings", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"imageConfig":{"imageSize":"1K","image_size":"4K"}}}`, wantErr: "image_size"},
		{name: "gemini generation config in both spellings", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"imageConfig":{"imageSize":"1K"}},"generation_config":{"imageConfig":{"imageSize":"4K"}}}`, wantErr: "generation_config"},
		{name: "gemini member under a snake_case alias in other case", request: gemini, body: `{` + geminiContents + `,"generationConfig":{"thinking_config":{"THINKINGBUDGET":0}}}`, wantErr: "THINKINGBUDGET"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tc.body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(ctx) })
			newRequest := tc.request
			if newRequest == nil {
				newRequest = chat
			}
			request := newRequest()
			require.NoError(t, common.UnmarshalBodyReusable(ctx, request))

			input, err := ResolveIncomingBillingExprRequestInput(ctx, &relaycommon.RelayInfo{Request: request}, true)
			if tc.wantErr != "" {
				var apiErr *types.SuperMindError
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
				assert.Contains(t, err.Error(), tc.wantErr)
				assert.LessOrEqual(t, len(err.Error()), 400)
				return
			}
			require.NoError(t, err)
			value := ojson.GetBytes(input.DecodedBody, tc.path)
			if !value.Exists() {
				value = ojson.GetBytes(input.Body, tc.path)
			}
			assert.Equal(t, tc.want, value.Raw)
		})
	}
}

// A body with more object members than the scan reads is refused, so pricing
// by request fields cannot be made to spend unbounded CPU.
func TestResolveIncomingBillingExprRequestInputBoundsMembers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	var body strings.Builder
	body.WriteString(`{"model":"m","messages":[],"metadata":{`)
	for i := range maxBillingBodyMembers {
		if i > 0 {
			body.WriteByte(',')
		}
		body.WriteString(`"`)
		body.WriteString(strconv.Itoa(i))
		body.WriteString(`":0`)
	}
	body.WriteString(`}}`)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body.String()))
	ctx.Request.Header.Set("Content-Type", "application/json")
	t.Cleanup(func() { common.CleanupBodyStorage(ctx) })
	request := &dto.GeneralOpenAIRequest{}
	require.NoError(t, common.UnmarshalBodyReusable(ctx, request))

	_, err := ResolveIncomingBillingExprRequestInput(ctx, &relaycommon.RelayInfo{Request: request}, true)
	var apiErr *types.SuperMindError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusRequestEntityTooLarge, apiErr.StatusCode)
	assert.True(t, types.IsSkipRetryError(apiErr))
}

// param() does not see a field the selected channel removes before sending a
// converted request, and sees it when the channel allows it or passes the body
// through as sent.
func TestResolveIncomingBillingExprRequestInputRemovesChannelDisabledFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	const body = `{"model":"m","messages":[],"service_tier":"flex","store":false}`
	for _, tc := range []struct {
		name      string
		setting   *dto.ChannelSettings
		other     *dto.ChannelOtherSettings
		format    types.RelayFormat
		wantTier  string
		wantStore string
	}{
		{name: "channel without service_tier permission", other: &dto.ChannelOtherSettings{}, format: types.RelayFormatOpenAI, wantStore: "false"},
		{name: "channel that removes store", other: &dto.ChannelOtherSettings{AllowServiceTier: true, DisableStore: true}, format: types.RelayFormatOpenAI, wantTier: "flex"},
		{name: "pass-through channel forwards every field", setting: &dto.ChannelSettings{PassThroughBodyEnabled: true}, other: &dto.ChannelOtherSettings{}, format: types.RelayFormatOpenAI, wantTier: "flex", wantStore: "false"},
		{name: "responses format", other: &dto.ChannelOtherSettings{}, format: types.RelayFormatOpenAIResponses, wantStore: "false"},
		{name: "no channel selected", format: types.RelayFormatOpenAI, wantTier: "flex", wantStore: "false"},
		{name: "format whose handler keeps the fields", other: &dto.ChannelOtherSettings{}, format: types.RelayFormatGemini, wantTier: "flex", wantStore: "false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(ctx) })
			if tc.setting != nil {
				common.SetContextKey(ctx, constant.ContextKeyChannelSetting, *tc.setting)
			}
			if tc.other != nil {
				common.SetContextKey(ctx, constant.ContextKeyChannelOtherSetting, *tc.other)
			}
			request := &dto.GeneralOpenAIRequest{}
			require.NoError(t, common.UnmarshalBodyReusable(ctx, request))
			info := &relaycommon.RelayInfo{Request: request, RelayFormat: tc.format}

			input, err := ResolveIncomingBillingExprRequestInput(ctx, info, true)
			require.NoError(t, err)
			input, err = relaycommon.ChannelBillingRequestInput(ctx, info, input)
			require.NoError(t, err)
			for path, want := range map[string]string{"service_tier": tc.wantTier, "store": tc.wantStore} {
				got, _, err := billingexpr.RunExprWithRequest(`param("`+path+`") == nil ? 0 : 1`, billingexpr.TokenParams{}, input)
				require.NoError(t, err)
				assert.Equal(t, want != "", got == 1, path)
			}
			// The body the relay forwards is not changed by pricing.
			storage, err := common.GetBodyStorage(ctx)
			require.NoError(t, err)
			forwarded, err := storage.Bytes()
			require.NoError(t, err)
			assert.JSONEq(t, body, string(forwarded))
		})
	}
}

func TestBuildBillingExprRequestInputFromRequest(t *testing.T) {
	request := &dto.GeneralOpenAIRequest{
		Model:  "gemini-3.1-pro-preview",
		Stream: lo.ToPtr(true),
		Messages: []dto.Message{
			{
				Role:    "user",
				Content: "hi",
			},
		},
		MaxTokens: lo.ToPtr(uint(3000)),
	}

	input, err := BuildBillingExprRequestInputFromRequest(request, map[string]string{
		"Content-Type": "application/json",
		"X-Test":       "1",
	})
	require.NoError(t, err)
	require.Equal(t, "application/json", input.Headers["Content-Type"])
	require.Equal(t, "1", input.Headers["X-Test"])
	require.True(t, ojson.GetBytes(input.Body, "stream").Bool())
	require.Equal(t, "user", ojson.GetBytes(input.Body, "messages.0.role").String())
	require.Equal(t, float64(3000), ojson.GetBytes(input.Body, "max_tokens").Float())
}
