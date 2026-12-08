package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/logger"

	"github.com/SuperMind/supermind/model"
	"github.com/SuperMind/supermind/relay/helper"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/setting/billing_setting"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"

	"github.com/gin-gonic/gin"
)

const (
	defaultTimeoutSeconds   = 10
	defaultEndpoint         = "/api/pricing"
	maxConcurrentFetches    = 8
	maxPricingResponseBytes = 10 << 20 // 10MB
	floatEpsilon            = 1e-9
	modelsDevPresetID       = -101
	modelsDevPresetName     = "models.dev pricing preset"
	modelsDevPresetBaseURL  = "https://models.dev"
	modelsDevHost           = "models.dev"
	modelsDevPath           = "/api.json"
)

func nearlyEqual(a, b float64) bool {
	if a > b {
		return a-b < floatEpsilon
	}
	return b-a < floatEpsilon
}

var pricingSyncFields = []string{
	billing_setting.BillingModeField,
	billing_setting.BillingExprField,
}

type upstreamResult struct {
	Name string         `json:"name"`
	Data map[string]any `json:"data,omitempty"`
	Err  string         `json:"err,omitempty"`
}

func valueMap(value any) map[string]any {
	switch typed := value.(type) {
	case map[string]any:
		return typed
	case map[string]string:
		return lo.MapValues(typed, func(value string, _ string) any { return value })
	default:
		return nil
	}
}

// effectivePricingSyncData keeps the models priced by a non-empty expression.
// Other modes and inactive expressions are not prices.
func effectivePricingSyncData(data map[string]any) map[string]any {
	modes := make(map[string]any)
	expressions := make(map[string]any)
	sourceExpressions := valueMap(data[billing_setting.BillingExprField])
	for name, mode := range valueMap(data[billing_setting.BillingModeField]) {
		expression, _ := sourceExpressions[name].(string)
		expression = strings.TrimSpace(expression)
		if mode != billing_setting.BillingModeTieredExpr || expression == "" {
			continue
		}
		modes[name] = billing_setting.BillingModeTieredExpr
		expressions[name] = expression
	}
	return map[string]any{billing_setting.BillingModeField: modes, billing_setting.BillingExprField: expressions}
}

func modelPricingSyncValues(data map[string]any, name string) map[string]any {
	values := make(map[string]any)
	for _, field := range pricingSyncFields {
		if value, exists := valueMap(data[field])[name]; exists {
			values[field] = value
		}
	}
	return values
}

// tokenPriceExpression builds an expression from USD prices per 1M tokens.
// A nil cache price leaves those tokens at the input price.
func tokenPriceExpression(input, output decimal.Decimal, cacheRead, cacheWrite, cacheWrite1h *decimal.Decimal) string {
	expression := `tier("base", p * ` + input.String() + ` + c * ` + output.String()
	if cacheRead != nil {
		expression += ` + cr * ` + cacheRead.String()
	}
	if cacheWrite != nil {
		expression += ` + cc * ` + cacheWrite.String()
	}
	if cacheWrite1h != nil {
		expression += ` + cc1h * ` + cacheWrite1h.String()
	}
	return expression + `)`
}

func FetchUpstreamRatios(c *gin.Context) {
	var req struct {
		dto.UpstreamRequest
		IncludeUnchanged bool `json:"include_unchanged"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.SysError(common.LogText("failed to bind upstream request: %s", err.Error()))
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid request parameter format"))
		return
	}

	if req.Timeout <= 0 {
		req.Timeout = defaultTimeoutSeconds
	}

	var upstreams []dto.UpstreamDTO

	if len(req.Upstreams) > 0 {
		for _, u := range req.Upstreams {
			if strings.HasPrefix(u.BaseURL, "http") {
				if u.Endpoint == "" {
					u.Endpoint = defaultEndpoint
				}
				u.BaseURL = strings.TrimRight(u.BaseURL, "/")
				upstreams = append(upstreams, u)
			}
		}
	} else if len(req.ChannelIDs) > 0 {
		intIds := make([]int, 0, len(req.ChannelIDs))
		for _, id64 := range req.ChannelIDs {
			intIds = append(intIds, int(id64))
		}
		dbChannels, err := model.GetChannelsByIds(intIds)
		if err != nil {
			logger.LogError(c.Request.Context(), common.LogText("failed to query channels: %s", err.Error()))
			common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Failed to query channels"))
			return
		}
		for _, ch := range dbChannels {
			if base := ch.GetBaseURL(); strings.HasPrefix(base, "http") {
				upstreams = append(upstreams, dto.UpstreamDTO{
					ID:       ch.Id,
					Name:     ch.Name,
					BaseURL:  strings.TrimRight(base, "/"),
					Endpoint: "",
				})
			}
		}
	}

	if len(upstreams) == 0 {
		common.ApiErrorT(c, "No valid upstream channel")
		return
	}

	var wg sync.WaitGroup
	ch := make(chan upstreamResult, len(upstreams))

	sem := make(chan struct{}, maxConcurrentFetches)

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{MaxIdleConns: 100, IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second, ExpectContinueTimeout: 1 * time.Second, ResponseHeaderTimeout: 10 * time.Second}
	if common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig.Clone()
	}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			host = addr
		}
		// Prefer IPv4 for github.io and fall back to IPv6 on failure.
		if strings.HasSuffix(host, "github.io") {
			if conn, err := dialer.DialContext(ctx, "tcp4", addr); err == nil {
				return conn, nil
			}
			return dialer.DialContext(ctx, "tcp6", addr)
		}
		return dialer.DialContext(ctx, network, addr)
	}
	client := &http.Client{Transport: transport}
	// The OpenRouter endpoint sends a stored channel key, which a caller that cannot view
	// channel secrets (such as a token without channel:secret_view) may not use.
	canSendChannelKey := canViewChannelSecrets(c)

	for _, chn := range upstreams {
		wg.Add(1)
		go func(chItem dto.UpstreamDTO) {
			defer wg.Done()

			sem <- struct{}{}
			defer func() { <-sem }()

			isOpenRouter := chItem.Endpoint == "openrouter"

			uniqueName := chItem.Name
			if chItem.ID != 0 {
				uniqueName = fmt.Sprintf("%s(%d)", chItem.Name, chItem.ID)
			}

			endpoint := chItem.Endpoint
			var fullURL, channelKey string
			if isOpenRouter {
				if chItem.ID == 0 {
					ch <- upstreamResult{Name: uniqueName, Err: "OpenRouter requires a valid channel with API key"}
					return
				}
				if !canSendChannelKey {
					ch <- upstreamResult{Name: uniqueName, Err: "sending the channel key requires the channel secret view permission"}
					return
				}
				dbCh, err := model.GetChannelById(chItem.ID, true)
				if err != nil {
					ch <- upstreamResult{Name: uniqueName, Err: "failed to get channel key: " + err.Error()}
					return
				}
				key, _, apiErr := dbCh.GetNextEnabledKey()
				if apiErr != nil {
					ch <- upstreamResult{Name: uniqueName, Err: "failed to get enabled channel key: " + apiErr.Error()}
					return
				}
				channelKey = strings.TrimSpace(key)
				if channelKey == "" {
					ch <- upstreamResult{Name: uniqueName, Err: "no API key configured for this channel"}
					return
				}
				// The key goes only to the channel's own base URL, never to the submitted one.
				baseURL := dbCh.GetBaseURL()
				if baseURL == "" {
					baseURL = constant.GetChannelBaseURL(dbCh.Type)
				}
				fullURL = strings.TrimRight(baseURL, "/") + "/v1/models"
			} else if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
				fullURL = endpoint
			} else {
				if endpoint == "" {
					endpoint = defaultEndpoint
				} else if !strings.HasPrefix(endpoint, "/") {
					endpoint = "/" + endpoint
				}
				fullURL = chItem.BaseURL + endpoint
			}
			isModelsDev := isModelsDevAPIEndpoint(fullURL)

			ctx, cancel := context.WithTimeout(c.Request.Context(), time.Duration(req.Timeout)*time.Second)
			defer cancel()

			httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
			if err != nil {
				logger.LogWarn(c.Request.Context(), common.LogText("build request failed: %s", err.Error()))
				ch <- upstreamResult{Name: uniqueName, Err: err.Error()}
				return
			}

			// OpenRouter requires Bearer token auth
			if isOpenRouter {
				httpReq.Header.Set("Authorization", "Bearer "+channelKey)
			}

			// Make up to three attempts with exponential backoff.
			var resp *http.Response
			var lastErr error
			for attempt := range 3 {
				resp, lastErr = client.Do(httpReq)
				if lastErr == nil {
					break
				}
				time.Sleep(time.Duration(200*(1<<attempt)) * time.Millisecond)
			}
			if lastErr != nil {
				logger.LogWarn(c.Request.Context(), common.LogText("http error on %s: %s", chItem.Name, lastErr.Error()))
				ch <- upstreamResult{Name: uniqueName, Err: lastErr.Error()}
				return
			}
			defer func() { _ = resp.Body.Close() }()
			// Upstreams without /api/pricing may still publish prices on /v1/models.
			if resp.StatusCode == http.StatusNotFound && !isOpenRouter && chItem.ID != 0 && endpoint == defaultEndpoint {
				result := upstreamResult{Name: uniqueName}
				dbCh, err := model.GetChannelById(chItem.ID, true)
				if err == nil {
					result.Data, err = channelModelsPricing(dbCh)
				}
				if err != nil {
					result.Err = err.Error()
				}
				ch <- result
				return
			}
			if resp.StatusCode != http.StatusOK {
				logger.LogWarn(c.Request.Context(), common.LogText("non-200 from %s: %s", chItem.Name, resp.Status))
				ch <- upstreamResult{Name: uniqueName, Err: resp.Status}
				return
			}

			// Validate the Content-Type and response body size.
			if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.Contains(strings.ToLower(ct), "application/json") {
				logger.LogWarn(c.Request.Context(), common.LogText("unexpected content-type from %s: %s", chItem.Name, ct))
			}
			limited := io.LimitReader(resp.Body, maxPricingResponseBytes)
			bodyBytes, err := io.ReadAll(limited)
			if err != nil {
				logger.LogWarn(c.Request.Context(), common.LogText("read response failed from %s: %s", chItem.Name, err.Error()))
				ch <- upstreamResult{Name: uniqueName, Err: err.Error()}
				return
			}

			// OpenRouter /v1/models -> convert per-token pricing to expressions
			if isOpenRouter {
				converted, err := convertOpenRouterToPricingData(bytes.NewReader(bodyBytes))
				if err != nil {
					logger.LogWarn(c.Request.Context(), common.LogText("OpenRouter parse failed from %s: %s", chItem.Name, err.Error()))
					ch <- upstreamResult{Name: uniqueName, Err: err.Error()}
					return
				}
				ch <- upstreamResult{Name: uniqueName, Data: converted}
				return
			}

			// models.dev /api.json -> convert provider model pricing to expressions
			if isModelsDev {
				converted, err := convertModelsDevToPricingData(bytes.NewReader(bodyBytes))
				if err != nil {
					logger.LogWarn(c.Request.Context(), common.LogText("models.dev parse failed from %s: %s", chItem.Name, err.Error()))
					ch <- upstreamResult{Name: uniqueName, Err: err.Error()}
					return
				}
				ch <- upstreamResult{Name: uniqueName, Data: converted}
				return
			}

			// Support both upstream formats: an object holding billing_mode and
			// billing_expr maps, or the []Pricing list of /api/pricing.
			var body struct {
				Success bool            `json:"success"`
				Data    json.RawMessage `json:"data"`
				Message string          `json:"message"`
			}

			if err := common.DecodeJson(bytes.NewReader(bodyBytes), &body); err != nil {
				logger.LogWarn(c.Request.Context(), common.LogText("json decode failed from %s: %s", chItem.Name, err.Error()))
				ch <- upstreamResult{Name: uniqueName, Err: err.Error()}
				return
			}

			if !body.Success {
				ch <- upstreamResult{Name: uniqueName, Err: body.Message}
				return
			}

			var objectData map[string]any
			if err := common.Unmarshal(body.Data, &objectData); err == nil {
				ch <- upstreamResult{Name: uniqueName, Data: objectData}
				return
			}

			var pricingItems []struct {
				ModelName   string `json:"model_name"`
				BillingMode string `json:"billing_mode"`
				BillingExpr string `json:"billing_expr"`
			}
			if err := common.Unmarshal(body.Data, &pricingItems); err != nil {
				logger.LogWarn(c.Request.Context(), common.LogText("unrecognized data format from %s: %s", chItem.Name, err.Error()))
				ch <- upstreamResult{Name: uniqueName, Err: "failed to parse the upstream response"}
				return
			}

			billingModeMap := make(map[string]any)
			billingExprMap := make(map[string]any)
			for _, item := range pricingItems {
				if item.ModelName == "" || item.BillingMode != billing_setting.BillingModeTieredExpr {
					continue
				}
				billingModeMap[item.ModelName] = billing_setting.BillingModeTieredExpr
				billingExprMap[item.ModelName] = item.BillingExpr
			}
			converted := map[string]any{
				billing_setting.BillingModeField: billingModeMap,
				billing_setting.BillingExprField: billingExprMap,
			}

			ch <- upstreamResult{Name: uniqueName, Data: converted}
		}(chn)
	}

	wg.Wait()
	close(ch)

	localData := effectivePricingSyncData(billing_setting.GetPricingSyncData())

	var testResults []dto.TestResult
	var successfulChannels []struct {
		name string
		data map[string]any
	}

	for r := range ch {
		if r.Err != "" {
			testResults = append(testResults, dto.TestResult{
				Name:   r.Name,
				Status: "error",
				Error:  r.Err,
			})
		} else {
			testResults = append(testResults, dto.TestResult{
				Name:   r.Name,
				Status: "success",
			})
			successfulChannels = append(successfulChannels, struct {
				name string
				data map[string]any
			}{name: r.Name, data: effectivePricingSyncData(r.Data)})
		}
	}

	differences := buildDifferences(localData, successfulChannels)
	type modelSyncPrices struct {
		Current   map[string]any            `json:"current"`
		Upstreams map[string]map[string]any `json:"upstreams"`
	}
	models := make(map[string]struct{}, len(differences))
	for name := range differences {
		models[name] = struct{}{}
	}
	if req.IncludeUnchanged {
		for _, channel := range successfulChannels {
			for _, field := range pricingSyncFields {
				for name := range valueMap(channel.data[field]) {
					models[name] = struct{}{}
				}
			}
		}
	}
	prices := make(map[string]modelSyncPrices, len(models))
	for name := range models {
		row := modelSyncPrices{Current: modelPricingSyncValues(localData, name), Upstreams: make(map[string]map[string]any)}
		for _, channel := range successfulChannels {
			if candidate := modelPricingSyncValues(channel.data, name); len(candidate) > 0 {
				row.Upstreams[channel.name] = candidate
			}
		}
		if len(row.Upstreams) > 0 {
			prices[name] = row
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"differences":  differences,
			"prices":       prices,
			"test_results": testResults,
		},
	})
}

func buildDifferences(localData map[string]any, successfulChannels []struct {
	name string
	data map[string]any
}) map[string]map[string]dto.DifferenceItem {
	differences := make(map[string]map[string]dto.DifferenceItem)
	localData = effectivePricingSyncData(localData)
	normalizedChannels := make([]struct {
		name string
		data map[string]any
	}, 0, len(successfulChannels))
	for _, channel := range successfulChannels {
		channel.data = effectivePricingSyncData(channel.data)
		normalizedChannels = append(normalizedChannels, channel)
	}
	successfulChannels = normalizedChannels

	allModels := make(map[string]struct{})

	for _, field := range pricingSyncFields {
		for modelName := range valueMap(localData[field]) {
			allModels[modelName] = struct{}{}
		}
	}

	for _, channel := range successfulChannels {
		for _, field := range pricingSyncFields {
			for modelName := range valueMap(channel.data[field]) {
				allModels[modelName] = struct{}{}
			}
		}
	}

	for modelName := range allModels {
		for _, field := range pricingSyncFields {
			localValue, hasLocal := valueMap(localData[field])[modelName]
			upstreamValues := make(map[string]any)
			hasDifference := false
			for _, channel := range successfulChannels {
				upstreamValue, exists := valueMap(channel.data[field])[modelName]
				switch {
				case !exists && !hasLocal, exists && hasLocal && upstreamValue == localValue:
					upstreamValue = "same"
				case exists:
					hasDifference = true
				}
				upstreamValues[channel.name] = upstreamValue
			}
			if !hasDifference {
				continue
			}
			if differences[modelName] == nil {
				differences[modelName] = make(map[string]dto.DifferenceItem)
			}
			var current any
			if hasLocal {
				current = localValue
			}
			differences[modelName][field] = dto.DifferenceItem{Current: current, Upstreams: upstreamValues}
		}
	}

	channelHasDiff := make(map[string]bool)
	for _, ratioMap := range differences {
		for _, item := range ratioMap {
			for chName, val := range item.Upstreams {
				if val != nil && val != "same" {
					channelHasDiff[chName] = true
				}
			}
		}
	}

	for modelName, ratioMap := range differences {
		for ratioType, item := range ratioMap {
			for chName := range item.Upstreams {
				if !channelHasDiff[chName] {
					delete(item.Upstreams, chName)
				}
			}

			allSame := true
			for _, v := range item.Upstreams {
				if v != "same" {
					allSame = false
					break
				}
			}
			if len(item.Upstreams) == 0 || allSame {
				delete(ratioMap, ratioType)
			} else {
				differences[modelName][ratioType] = item
			}
		}

		if len(ratioMap) == 0 {
			delete(differences, modelName)
		}
	}

	return differences
}

func isModelsDevAPIEndpoint(rawURL string) bool {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	if strings.ToLower(parsedURL.Hostname()) != modelsDevHost {
		return false
	}
	path := strings.TrimSuffix(parsedURL.Path, "/")
	if path == "" {
		path = "/"
	}
	return path == modelsDevPath
}

// convertOpenRouterToPricingData parses a /v1/models response with pricing and
// converts it into expressions priced per 1M tokens. It accepts OpenRouter's
// USD prices per token as strings, and numeric USD prices per 1M tokens
// (input/output/cached_input/cache_write/cache_write_1h) as served by some relays.
func convertOpenRouterToPricingData(reader io.Reader) (map[string]any, error) {
	var orResp struct {
		Data []struct {
			ID      string `json:"id"`
			Pricing struct {
				Prompt         json.RawMessage `json:"prompt"`
				Completion     json.RawMessage `json:"completion"`
				InputCacheRead json.RawMessage `json:"input_cache_read"`
				Input          json.RawMessage `json:"input"`
				Output         json.RawMessage `json:"output"`
				CachedInput    json.RawMessage `json:"cached_input"`
				CacheWrite     json.RawMessage `json:"cache_write"`
				CacheWrite1h   json.RawMessage `json:"cache_write_1h"`
			} `json:"pricing"`
		} `json:"data"`
	}

	if err := common.DecodeJson(reader, &orResp); err != nil {
		return nil, fmt.Errorf("failed to decode models response: %w", err)
	}

	perMillion := decimal.NewFromInt(1_000_000)
	// A price that is not a non-negative number cannot be converted; OpenRouter
	// uses -1 for dynamic pricing.
	parsePrice := func(raw json.RawMessage, multiplier decimal.Decimal) (decimal.Decimal, bool) {
		price, err := decimal.NewFromString(strings.Trim(strings.TrimSpace(string(raw)), `"`))
		if err != nil || price.IsNegative() {
			return decimal.Zero, false
		}
		return price.Mul(multiplier), true
	}
	optionalPrice := func(raw json.RawMessage, multiplier decimal.Decimal) *decimal.Decimal {
		price, ok := parsePrice(raw, multiplier)
		if !ok {
			return nil
		}
		return &price
	}
	modes := make(map[string]any)
	expressions := make(map[string]any)
	for _, m := range orResp.Data {
		if m.ID == "" {
			continue
		}
		pricing := m.Pricing
		var expression string
		if len(pricing.Input) > 0 || len(pricing.Output) > 0 {
			one := decimal.NewFromInt(1)
			input, inputOK := parsePrice(pricing.Input, one)
			output, outputOK := parsePrice(pricing.Output, one)
			if !inputOK || !outputOK {
				continue
			}
			expression = tokenPriceExpression(input, output, optionalPrice(pricing.CachedInput, one), optionalPrice(pricing.CacheWrite, one), optionalPrice(pricing.CacheWrite1h, one))
		} else {
			input, inputOK := parsePrice(pricing.Prompt, perMillion)
			output, outputOK := parsePrice(pricing.Completion, perMillion)
			if !inputOK || !outputOK {
				continue
			}
			expression = tokenPriceExpression(input, output, optionalPrice(pricing.InputCacheRead, perMillion), nil, nil)
		}
		modes[m.ID] = billing_setting.BillingModeTieredExpr
		expressions[m.ID] = expression
	}

	return map[string]any{billing_setting.BillingModeField: modes, billing_setting.BillingExprField: expressions}, nil
}

type modelsDevProvider struct {
	Models map[string]modelsDevModel `json:"models"`
}

type modelsDevModel struct {
	Cost modelsDevCost `json:"cost"`
}

type modelsDevCost struct {
	Input     *float64 `json:"input"`
	Output    *float64 `json:"output"`
	CacheRead *float64 `json:"cache_read"`
}

type modelsDevCandidate struct {
	Provider  string
	Input     float64
	Output    *float64
	CacheRead *float64
}

func cloneFloatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	out := *v
	return &out
}

func isValidNonNegativeCost(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v >= 0
}

func buildModelsDevCandidate(provider string, cost modelsDevCost) (modelsDevCandidate, bool) {
	if cost.Input == nil {
		return modelsDevCandidate{}, false
	}

	input := *cost.Input
	if !isValidNonNegativeCost(input) {
		return modelsDevCandidate{}, false
	}

	var output *float64
	if cost.Output != nil {
		if !isValidNonNegativeCost(*cost.Output) {
			return modelsDevCandidate{}, false
		}
		output = cloneFloatPtr(cost.Output)
	}

	var cacheRead *float64
	if cost.CacheRead != nil && isValidNonNegativeCost(*cost.CacheRead) {
		cacheRead = cloneFloatPtr(cost.CacheRead)
	}

	return modelsDevCandidate{
		Provider:  provider,
		Input:     input,
		Output:    output,
		CacheRead: cacheRead,
	}, true
}

func shouldReplaceModelsDevCandidate(current, next modelsDevCandidate) bool {
	currentNonZero := current.Input > 0
	nextNonZero := next.Input > 0
	if currentNonZero != nextNonZero {
		// Prefer non-zero pricing data; this matches "cheapest non-zero" conflict policy.
		return nextNonZero
	}
	if nextNonZero && !nearlyEqual(next.Input, current.Input) {
		return next.Input < current.Input
	}
	// Stable tie-breaker for deterministic result.
	return next.Provider < current.Provider
}

// convertModelsDevToPricingData parses models.dev /api.json, whose costs are
// USD per 1M tokens, into expressions. Duplicate model keys across providers
// are resolved by selecting the cheapest non-zero input cost. If only
// zero-priced candidates exist, the zero price is kept. A missing output
// price is billed at the input price.
func convertModelsDevToPricingData(reader io.Reader) (map[string]any, error) {
	var upstreamData map[string]modelsDevProvider
	if err := common.DecodeJson(reader, &upstreamData); err != nil {
		return nil, fmt.Errorf("failed to decode models.dev response: %w", err)
	}
	if len(upstreamData) == 0 {
		return nil, fmt.Errorf("empty models.dev response")
	}

	providers := make([]string, 0, len(upstreamData))
	for provider := range upstreamData {
		providers = append(providers, provider)
	}
	sort.Strings(providers)

	selectedCandidates := make(map[string]modelsDevCandidate)
	for _, provider := range providers {
		providerData := upstreamData[provider]
		if len(providerData.Models) == 0 {
			continue
		}

		modelNames := make([]string, 0, len(providerData.Models))
		for modelName := range providerData.Models {
			modelNames = append(modelNames, modelName)
		}
		sort.Strings(modelNames)

		for _, modelName := range modelNames {
			candidate, ok := buildModelsDevCandidate(provider, providerData.Models[modelName].Cost)
			if !ok {
				continue
			}
			current, exists := selectedCandidates[modelName]
			if !exists || shouldReplaceModelsDevCandidate(current, candidate) {
				selectedCandidates[modelName] = candidate
			}
		}
	}

	if len(selectedCandidates) == 0 {
		return nil, fmt.Errorf("no valid models.dev pricing entries found")
	}

	modes := make(map[string]any, len(selectedCandidates))
	expressions := make(map[string]any, len(selectedCandidates))
	for modelName, candidate := range selectedCandidates {
		input := decimal.NewFromFloat(candidate.Input)
		output := input
		if candidate.Output != nil {
			output = decimal.NewFromFloat(*candidate.Output)
		}
		var cacheRead *decimal.Decimal
		if candidate.CacheRead != nil {
			price := decimal.NewFromFloat(*candidate.CacheRead)
			cacheRead = &price
		}
		modes[modelName] = billing_setting.BillingModeTieredExpr
		expressions[modelName] = tokenPriceExpression(input, output, cacheRead, nil, nil)
	}
	return map[string]any{billing_setting.BillingModeField: modes, billing_setting.BillingExprField: expressions}, nil
}

func GetSyncableChannels(c *gin.Context) {
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	var syncableChannels []dto.SyncableChannel
	for _, channel := range channels {
		if channel.GetBaseURL() != "" {
			syncableChannels = append(syncableChannels, dto.SyncableChannel{
				ID:      channel.Id,
				Name:    channel.Name,
				BaseURL: channel.GetBaseURL(),
				Status:  channel.Status,
				Type:    channel.Type,
			})
		}
	}

	syncableChannels = append(syncableChannels, dto.SyncableChannel{
		ID:      modelsDevPresetID,
		Name:    modelsDevPresetName,
		BaseURL: modelsDevPresetBaseURL,
		Status:  1,
	})

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    syncableChannels,
	})
}

// channelModelsPricing reads prices from the channel's own /v1/models with its key and proxy.
func channelModelsPricing(channel *model.Channel) (map[string]any, error) {
	baseURL := constant.GetChannelBaseURL(channel.Type)
	if channel.GetBaseURL() != "" {
		baseURL = channel.GetBaseURL()
	}
	body, err := fetchChannelModelsBody(channel, baseURL, true)
	if err != nil {
		return nil, err
	}
	return convertOpenRouterToPricingData(bytes.NewReader(body))
}

// runChannelPriceFill runs a price fill off the request path, so saving a
// channel never waits for its upstream. Test binaries replace it: a fill left
// running outlives its test and calls a real upstream.
var runChannelPriceFill = func(fill func()) { go fill() }

// startChannelPriceFill prices the channel's models that have no price yet in
// the background.
func startChannelPriceFill(channelID int) {
	if fill := prepareChannelPriceFill(channelID); fill != nil {
		runChannelPriceFill(fill)
	}
}

// DisableChannelPriceFillsForTest stops saving a channel from starting a price
// fill. Call it from TestMain in packages whose tests save channels. Tests only.
func DisableChannelPriceFillsForTest() {
	runChannelPriceFill = func(func()) {}
}

// prepareChannelPriceFill returns the work that prices the channel's models
// that have no price yet from the channel's /v1/models pricing, or nil when
// there is nothing to price. Configured prices are never changed. The channel
// is read by the caller so only the upstream request runs in the background.
func prepareChannelPriceFill(channelID int) func() {
	channel, err := model.GetChannelById(channelID, true)
	if err != nil {
		return nil
	}
	switch {
	case channel.Type == constant.ChannelTypeTaskPlugin, channel.Type == constant.ChannelTypeOllama,
		channel.Type == constant.ChannelTypeGemini, channel.Type == constant.ChannelTypeCodex,
		constant.IsAdvancedCustomChannel(channel.Type):
		return nil
	}
	mapping := normalizeChannelModelMapping(channel)
	var missing []string
	for _, name := range channel.GetModels() {
		if !helper.HasModelBillingConfig(name) {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return func() { fillChannelModelPrices(channel, mapping, missing) }
}

func fillChannelModelPrices(channel *model.Channel, mapping map[string]string, missing []string) {
	pricing, err := channelModelsPricing(channel)
	if err != nil {
		common.SysLog(common.LogText("channel #%d price auto-fill skipped: %v", channel.Id, err))
		return
	}
	expressions, _ := pricing[billing_setting.BillingExprField].(map[string]any)
	emptyVersion := model.ModelPricingVersion(model.PricingValues{})
	filled := 0
	for _, name := range missing {
		upstream := name
		if target, ok := mapping[name]; ok {
			upstream = target
		}
		expression, ok := expressions[upstream].(string)
		if !ok {
			continue
		}
		// One change per call: a conflict means an admin priced the model meanwhile.
		err := model.UpdateModelPricing([]model.ModelPricingChange{{
			ModelName:       name,
			ExpectedVersion: emptyVersion,
			Pricing: model.PricingValues{
				"billing_setting.billing_mode": billing_setting.BillingModeTieredExpr,
				"billing_setting.billing_expr": expression,
			},
		}})
		if err != nil {
			if !errors.Is(err, model.ErrModelPricingConflict) {
				common.SysLog(common.LogText("channel #%d price auto-fill failed for %s: %v", channel.Id, name, err))
			}
			continue
		}
		filled++
	}
	if filled > 0 {
		common.SysLog(common.LogText("channel #%d: filled prices for %d models from upstream", channel.Id, filled))
	}
}
