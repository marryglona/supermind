package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelHasSensitiveChanges(t *testing.T) {
	baseURL := "https://api.example.com"
	headerOverride := `{"Authorization":"Bearer {api_key}"}`
	origin := &model.Channel{
		Type:           1,
		Key:            "old-key",
		BaseURL:        &baseURL,
		HeaderOverride: &headerOverride,
		Models:         "gpt-4o",
		Group:          "default",
	}

	t.Run("non-sensitive routing fields", func(t *testing.T) {
		updated := PatchChannel{Channel: *origin}
		updated.Models = "gpt-4o,gpt-4o-mini"
		updated.Group = "vip"

		assert.False(t, channelHasSensitiveChanges(&updated, origin, map[string]any{
			"models": updated.Models,
			"group":  updated.Group,
		}))
	})

	t.Run("key change", func(t *testing.T) {
		updated := PatchChannel{Channel: *origin}
		updated.Key = "new-key"

		assert.True(t, channelHasSensitiveChanges(&updated, origin, map[string]any{"key": updated.Key}))
	})

	t.Run("base url change", func(t *testing.T) {
		updated := PatchChannel{Channel: *origin}
		newBaseURL := "https://leak.example.com"
		updated.BaseURL = &newBaseURL

		assert.True(t, channelHasSensitiveChanges(&updated, origin, map[string]any{"base_url": newBaseURL}))
	})

	t.Run("header override change", func(t *testing.T) {
		updated := PatchChannel{Channel: *origin}
		newHeaderOverride := `{"X-Key":"{api_key}"}`
		updated.HeaderOverride = &newHeaderOverride

		assert.True(t, channelHasSensitiveChanges(&updated, origin, map[string]any{"header_override": newHeaderOverride}))
	})

	t.Run("omitted sensitive fields do not use zero values", func(t *testing.T) {
		updated := PatchChannel{}
		updated.Id = origin.Id
		updated.Priority = origin.Priority

		assert.False(t, channelHasSensitiveChanges(&updated, origin, map[string]any{"priority": 10}))
	})

	t.Run("unknown field fails closed", func(t *testing.T) {
		updated := PatchChannel{Channel: *origin}

		assert.True(t, channelHasSensitiveChanges(&updated, origin, map[string]any{"future_secret_field": "x"}))
	})

	t.Run("status is operational", func(t *testing.T) {
		updated := PatchChannel{Channel: *origin}
		updated.Status = common.ChannelStatusManuallyDisabled

		assert.False(t, channelHasSensitiveChanges(&updated, origin, map[string]any{"status": updated.Status}))
	})

	t.Run("read-only fields are ignored by sensitivity check", func(t *testing.T) {
		updated := PatchChannel{Channel: *origin}
		updated.Balance = 99
		updated.UsedQuota = 100
		updated.ResponseTime = 200

		assert.False(t, channelHasSensitiveChanges(&updated, origin, map[string]any{
			"balance":       updated.Balance,
			"used_quota":    updated.UsedQuota,
			"response_time": updated.ResponseTime,
		}))
	})
}

func TestClearChannelReadOnlyFields(t *testing.T) {
	channel := PatchChannel{Channel: model.Channel{
		CreatedTime:        11,
		TestTime:           22,
		ResponseTime:       33,
		Balance:            44.5,
		BalanceUpdatedTime: 55,
		UsedQuota:          66,
		Models:             "gpt-4o",
		Group:              "default",
	}}

	clearChannelReadOnlyFields(&channel, map[string]any{
		"created_time":         channel.CreatedTime,
		"test_time":            channel.TestTime,
		"response_time":        channel.ResponseTime,
		"balance":              channel.Balance,
		"balance_updated_time": channel.BalanceUpdatedTime,
		"used_quota":           channel.UsedQuota,
		"models":               channel.Models,
		"group":                channel.Group,
	})

	assert.Zero(t, channel.CreatedTime)
	assert.Zero(t, channel.TestTime)
	assert.Zero(t, channel.ResponseTime)
	assert.Zero(t, channel.Balance)
	assert.Zero(t, channel.BalanceUpdatedTime)
	assert.Zero(t, channel.UsedQuota)
	assert.Equal(t, "gpt-4o", channel.Models)
	assert.Equal(t, "default", channel.Group)
}

func TestUpdateChannelRejectsStatusField(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(
		http.MethodPut,
		"/api/channel/",
		bytes.NewBufferString(`{"id":1,"status":2}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	UpdateChannel(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.False(t, response.Success)
}

func TestChannelStatusValidation(t *testing.T) {
	assert.True(t, isManageableChannelStatus(common.ChannelStatusEnabled))
	assert.True(t, isManageableChannelStatus(common.ChannelStatusManuallyDisabled))
	assert.False(t, isManageableChannelStatus(common.ChannelStatusAutoDisabled))
	assert.False(t, isManageableChannelStatus(0))
}

// TestChannelFieldsAreClassified guards the fail-closed sensitivity check: every
// JSON field of PatchChannel (including the embedded model.Channel) must be listed
// in channelSensitiveFields, channelNonSensitiveFields, or
// channelOperationalFields. A newly added field that is left unclassified will
// fail this test, forcing a conscious permission decision instead of silently
// defaulting either way.
func TestChannelFieldsAreClassified(t *testing.T) {
	classified := func(name string) bool {
		if _, ok := channelSensitiveFields[name]; ok {
			return true
		}
		if _, ok := channelNonSensitiveFields[name]; ok {
			return true
		}
		if _, ok := channelOperationalFields[name]; ok {
			return true
		}
		_, ok := channelReadOnlyFields[name]
		return ok
	}

	var collect func(rt reflect.Type) []string
	collect = func(rt reflect.Type) []string {
		var names []string
		for i := 0; i < rt.NumField(); i++ {
			field := rt.Field(i)
			if field.Anonymous && field.Type.Kind() == reflect.Struct {
				names = append(names, collect(field.Type)...)
				continue
			}
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name == "" || name == "-" {
				continue
			}
			names = append(names, name)
		}
		return names
	}

	for _, name := range collect(reflect.TypeFor[PatchChannel]()) {
		assert.Truef(t, classified(name),
			"channel field %q is not classified; add it to channelSensitiveFields, channelNonSensitiveFields, channelOperationalFields, or channelReadOnlyFields in channel_authz.go", name)
	}
}

// Header override values and proxy credentials are secrets: readers without
// channel.secret_view get placeholders, and an edit that sends a placeholder back
// keeps the stored value instead of saving the placeholder.
func TestChannelSecretsAreRedactedWithoutSecretViewAndSurviveEdits(t *testing.T) {
	setupTaskPluginBindChannelTest(t)
	const (
		storedHeaders = `{"Authorization":"Bearer sk-upstream-secret","X-Api-Key":"key-secret","*":true}`
		storedSetting = `{"force_format":true,"proxy":"http://proxy-user:proxy-pass@proxy.example:8080"}`
		storedParams  = `{"operations":[{"mode":"set_header","path":"Authorization","value":"Bearer sk-param-secret"},{"mode":"set","path":"temperature","value":0.2}]}`
	)
	headerOverride, setting, paramOverride := storedHeaders, storedSetting, storedParams
	channel := model.Channel{
		Type: 1, Status: common.ChannelStatusEnabled, Name: "secret-channel", Models: "gpt-4o", Group: "default",
		Key: "sk-channel", HeaderOverride: &headerOverride, Setting: &setting, ParamOverride: &paramOverride,
	}
	require.NoError(t, channel.Insert())

	getChannel := func(role int) model.Channel {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("id", 2)
		ctx.Set("role", role)
		ctx.Params = gin.Params{{Key: "id", Value: fmt.Sprint(channel.Id)}}
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/channel/"+fmt.Sprint(channel.Id), nil)
		GetChannel(ctx)
		var response struct {
			Success bool          `json:"success"`
			Data    model.Channel `json:"data"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
		require.True(t, response.Success, recorder.Body.String())
		return response.Data
	}
	stored := func() *model.Channel {
		current, err := model.GetChannelById(channel.Id, true)
		require.NoError(t, err)
		return current
	}

	redacted := getChannel(common.RoleAdminUser)
	require.NotNil(t, redacted.HeaderOverride)
	require.NotNil(t, redacted.Setting)
	assert.JSONEq(t, `{"Authorization":"__redacted__","X-Api-Key":"__redacted__","*":true}`, *redacted.HeaderOverride)
	assert.JSONEq(t, `{"force_format":true,"proxy":"http://__redacted__:__redacted__@proxy.example:8080"}`, *redacted.Setting)
	require.NotNil(t, redacted.ParamOverride)
	assert.JSONEq(t, `{"operations":[{"mode":"set_header","path":"Authorization","value":"__redacted__"},{"mode":"set","path":"temperature","value":0.2}]}`, *redacted.ParamOverride)

	full := getChannel(common.RoleRootUser)
	assert.Equal(t, storedHeaders, *full.HeaderOverride)
	assert.Equal(t, storedSetting, *full.Setting)
	assert.Equal(t, storedParams, *full.ParamOverride)

	// Saving the redacted form unchanged is not a secret change and keeps the stored values.
	body, err := common.Marshal(map[string]any{
		"id": channel.Id, "models": "gpt-4o,gpt-4o-mini",
		"header_override": *redacted.HeaderOverride, "setting": *redacted.Setting,
		"param_override": *redacted.ParamOverride,
	})
	require.NoError(t, err)
	response := putUpdateChannel(t, 2, common.RoleAdminUser, string(body))
	assert.Contains(t, response.Body.String(), `"success":true`)
	assert.NotContains(t, response.Body.String(), "sk-upstream-secret")
	assert.NotContains(t, response.Body.String(), "proxy-pass")
	assert.NotContains(t, response.Body.String(), "sk-param-secret")
	assert.Equal(t, storedHeaders, *stored().HeaderOverride)
	assert.Equal(t, storedSetting, *stored().Setting)
	assert.Equal(t, storedParams, *stored().ParamOverride)
	assert.Equal(t, "gpt-4o,gpt-4o-mini", stored().Models)

	// Editing one header keeps the redacted ones.
	body, err = common.Marshal(map[string]any{
		"id":              channel.Id,
		"header_override": `{"Authorization":"__redacted__","X-Api-Key":"new-key","*":true}`,
	})
	require.NoError(t, err)
	response = putUpdateChannel(t, 1, common.RoleRootUser, string(body))
	assert.Contains(t, response.Body.String(), `"success":true`)
	assert.JSONEq(t, `{"Authorization":"Bearer sk-upstream-secret","X-Api-Key":"new-key","*":true}`, *stored().HeaderOverride)

	// Editing another operation keeps the redacted set_header value.
	body, err = common.Marshal(map[string]any{
		"id":             channel.Id,
		"param_override": `{"operations":[{"mode":"set_header","path":"Authorization","value":"__redacted__"},{"mode":"set","path":"temperature","value":0.5}]}`,
	})
	require.NoError(t, err)
	response = putUpdateChannel(t, 1, common.RoleRootUser, string(body))
	assert.Contains(t, response.Body.String(), `"success":true`)
	storedParamsEdited := `{"operations":[{"mode":"set_header","path":"Authorization","value":"Bearer sk-param-secret"},{"mode":"set","path":"temperature","value":0.5}]}`
	assert.JSONEq(t, storedParamsEdited, *stored().ParamOverride)

	// A placeholder with no stored value behind it, a placeholder edited into a longer value, or
	// proxy credentials moved to another host, are rejected instead of being saved or sent upstream.
	for _, edit := range []map[string]any{
		{"id": channel.Id, "header_override": `{"X-Renamed":"__redacted__"}`},
		{"id": channel.Id, "header_override": `{"Authorization":"Bearer __redacted__","X-Api-Key":"new-key","*":true}`},
		{"id": channel.Id, "setting": `{"force_format":true,"proxy":"http://__redacted__:__redacted__@attacker.example:8080"}`},
		{"id": channel.Id, "param_override": `{"operations":[{"mode":"set_header","path":"X-Renamed","value":"__redacted__"}]}`},
		{"id": channel.Id, "param_override": `{"operations":[{"mode":"set","path":"temperature","value":0.5},{"mode":"set_header","path":"Authorization","value":"__redacted__"}]}`},
		{"id": channel.Id, "param_override": `{"operations":[{"mode":"set_header","path":"Authorization","value":"Bearer __redacted__"},{"mode":"set","path":"temperature","value":0.5}]}`},
	} {
		body, err = common.Marshal(edit)
		require.NoError(t, err)
		response = putUpdateChannel(t, 1, common.RoleRootUser, string(body))
		assert.Contains(t, response.Body.String(), `"success":false`)
		assert.Contains(t, response.Body.String(), "Redacted channel secrets cannot be saved")
	}
	assert.JSONEq(t, `{"Authorization":"Bearer sk-upstream-secret","X-Api-Key":"new-key","*":true}`, *stored().HeaderOverride)
	assert.Equal(t, storedSetting, *stored().Setting)
	assert.JSONEq(t, storedParamsEdited, *stored().ParamOverride)

	// A new channel has no stored value behind a placeholder copied from a redacted read.
	for _, created := range []map[string]any{
		{"type": 1, "name": "copied-headers", "key": "sk", "models": "gpt-4o", "group": "default", "header_override": *redacted.HeaderOverride},
		{"type": 1, "name": "copied-proxy", "key": "sk", "models": "gpt-4o", "group": "default", "setting": *redacted.Setting},
		{"type": 1, "name": "copied-params", "key": "sk", "models": "gpt-4o", "group": "default", "param_override": *redacted.ParamOverride},
	} {
		body, err = common.Marshal(map[string]any{"mode": "single", "channel": created})
		require.NoError(t, err)
		response = postAddChannel(t, 1, common.RoleRootUser, string(body))
		assert.Contains(t, response.Body.String(), `"success":false`)
		assert.Contains(t, response.Body.String(), "Redacted channel secrets cannot be saved")
		var count int64
		require.NoError(t, model.DB.Model(&model.Channel{}).Where("name = ?", created["name"]).Count(&count).Error)
		assert.Zero(t, count, created["name"])
	}
}
