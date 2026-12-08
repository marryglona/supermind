package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/model"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/setting/billing_setting"
	"github.com/SuperMind/supermind/setting/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	// Saving a channel starts a background price fill against the channel's
	// upstream. Left running, a fill outlives its test, calls a real upstream
	// and races later tests that reset the HTTP client or the database. Tests
	// of the fill run it themselves.
	DisableChannelPriceFillsForTest()
	m.Run()
}

func TestPricingSyncExpressionPriority(t *testing.T) {
	expression := `tier("base", p * 2 + c * 8 + cr * 0)`
	cases := []struct {
		name       string
		local      map[string]any
		source     map[string]any
		wantFields []string
	}{
		{"equal expressions", map[string]any{"billing_mode": map[string]string{"m": "tiered_expr"}, "billing_expr": map[string]string{"m": expression}}, map[string]any{"billing_mode": map[string]string{"m": "tiered_expr"}, "billing_expr": map[string]string{"m": expression}}, nil},
		{"expression imports", map[string]any{}, map[string]any{"billing_mode": map[string]string{"m": "tiered_expr"}, "billing_expr": map[string]string{"m": expression}}, []string{"billing_mode", "billing_expr"}},
		{"inactive expression is not a price", map[string]any{}, map[string]any{"billing_mode": map[string]string{"m": "ratio"}, "billing_expr": map[string]string{"m": expression}}, nil},
		{"empty active expression never imports a false free price", map[string]any{}, map[string]any{"billing_mode": map[string]string{"m": "tiered_expr"}, "billing_expr": map[string]string{"m": " "}}, nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			diff := buildDifferences(tt.local, []struct {
				name string
				data map[string]any
			}{{"source", tt.source}})
			fields := make([]string, 0, len(diff["m"]))
			for field := range diff["m"] {
				fields = append(fields, field)
			}
			assert.ElementsMatch(t, tt.wantFields, fields)
		})
	}
}

func TestPricingSyncCompleteSourcesAndArrayFormats(t *testing.T) {
	before := config.GlobalConfig.ExportAllConfigs()
	t.Cleanup(func() {
		_ = config.UpdateConfigFromMap(config.GlobalConfig.Get("billing_setting"), map[string]string{"billing_mode": before["billing_setting.billing_mode"], "billing_expr": before["billing_setting.billing_expr"]})
	})
	expression := `len <= 200000 ? tier("short", p * 2 + c * 8 + cr * 0) : tier("long", p * 4 + c * 12)`
	expressions, err := common.Marshal(map[string]string{"sync-already": expression})
	require.NoError(t, err)
	_ = config.UpdateConfigFromMap(config.GlobalConfig.Get("billing_setting"), map[string]string{"billing_mode": `{"sync-already":"tiered_expr"}`, "billing_expr": string(expressions)})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		if r.URL.Path == "/ratio_config" {
			data = map[string]any{
				"billing_mode": map[string]string{"sync-already": "tiered_expr", "sync-expression": "tiered_expr"},
				"billing_expr": map[string]string{"sync-already": expression, "sync-expression": expression},
				"model_ratio":  map[string]float64{"sync-token": 1},
			}
		} else {
			data = []map[string]any{
				{"model_name": "sync-already", "model_ratio": 5},
				{"model_name": "sync-array-expression", "billing_mode": "tiered_expr", "billing_expr": expression},
				{"model_name": "sync-unpriced"},
				{"model_name": "sync-invalid-expression", "billing_mode": "tiered_expr", "billing_expr": ""},
				{"model_name": "sync-ratio", "model_ratio": 0},
			}
		}
		encoded, err := common.Marshal(map[string]any{"success": true, "data": data})
		require.NoError(t, err)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(encoded)
	}))
	defer server.Close()
	var response struct {
		Success bool
		Data    struct {
			Differences map[string]map[string]dto.DifferenceItem
			Prices      map[string]struct {
				Current   map[string]any
				Upstreams map[string]map[string]any
			}
			TestResults []dto.TestResult `json:"test_results"`
		}
	}
	body := map[string]any{"upstreams": []map[string]any{
		{"id": 1, "name": "Expressions", "base_url": server.URL, "endpoint": "/ratio_config"},
		{"id": 2, "name": "Pricing", "base_url": server.URL, "endpoint": "/pricing"},
	}}
	recorder := modelManagementRequest(t, FetchUpstreamRatios, http.MethodPost, "/api/channel/fetch_upstream_ratios", body, &response)
	require.True(t, response.Success, recorder.Body.String())
	require.Len(t, response.Data.TestResults, 2)
	for _, result := range response.Data.TestResults {
		require.Equal(t, "success", result.Status, result.Error)
	}
	assert.NotContains(t, response.Data.Differences, "sync-already")
	assert.Equal(t, map[string]any{"billing_mode": "tiered_expr", "billing_expr": expression}, response.Data.Prices["sync-expression"].Upstreams["Expressions(1)"])
	assert.NotContains(t, response.Data.Prices["sync-expression"].Upstreams, "Pricing(2)")
	assert.Equal(t, map[string]any{"billing_mode": "tiered_expr", "billing_expr": expression}, response.Data.Prices["sync-array-expression"].Upstreams["Pricing(2)"])
	for _, name := range []string{"sync-already", "sync-unpriced", "sync-invalid-expression", "sync-ratio", "sync-token"} {
		assert.NotContains(t, response.Data.Prices, name)
	}

	body["include_unchanged"] = true
	recorder = modelManagementRequest(t, FetchUpstreamRatios, http.MethodPost, "/api/ratio_sync/fetch", body, &response)
	require.True(t, response.Success, recorder.Body.String())
	assert.Equal(t, map[string]any{"billing_mode": "tiered_expr", "billing_expr": expression}, response.Data.Prices["sync-already"].Upstreams["Expressions(1)"])
	assert.NotContains(t, response.Data.Prices["sync-already"].Upstreams, "Pricing(2)")
	assert.NotContains(t, response.Data.Prices, "sync-unpriced")
	assert.NotContains(t, response.Data.Prices, "sync-invalid-expression")
	assert.NotContains(t, response.Data.Differences, "sync-already")
}

func TestFillMissingChannelModelPricesKeepsConfiguredPrices(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/pricing" {
			http.NotFound(w, r)
			return
		}
		assert.Equal(t, "/v1/models", r.URL.Path)
		assert.Equal(t, "Bearer sk-test", r.Header.Get("Authorization"))
		assert.Empty(t, r.Header.Get("anthropic-version"), "compatible relays omit prices from the Anthropic-format list")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"fill-priced","pricing":{"input":9,"output":9,"unit":"usd_per_1m_tokens"}},
			{"id":"fill-claude","pricing":{"input":2,"output":10,"cached_input":0.04,"cache_write":1.9,"cache_write_1h":3,"unit":"usd_per_1m_tokens"}},
			{"id":"fill-upstream","pricing":{"input":0,"output":0,"unit":"usd_per_1m_tokens"}},
			{"id":"fill-router","pricing":{"prompt":"0.000001","completion":"0.000002"}},
			{"id":"fill-dynamic","pricing":{"prompt":"-1","completion":"-1"}}
		]}`))
	}))
	defer server.Close()
	configured := `tier("base", p * 1 + c * 1)`
	require.NoError(t, model.UpdateModelPricing([]model.ModelPricingChange{{ModelName: "fill-priced", ExpectedVersion: model.ModelPricingVersion(model.PricingValues{}), Pricing: exprPricing(configured)}}))
	baseURL, mapping := server.URL+"/v1/", `{"fill-alias":"fill-upstream"}`
	channel := model.Channel{Type: constant.ChannelTypeAnthropic, Name: "fill", Key: "sk-test", Status: common.ChannelStatusEnabled, BaseURL: &baseURL, ModelMapping: &mapping,
		Models: "fill-priced,fill-claude,fill-alias,fill-router,fill-dynamic,fill-absent"}
	require.NoError(t, db.Create(&channel).Error)

	fill := prepareChannelPriceFill(channel.Id)
	require.NotNil(t, fill)
	fill()

	want := map[string]string{
		"fill-priced": configured,
		"fill-claude": `tier("base", p * 2 + c * 10 + cr * 0.04 + cc * 1.9 + cc1h * 3)`,
		"fill-alias":  `tier("base", p * 0 + c * 0)`,
		"fill-router": `tier("base", p * 1 + c * 2)`,
	}
	for name, expression := range want {
		got, ok := billing_setting.GetBillingExpr(name)
		require.True(t, ok, name)
		assert.Equal(t, expression, got, name)
	}
	for _, name := range []string{"fill-dynamic", "fill-absent"} {
		_, ok := billing_setting.GetBillingExpr(name)
		assert.False(t, ok, name)
	}

	// The sync dialog's default /api/pricing falls back to the channel's /v1/models.
	var response struct {
		Success bool
		Data    struct {
			Prices map[string]struct {
				Upstreams map[string]map[string]any
			}
			TestResults []dto.TestResult `json:"test_results"`
		}
	}
	body := map[string]any{"include_unchanged": true, "upstreams": []map[string]any{{"id": channel.Id, "name": "fill", "base_url": server.URL, "endpoint": "/api/pricing"}}}
	recorder := modelManagementRequest(t, FetchUpstreamRatios, http.MethodPost, "/api/ratio_sync/fetch", body, &response)
	require.True(t, response.Success, recorder.Body.String())
	require.Len(t, response.Data.TestResults, 1)
	require.Equal(t, "success", response.Data.TestResults[0].Status, response.Data.TestResults[0].Error)
	upstream := fmt.Sprintf("fill(%d)", channel.Id)
	assert.Equal(t, want["fill-claude"], response.Data.Prices["fill-claude"].Upstreams[upstream]["billing_expr"])
}

// Adding a channel, and adding models to it, prices the models that have no
// price yet from the channel's own /v1/models.
func TestSavingChannelFillsMissingPrices(t *testing.T) {
	modelManagementDB(t, "sqlite", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		assert.Equal(t, "Bearer sk-test", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"data":[
			{"id":"save-added","pricing":{"input":1,"output":2,"unit":"usd_per_1m_tokens"}},
			{"id":"save-updated","pricing":{"input":3,"output":4,"unit":"usd_per_1m_tokens"}}
		]}`))
	}))
	defer server.Close()
	var fills []func()
	previous := runChannelPriceFill
	runChannelPriceFill = func(fill func()) { fills = append(fills, fill) }
	t.Cleanup(func() { runChannelPriceFill = previous })

	added := postAddChannel(t, 1, common.RoleRootUser, fmt.Sprintf(`{"mode":"single","channel":{"type":%d,"name":"save-fill","key":"sk-test","base_url":%q,"models":"save-added","group":"default"}}`, constant.ChannelTypeOpenAI, server.URL))
	require.Contains(t, added.Body.String(), `"success":true`, added.Body.String())
	require.Len(t, fills, 1)
	fills[0]()
	got, ok := billing_setting.GetBillingExpr("save-added")
	require.True(t, ok)
	assert.Equal(t, `tier("base", p * 1 + c * 2)`, got)

	var channel model.Channel
	require.NoError(t, model.DB.Where("name = ?", "save-fill").First(&channel).Error)
	updated := putUpdateChannel(t, 1, common.RoleRootUser, fmt.Sprintf(`{"id":%d,"models":"save-added,save-updated"}`, channel.Id))
	require.Contains(t, updated.Body.String(), `"success":true`, updated.Body.String())
	require.Len(t, fills, 2)
	fills[1]()
	got, ok = billing_setting.GetBillingExpr("save-updated")
	require.True(t, ok)
	assert.Equal(t, `tier("base", p * 3 + c * 4)`, got)
}
