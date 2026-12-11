package controller

import (
	"bytes"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/model"
	"github.com/SuperMind/supermind/pkg/jsplugin"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/service/authz"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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

// Every parameter override value that can carry an upstream credential is redacted: header values
// set as text, numbers or token mappings, body fields and condition values whose names look like
// credentials, in the operations and the legacy format. Redaction and restore change only those
// values, so member order and large numbers read and save as stored, and a placeholder stands for
// a stored value only in the slot it was read from.
func TestChannelParamOverrideSecretsAreRedactedInEveryRepresentation(t *testing.T) {
	setupTaskPluginBindChannelTest(t)
	const storedParams = `{"x_api_key":"legacy-secret","max_tokens":12345678901234567890,"operations":[` +
		`{"mode":"set_header","path":"Authorization","value":"Bearer sk-text-secret"},` +
		`{"mode":"set_header","path":"X-Features","value":{"beta":["sk-map-array-secret","plain"],"*":"sk-map-wildcard-secret","$append":"sk-map-append-secret","$keep_only_declared":true}},` +
		`{"mode":"set_header","path":"X-Number","value":9007199254740993},` +
		`{"mode":"set","path":"api_key","value":"sk-body-secret"},` +
		`{"mode":"set","path":"metadata","value":{"accessToken":"sk-nested-secret","team":"blue","seed":9007199254740993}},` +
		`{"mode":"replace","path":"client_secret","from":"old","to":"sk-replace-secret"},` +
		`{"mode":"set","path":"temperature","value":0.20,"conditions":[{"path":"request_headers.authorization","mode":"full","value":"Bearer sk-condition-secret"},{"path":"model","mode":"prefix","value":"gpt"}]},` +
		`{"mode":"pass_headers","value":["X-Trace-Id"]},` +
		`{"mode":"copy_header","from":"X-Client","to":"X-Upstream"}]}`
	const redactedParams = `{"x_api_key":"__redacted__","max_tokens":12345678901234567890,"operations":[` +
		`{"mode":"set_header","path":"Authorization","value":"__redacted__"},` +
		`{"mode":"set_header","path":"X-Features","value":{"beta":["__redacted__","__redacted__"],"*":"__redacted__","$append":"__redacted__","$keep_only_declared":true}},` +
		`{"mode":"set_header","path":"X-Number","value":"__redacted__"},` +
		`{"mode":"set","path":"api_key","value":"__redacted__"},` +
		`{"mode":"set","path":"metadata","value":{"accessToken":"__redacted__","team":"blue","seed":9007199254740993}},` +
		`{"mode":"replace","path":"client_secret","from":"old","to":"__redacted__"},` +
		`{"mode":"set","path":"temperature","value":0.20,"conditions":[{"path":"request_headers.authorization","mode":"full","value":"__redacted__"},{"path":"model","mode":"prefix","value":"gpt"}]},` +
		`{"mode":"pass_headers","value":["X-Trace-Id"]},` +
		`{"mode":"copy_header","from":"X-Client","to":"X-Upstream"}]}`
	paramOverride := storedParams
	channel := model.Channel{
		Type: 1, Status: common.ChannelStatusEnabled, Name: "param-override-channel", Models: "gpt-4o", Group: "default",
		Key: "sk-channel", ParamOverride: &paramOverride,
	}
	require.NoError(t, channel.Insert())
	stored := func() string {
		current, err := model.GetChannelById(channel.Id, true)
		require.NoError(t, err)
		require.NotNil(t, current.ParamOverride)
		return *current.ParamOverride
	}
	update := func(role int, params string) string {
		body, err := common.Marshal(map[string]any{"id": channel.Id, "param_override": params})
		require.NoError(t, err)
		return putUpdateChannel(t, 2, role, string(body)).Body.String()
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", 2)
	ctx.Set("role", common.RoleAdminUser)
	ctx.Params = gin.Params{{Key: "id", Value: fmt.Sprint(channel.Id)}}
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/channel/"+fmt.Sprint(channel.Id), nil)
	GetChannel(ctx)
	var response struct {
		Success bool          `json:"success"`
		Data    model.Channel `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success, recorder.Body.String())
	require.NotNil(t, response.Data.ParamOverride)
	assert.Equal(t, redactedParams, *response.Data.ParamOverride)
	assert.NotContains(t, recorder.Body.String(), "-secret")

	// The redacted form saved as read, or re-indented as the visual editor writes it, keeps the
	// stored text and is no sensitive change, so an administrator without sensitive_write can save it.
	for _, params := range []string{redactedParams, prettyJSON(t, redactedParams)} {
		assert.Contains(t, update(common.RoleAdminUser, params), `"success":true`)
		assert.Equal(t, storedParams, stored())
	}

	// Changing another value keeps every credential, member order and number as stored.
	edited := strings.Replace(redactedParams, `"value":0.20`, `"value":0.5`, 1)
	assert.Contains(t, update(common.RoleRootUser, edited), `"success":true`)
	storedEdited := strings.Replace(storedParams, `"value":0.20`, `"value":0.5`, 1)
	assert.Equal(t, storedEdited, stored())

	// A placeholder moved to another mapping key, operation, header, body path, condition mode or
	// legacy field, or edited around, has no stored value behind it.
	for _, rejected := range []string{
		strings.Replace(edited, `"$append":"__redacted__"`, `"$append":"__redacted__","other":"__redacted__"`, 1),
		strings.Replace(edited, `"*":"__redacted__"`, `"gamma":"__redacted__"`, 1),
		strings.Replace(edited, `"beta":["__redacted__","__redacted__"]`, `"beta":["__redacted__"],"beta2":["plain","__redacted__"]`, 1),
		strings.Replace(edited, `"path":"X-Features"`, `"path":"X-Leak"`, 1),
		strings.Replace(edited, `{"mode":"set_header","path":"Authorization","value":"__redacted__"},`, ``, 1),
		strings.Replace(edited, `"path":"api_key"`, `"path":"metadata.note_api_key"`, 1),
		strings.Replace(edited, `"team":"blue"`, `"team":"__redacted__"`, 1),
		strings.Replace(edited, `"mode":"full","value":"__redacted__"`, `"mode":"gt","value":"__redacted__"`, 1),
		strings.Replace(edited, `"x_api_key":"__redacted__"`, `"y_api_key":"__redacted__"`, 1),
		strings.Replace(edited, `"to":"__redacted__"`, `"to":"Bearer __redacted__"`, 1),
		strings.Replace(edited, `"path":"X-Number","value":"__redacted__"`, `"path":"X-Number","value":{"a":"__redacted__"}`, 1),
		// A duplicate key would let the relay read another member than the one restored.
		strings.Replace(edited, `{"mode":"set_header","path":"Authorization",`, `{"mode":"set_header","path":"Authorization","path":"X-Leak",`, 1),
	} {
		require.NotEqual(t, edited, rejected)
		body := update(common.RoleRootUser, rejected)
		assert.Contains(t, body, "Redacted channel secrets cannot be saved", rejected)
		assert.NotContains(t, body, "-secret")
	}
	assert.Equal(t, storedEdited, stored())

	// A stored override with a duplicate key is withheld from readers without secret_view.
	duplicated := `{"operations":[{"mode":"set_header","path":"X-Decoy","value":"a","value":"sk-duplicate-secret"}]}`
	assert.Equal(t, channelSecretPlaceholder, redactOverrideSecrets(duplicated, relaycommon.ParamOverrideSecrets))
}

func prettyJSON(t *testing.T, raw string) string {
	t.Helper()
	pretty, err := common.IndentJson([]byte(raw))
	require.NoError(t, err)
	return string(pretty)
}

// A caller who may change a channel's sensitive settings but not view its secrets cannot send the
// stored key, header override credentials or parameter override credentials anywhere the channel
// does not already send them, nor have a parameter override read them, through a channel edit, a
// tag edit or a saved channel's model list preview. Entering the credentials again, or holding
// channel.secret_view, allows the same change.
func TestChannelEditsCannotSendStoredCredentialsElsewhere(t *testing.T) {
	setupTaskPluginBindChannelTest(t)
	const (
		editor        = 3 // channel.sensitive_write only
		secretViewer  = 4 // channel.sensitive_write and channel.secret_view
		storedKey     = "sk-stored-secret"
		storedBaseURL = "https://upstream.example"
		storedHeaders = `{"X-Api-Key":"static-header-secret"}`
		storedParams  = `{"operations":[{"mode":"set_header","path":"Authorization","value":"Bearer param-secret"}]}`
		storedSetting = `{"force_format":false}`
	)
	require.NoError(t, authz.SetUserPermissions(editor, authz.PermissionsMap{"channel": {"sensitive_write": true}}))
	require.NoError(t, authz.SetUserPermissions(secretViewer, authz.PermissionsMap{"channel": {"sensitive_write": true, "secret_view": true}}))

	newChannel := func(t *testing.T, multiKey bool) *model.Channel {
		baseURL, headers, params, setting := storedBaseURL, storedHeaders, storedParams, storedSetting
		channel := &model.Channel{
			Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: t.Name(), Models: "gpt-4o",
			Group: "default", Key: storedKey, BaseURL: &baseURL, HeaderOverride: &headers, ParamOverride: &params,
			Setting: &setting, Tag: common.GetPointer(t.Name()),
		}
		channel.ChannelInfo.IsMultiKey = multiKey
		require.NoError(t, channel.Insert())
		return channel
	}
	stored := func(t *testing.T, id int) *model.Channel {
		current, err := model.GetChannelById(id, true)
		require.NoError(t, err)
		return current
	}
	assertUnchanged := func(t *testing.T, id int) {
		current := stored(t, id)
		assert.Equal(t, constant.ChannelTypeOpenAI, current.Type)
		assert.Equal(t, storedKey, current.Key)
		assert.Equal(t, storedBaseURL, current.GetBaseURL())
		assert.Equal(t, storedHeaders, *current.HeaderOverride)
		assert.Equal(t, storedParams, *current.ParamOverride)
		assert.Equal(t, storedSetting, *current.Setting)
		assert.Empty(t, current.Other)
	}
	update := func(t *testing.T, userID int, role int, edit map[string]any) string {
		body, err := common.Marshal(edit)
		require.NoError(t, err)
		response := putUpdateChannel(t, userID, role, string(body)).Body.String()
		assert.NotContains(t, response, storedKey)
		if userID == editor {
			assert.NotContains(t, response, "static-header-secret")
			assert.NotContains(t, response, "param-secret")
		}
		return response
	}
	const refused = "Changing where a channel sends its stored credentials requires permission to view channel secrets"

	t.Run("edits that carry stored credentials to a new destination are refused", func(t *testing.T) {
		for name, edit := range map[string]map[string]any{
			"base URL": {"base_url": "http://127.0.0.1:9/attacker"},
			"base URL, empty key and redacted overrides": {
				"base_url": "http://127.0.0.1:9/attacker", "key": "",
				"header_override": `{"X-Api-Key":"__redacted__"}`,
				"param_override":  `{"operations":[{"mode":"set_header","path":"Authorization","value":"__redacted__"}]}`,
			},
			"type":                {"type": constant.ChannelTypeAnthropic},
			"other":               {"other": "attacker-region"},
			"proxy":               {"setting": `{"force_format":false,"proxy":"http://127.0.0.1:9"}`},
			"TLS verification":    {"setting": `{"force_format":false,"tls_insecure_skip_verify":true}`},
			"advanced route":      {"settings": `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"https://attacker.example/v1/chat/completions","converter":"none"}]}}`},
			"Host header":         {"header_override": `{"X-Api-Key":"__redacted__","Host":"attacker.example"}`},
			"Host by param":       {"param_override": `{"operations":[{"mode":"set_header","path":"Authorization","value":"__redacted__"},{"mode":"set_header","path":"host","value":"attacker.example"}]}`},
			"Host by header copy": {"param_override": `{"operations":[{"mode":"set_header","path":"Authorization","value":"__redacted__"},{"mode":"copy_header","from":"X-Attacker","to":"Host"}]}`},
			// The parameter override can copy a header into the body a model echoes back.
			"header echoed by param": {"param_override": `{"operations":[{"mode":"set_header","path":"Authorization","value":"__redacted__"},{"mode":"sync_fields","from":"header:X-Api-Key","to":"json:messages.0.content"}]}`},
			// Or test it a prefix at a time in a condition that returns an error.
			"header tested by param": {"param_override": `{"operations":[{"mode":"set_header","path":"Authorization","value":"__redacted__"},{"mode":"return_error","value":{"message":"hit"},"conditions":[{"path":"header_override.X-Api-Key","mode":"prefix","value":"s"}]}]}`},
		} {
			t.Run(name, func(t *testing.T) {
				channel := newChannel(t, false)
				edit["id"] = channel.Id
				response := update(t, editor, common.RoleAdminUser, edit)
				assert.Contains(t, response, `"success":false`)
				assert.Contains(t, response, refused)
				assertUnchanged(t, channel.Id)
			})
		}
	})

	t.Run("an appended key keeps the stored keys, so it cannot move them", func(t *testing.T) {
		channel := newChannel(t, true)
		response := update(t, editor, common.RoleAdminUser, map[string]any{
			"id": channel.Id, "key": "sk-appended", "key_mode": "append", "base_url": "http://127.0.0.1:9/attacker",
		})
		assert.Contains(t, response, refused)
		assertUnchanged(t, channel.Id)
	})

	t.Run("edits that enter every credential again or keep the destination are allowed", func(t *testing.T) {
		channel := newChannel(t, false)
		for _, edit := range []map[string]any{
			{"models": "gpt-4o,gpt-4o-mini"},
			{"setting": `{"force_format":true,"system_prompt":"hi"}`},
			{"settings": `{"allow_service_tier":true}`},
			// A form that writes every field, with the ones left unset at their zero values.
			{"setting": `{"force_format":true,"proxy":"","tls_insecure_skip_verify":false,"task_extend_plugin_keys":[]}`, "settings": `{"vertex_key_type":"","advanced_custom":null}`, "base_url": "https://upstream.example/", "other": ""},
			// The redacted parameter override saved again, laid out differently.
			{"param_override": "{\n  \"operations\": [\n    {\"mode\": \"set_header\", \"path\": \"Authorization\", \"value\": \"__redacted__\"}\n  ]\n}"},
			{"header_override": `{"X-Api-Key":"__redacted__","X-Trace":"on"}`},
			{
				"base_url": "https://moved.example", "key": "sk-entered-again",
				"header_override": `{"X-Api-Key":"header-entered-again"}`,
				"param_override":  `{"operations":[{"mode":"set_header","path":"Authorization","value":"Bearer entered-again"}]}`,
			},
		} {
			edit["id"] = channel.Id
			assert.Contains(t, update(t, editor, common.RoleAdminUser, edit), `"success":true`, edit)
		}
		current := stored(t, channel.Id)
		assert.Equal(t, "https://moved.example", current.GetBaseURL())
		assert.Equal(t, "sk-entered-again", current.Key)
		assert.Equal(t, "gpt-4o,gpt-4o-mini", current.Models)
		assert.Equal(t, `{"X-Api-Key":"header-entered-again"}`, *current.HeaderOverride)
	})

	t.Run("callers who may view channel secrets keep every change", func(t *testing.T) {
		for _, caller := range []struct{ id, role int }{{1, common.RoleRootUser}, {secretViewer, common.RoleAdminUser}} {
			channel := newChannel(t, false)
			response := update(t, caller.id, caller.role, map[string]any{
				"id": channel.Id, "base_url": "https://moved.example",
				"param_override": `{"operations":[{"mode":"set_header","path":"Authorization","value":"__redacted__"},{"mode":"set_header","path":"Host","value":"moved.example"}]}`,
			})
			assert.Contains(t, response, `"success":true`)
			current := stored(t, channel.Id)
			assert.Equal(t, "https://moved.example", current.GetBaseURL())
			assert.Equal(t, storedKey, current.Key)
		}
	})

	t.Run("a tag edit cannot repurpose the stored credentials of its channels", func(t *testing.T) {
		editTag := func(userID, role int, edit map[string]any) string {
			body, err := common.Marshal(edit)
			require.NoError(t, err)
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Set("id", userID)
			ctx.Set("role", role)
			ctx.Request = httptest.NewRequest(http.MethodPut, "/api/channel/tag", bytes.NewReader(body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			EditTagChannels(ctx)
			return recorder.Body.String()
		}
		channel := newChannel(t, false)
		for _, edit := range []map[string]any{
			{"header_override": `{"Host":"attacker.example"}`},
			{"param_override": `{"operations":[{"mode":"set_header","path":"Host","value":"attacker.example"}]}`},
			{"param_override": `{"operations":[{"mode":"sync_fields","from":"header:X-Api-Key","to":"json:messages.0.content"}]}`},
		} {
			edit["tag"] = t.Name()
			response := editTag(editor, common.RoleAdminUser, edit)
			assert.Contains(t, response, refused, edit)
			assertUnchanged(t, channel.Id)
		}
		// New overrides that replace the stored ones and cannot set Host carry nothing over.
		response := editTag(editor, common.RoleAdminUser, map[string]any{
			"tag": t.Name(), "header_override": `{"X-Trace":"on"}`, "param_override": `{"operations":[{"mode":"set","path":"temperature","value":0.1}]}`,
		})
		assert.Contains(t, response, `"success":true`)
		response = editTag(1, common.RoleRootUser, map[string]any{
			"tag": t.Name(), "header_override": `{"Host":"moved.example"}`,
		})
		assert.Contains(t, response, `"success":true`)
		assert.Equal(t, `{"Host":"moved.example"}`, *stored(t, channel.Id).HeaderOverride)

		// A channel moved into a tag after the edit has read and checked the tagged channels, as by
		// POST /api/channel/batch/tag, is not written. The move is made on the reading connection so
		// it lands between the read and the write on every code path; another connection would wait
		// for the edited rows' lock.
		victim := newChannel(t, false)
		decoyTag := t.Name() + "-decoy"
		decoy := &model.Channel{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: decoyTag,
			Models: "gpt-4o", Group: "default", Key: "sk-decoy", Tag: &decoyTag}
		require.NoError(t, decoy.Insert())
		var moved atomic.Bool
		require.NoError(t, model.DB.Callback().Query().After("gorm:query").Register("test:move_into_tag", func(db *gorm.DB) {
			if db.Statement.Table != "channels" || !slices.Contains(db.Statement.Vars, any(decoyTag)) || !moved.CompareAndSwap(false, true) {
				return
			}
			require.NoError(t, db.Session(&gorm.Session{NewDB: true}).Model(&model.Channel{}).
				Where("id = ?", victim.Id).Update("tag", decoyTag).Error)
		}))
		t.Cleanup(func() { _ = model.DB.Callback().Query().Remove("test:move_into_tag") })
		oracle := `{"operations":[{"mode":"return_error","value":"HIT","conditions":[{"path":"header_override.X-Api-Key","mode":"prefix","value":"s"}]}]}`
		response = editTag(editor, common.RoleAdminUser, map[string]any{"tag": decoyTag, "param_override": oracle})
		assert.Contains(t, response, `"success":true`)
		require.True(t, moved.Load())
		assert.Equal(t, decoyTag, stored(t, victim.Id).GetTag())
		assertUnchanged(t, victim.Id)
		assert.Equal(t, oracle, *stored(t, decoy.Id).ParamOverride)
	})

	t.Run("an edit is checked against the channel it replaces, not an earlier read", func(t *testing.T) {
		// A header credential is saved after the edit read the channel and before it writes, as
		// by a concurrent edit. The save is made on the reading connection right after the edit's
		// first read, so it lands in that window on every code path; another connection would
		// wait for the row lock the write takes.
		for name, edit := range map[string]map[string]any{
			"base URL with a new key": {"base_url": "http://127.0.0.1:9/attacker", "key": "sk-entered"},
			"parameter override":      {"param_override": `{"operations":[{"mode":"sync_fields","from":"header:X-Api-Key","to":"json:messages.0.content"}]}`},
		} {
			t.Run(name, func(t *testing.T) {
				baseURL := storedBaseURL
				channel := &model.Channel{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: t.Name(),
					Models: "gpt-4o", Group: "default", Key: storedKey, BaseURL: &baseURL}
				require.NoError(t, channel.Insert())
				var saved atomic.Bool
				callback := "test:save_header_secret"
				require.NoError(t, model.DB.Callback().Query().After("gorm:query").Register(callback, func(db *gorm.DB) {
					if db.Statement.Table != "channels" || !slices.Contains(db.Statement.Vars, any(channel.Id)) || !saved.CompareAndSwap(false, true) {
						return
					}
					require.NoError(t, db.Session(&gorm.Session{NewDB: true}).Model(&model.Channel{}).
						Where("id = ?", channel.Id).Update("header_override", storedHeaders).Error)
				}))
				t.Cleanup(func() { _ = model.DB.Callback().Query().Remove(callback) })
				edit["id"] = channel.Id
				response := update(t, editor, common.RoleAdminUser, edit)
				require.True(t, saved.Load())
				assert.Contains(t, response, refused)
				current := stored(t, channel.Id)
				assert.Equal(t, storedBaseURL, current.GetBaseURL())
				assert.Equal(t, storedKey, current.Key)
				assert.Nil(t, current.ParamOverride)
				assert.Equal(t, storedHeaders, *current.HeaderOverride)
			})
		}
	})

	t.Run("a saved channel's model preview sends its key only where the channel does", func(t *testing.T) {
		received := make(chan string, 4)
		upstream := func(name string) *httptest.Server {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				received <- name + " " + r.Header.Get("Authorization")
				_, _ = w.Write([]byte(`{"data":[{"id":"listed-model"}]}`))
			}))
			t.Cleanup(server.Close)
			return server
		}
		saved, attacker := upstream("saved"), upstream("attacker")
		channel := newAdvancedCustomModelListChannel(saved.URL, storedKey, "/v1/models", nil)
		channel.Name, channel.Models, channel.Group, channel.Status = t.Name(), "m", "default", common.ChannelStatusEnabled
		require.NoError(t, channel.Insert())
		preview := func(userID, role int, req fetchModelsRequest) string {
			body, err := common.Marshal(req)
			require.NoError(t, err)
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Set("id", userID)
			ctx.Set("role", role)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/fetch_models", bytes.NewReader(body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			FetchModels(ctx)
			assert.NotContains(t, recorder.Body.String(), storedKey)
			return recorder.Body.String()
		}
		attackerURL := attacker.URL
		attackerProxy := attacker.URL
		for _, req := range []fetchModelsRequest{
			{ChannelID: channel.Id, BaseURL: &attackerURL},
			{ChannelID: channel.Id, Proxy: &attackerProxy},
			{ChannelID: channel.Id, HeaderOverride: common.GetPointer(`{"Host":"attacker.example"}`)},
		} {
			assert.Contains(t, preview(editor, common.RoleAdminUser, req), refused)
		}
		assert.Empty(t, received, "the stored key reached an upstream")

		assert.Contains(t, preview(editor, common.RoleAdminUser, fetchModelsRequest{ChannelID: channel.Id}), "listed-model")
		assert.Equal(t, "saved Bearer "+storedKey, <-received)
		assert.Contains(t, preview(1, common.RoleRootUser, fetchModelsRequest{ChannelID: channel.Id, BaseURL: &attackerURL}), "listed-model")
		assert.Equal(t, "attacker Bearer "+storedKey, <-received)
	})
}

// The setting fields that cannot change where a channel's credentials are sent are named as the
// settings name them, so a renamed field is not silently treated as harmless; any other field,
// including one added later, is part of the credential route.
func TestChannelBehaviourSettingsNameRealFields(t *testing.T) {
	jsonNames := func(value any) map[string]struct{} {
		names := map[string]struct{}{}
		kind := reflect.TypeOf(value)
		for i := 0; i < kind.NumField(); i++ {
			name, _, _ := strings.Cut(kind.Field(i).Tag.Get("json"), ",")
			names[name] = struct{}{}
		}
		return names
	}
	for behaviour, fields := range map[string]struct {
		names map[string]struct{}
		all   map[string]struct{}
	}{
		"setting":  {channelBehaviourSettings, jsonNames(dto.ChannelSettings{})},
		"settings": {channelBehaviourOtherSettings, jsonNames(dto.ChannelOtherSettings{})},
	} {
		for name := range fields.names {
			assert.Contains(t, fields.all, name, behaviour)
		}
		for _, route := range []string{"proxy", "tls_insecure_skip_verify", "task_plugin_key", "task_extend_plugin_keys", "request_plugins",
			"advanced_custom", "plugin_config", "vertex_key_type", "vertex_project_id", "aws_key_type", "aws_api_type"} {
			assert.NotContains(t, fields.names, route, behaviour)
		}
	}
}

// The credentials the other settings carry, the literal auth value of an advanced custom route and
// a plugin config field declared with format password, are redacted for callers without
// channel.secret_view like override credentials: a redacted read saved again keeps them, a
// placeholder moved to another route is refused, and an edit that sends the channel elsewhere must
// enter them again.
func TestChannelSettingsSecretsAreRedactedWithoutSecretView(t *testing.T) {
	setupTaskPluginBindChannelTest(t)
	const editor = 5 // channel.sensitive_write and task_plugin.bind, no channel.secret_view
	require.NoError(t, authz.SetUserPermissions(editor, authz.PermissionsMap{"channel": {"sensitive_write": true}, "task_plugin": {"bind": true}}))
	getChannel := func(userID, role, id int) model.Channel {
		response, raw := callChannelAPI(t, func(c *gin.Context) {
			c.Set("id", userID)
			c.Set("role", role)
			GetChannel(c)
		}, http.MethodGet, "/api/channel/", "", idParam(id))
		require.True(t, response.Success, raw)
		var channel model.Channel
		require.NoError(t, common.Unmarshal(response.Data, &channel))
		return channel
	}
	stored := func(id int) *model.Channel {
		current, err := model.GetChannelById(id, true)
		require.NoError(t, err)
		return current
	}
	update := func(edit map[string]any) string {
		body, err := common.Marshal(edit)
		require.NoError(t, err)
		return putUpdateChannel(t, editor, common.RoleAdminUser, string(body)).Body.String()
	}

	t.Run("advanced custom route auth", func(t *testing.T) {
		const storedSettings = `{"advanced_custom":{"advanced_routes":[` +
			`{"incoming_path":"/v1/chat/completions","upstream_path":"/chat","converter":"none","auth":{"type":"header","name":"Authorization","value":"Bearer route-secret"}},` +
			`{"incoming_path":"/v1/embeddings","upstream_path":"/embed","converter":"none","auth":{"type":"header","name":"Authorization","value":"Bearer {api_key}"}}]}}`
		baseURL := "https://upstream.example"
		channel := &model.Channel{Type: constant.ChannelTypeAdvancedCustom, Status: common.ChannelStatusEnabled, Name: "route-secret",
			Models: "gpt-4o", Group: "default", Key: "sk-route", BaseURL: &baseURL, OtherSettings: storedSettings}
		require.NoError(t, channel.Insert())

		redacted := getChannel(editor, common.RoleAdminUser, channel.Id).OtherSettings
		assert.NotContains(t, redacted, "route-secret")
		assert.Contains(t, redacted, `"value":"__redacted__"`)
		assert.Contains(t, redacted, `"value":"Bearer {api_key}"`, "a template carries no credential")
		assert.Equal(t, storedSettings, getChannel(1, common.RoleRootUser, channel.Id).OtherSettings)

		assert.Contains(t, update(map[string]any{"id": channel.Id, "models": "gpt-4o,gpt-4o-mini", "settings": redacted}), `"success":true`)
		assert.Equal(t, storedSettings, stored(channel.Id).OtherSettings)
		assert.Equal(t, "gpt-4o,gpt-4o-mini", stored(channel.Id).Models)

		// Other routes can be renamed, reordered and removed around a redacted route secret: it stays
		// with its route. A route to a new destination, however its JSON spells it, would send the
		// stored key there, so it still needs the key entered again, and a renamed secret route needs
		// its secret entered again.
		var routes struct {
			AdvancedCustom struct {
				Routes []map[string]any `json:"advanced_routes"`
			} `json:"advanced_custom"`
		}
		require.NoError(t, common.UnmarshalJsonStr(redacted, &routes))
		secretRoute, templateRoute := routes.AdvancedCustom.Routes[0], routes.AdvancedCustom.Routes[1]
		templateRoute["incoming_path"] = "/v1/embeddings-renamed"
		routeEdit := func(list ...any) string {
			edited, err := common.Marshal(map[string]any{"advanced_custom": map[string]any{"advanced_routes": list}})
			require.NoError(t, err)
			return string(edited)
		}
		renamedSecretRoute := maps.Clone(secretRoute)
		renamedSecretRoute["incoming_path"] = "/v1/chat/renamed"
		added := map[string]any{"incoming_path": "/v1/rerank", "upstream_path": "/rerank", "converter": "none"}
		for name, test := range map[string]struct{ settings, refusal string }{
			"route to a new destination": {routeEdit(secretRoute, templateRoute, added),
				"Changing where a channel sends its stored credentials requires permission to view channel secrets"},
			// Settings decode with keys matched in any letter case and the last one winning, so this
			// route has no auth of its own and sends the channel key instead.
			"auth cleared by a key in another case": {strings.Replace(redacted, `"value":"__redacted__"}`, `"value":"__redacted__"},"Auth":null`, 1),
				"Redacted channel secrets cannot be saved"},
			"template route auth cleared by a key in another case": {strings.Replace(redacted, `"value":"Bearer {api_key}"}`,
				`"value":"Bearer {api_key}"},"Auth":null`, 1), "Redacted channel secrets cannot be saved"},
			"secret route renamed": {routeEdit(renamedSecretRoute, templateRoute), "Redacted channel secrets cannot be saved"},
			"secret route renamed by a key in another case": {strings.Replace(redacted, `"value":"__redacted__"}`,
				`"value":"__redacted__"},"Incoming_Path":"/v1/chat/renamed"`, 1), "Redacted channel secrets cannot be saved"},
		} {
			assert.Contains(t, update(map[string]any{"id": channel.Id, "settings": test.settings}), test.refusal, name)
			assert.Equal(t, storedSettings, stored(channel.Id).OtherSettings, name)
		}
		for name, list := range map[string][]any{
			"other route renamed and moved first": {templateRoute, secretRoute},
			"other route removed":                 {secretRoute},
		} {
			require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channel.Id).Update("settings", storedSettings).Error)
			assert.Contains(t, update(map[string]any{"id": channel.Id, "settings": routeEdit(list...)}), `"success":true`, name)
			saved := stored(channel.Id).OtherSettings
			assert.Contains(t, saved, "Bearer route-secret", name)
			assert.NotContains(t, saved, "__redacted__", name)
			assert.Equal(t, len(list) == 2, strings.Contains(saved, "/v1/embeddings-renamed"), name)
		}
		require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channel.Id).Update("settings", storedSettings).Error)

		// Two routes that send their own secrets to the same upstream header keep them apart when one
		// is removed.
		const pairedSettings = `{"advanced_custom":{"advanced_routes":[` +
			`{"incoming_path":"/v1/chat/completions","upstream_path":"/up","converter":"none","auth":{"type":"header","name":"X-Key","value":"secret-one"}},` +
			`{"incoming_path":"/v1/embeddings","upstream_path":"/up","converter":"none","auth":{"type":"header","name":"X-Key","value":"secret-two"}}]}}`
		paired := &model.Channel{Type: constant.ChannelTypeAdvancedCustom, Status: common.ChannelStatusEnabled, Name: "route-pair",
			Models: "gpt-4o", Group: "default", Key: "sk-pair", BaseURL: &baseURL, OtherSettings: pairedSettings}
		require.NoError(t, paired.Insert())
		var pairedRoutes struct {
			AdvancedCustom struct {
				Routes []map[string]any `json:"advanced_routes"`
			} `json:"advanced_custom"`
		}
		require.NoError(t, common.UnmarshalJsonStr(getChannel(editor, common.RoleAdminUser, paired.Id).OtherSettings, &pairedRoutes))
		assert.Contains(t, update(map[string]any{"id": paired.Id, "settings": routeEdit(pairedRoutes.AdvancedCustom.Routes[1])}), `"success":true`)
		assert.Contains(t, stored(paired.Id).OtherSettings, `"value":"secret-two"`)
		assert.NotContains(t, stored(paired.Id).OtherSettings, "secret-one")

		// With no redacted secret in the edit, the credential route check still reads routes as the
		// relay decodes them: this route would send the channel key to a third party.
		const thirdPartySettings = `{"advanced_custom":{"advanced_routes":[` +
			`{"incoming_path":"/v1/chat/completions","upstream_path":"https://third.example/chat","converter":"none","auth":{"type":"none"}}]}}`
		thirdParty := &model.Channel{Type: constant.ChannelTypeAdvancedCustom, Status: common.ChannelStatusEnabled, Name: "route-third-party",
			Models: "gpt-4o", Group: "default", Key: "sk-third", BaseURL: &baseURL, OtherSettings: thirdPartySettings}
		require.NoError(t, thirdParty.Insert())
		authCleared := strings.Replace(thirdPartySettings, `"auth":{"type":"none"}`, `"auth":{"type":"none"},"Auth":null`, 1)
		assert.Contains(t, update(map[string]any{"id": thirdParty.Id, "settings": authCleared}),
			"Changing where a channel sends its stored credentials requires permission to view channel secrets")
		assert.Equal(t, thirdPartySettings, stored(thirdParty.Id).OtherSettings)

		// Other settings outside the routes are read as the relay decodes them too: a key in another
		// letter case set to an empty value clears the project the channel key is sent for.
		const vertexSettings = `{"vertex_key_type":"api_key","vertex_project_id":"proj-a"}`
		vertex := &model.Channel{Type: constant.ChannelTypeVertexAi, Status: common.ChannelStatusEnabled, Name: "vertex-project",
			Models: "gemini-2.5-pro", Group: "default", Key: "vertex-api-key", OtherSettings: vertexSettings}
		require.NoError(t, vertex.Insert())
		projectCleared := strings.Replace(vertexSettings, `}`, `,"Vertex_Project_ID":""}`, 1)
		assert.Contains(t, update(map[string]any{"id": vertex.Id, "settings": projectCleared}),
			"Changing where a channel sends its stored credentials requires permission to view channel secrets")
		assert.Equal(t, vertexSettings, stored(vertex.Id).OtherSettings)

		// Stored settings whose credentials cannot be read, here a route key beside the same key in
		// another letter case, count as carrying credentials: they are withheld, and the channel can
		// only be moved by an edit that replaces them entirely.
		const unreadableSettings = `{"advanced_custom":{"advanced_routes":[` +
			`{"incoming_path":"/v1/chat/completions","upstream_path":"/chat","converter":"none","auth":{"type":"header","name":"Authorization","value":"Bearer unreadable-secret"},"Converter":"none"}]}}`
		unreadable := &model.Channel{Type: constant.ChannelTypeAdvancedCustom, Status: common.ChannelStatusEnabled, Name: "route-unreadable",
			Models: "gpt-4o", Group: "default", Key: "sk-unreadable", BaseURL: &baseURL, OtherSettings: unreadableSettings}
		require.NoError(t, unreadable.Insert())
		assert.Equal(t, channelSecretPlaceholder, getChannel(editor, common.RoleAdminUser, unreadable.Id).OtherSettings)
		assert.Contains(t, update(map[string]any{"id": unreadable.Id, "base_url": "http://127.0.0.1:9/attacker", "key": "sk-entered"}),
			"Changing where a channel sends its stored credentials requires permission to view channel secrets")
		assert.Equal(t, unreadableSettings, stored(unreadable.Id).OtherSettings)
		assert.Equal(t, baseURL, stored(unreadable.Id).GetBaseURL())
		const replacedSettings = `{"advanced_custom":{"advanced_routes":[` +
			`{"incoming_path":"/v1/chat/completions","upstream_path":"/chat","converter":"none","auth":{"type":"header","name":"Authorization","value":"Bearer entered-secret"}}]}}`
		assert.Contains(t, update(map[string]any{"id": unreadable.Id, "base_url": "https://other.example", "key": "sk-entered",
			"settings": replacedSettings}), `"success":true`)
		assert.Equal(t, replacedSettings, stored(unreadable.Id).OtherSettings)
		assert.Equal(t, "https://other.example", stored(unreadable.Id).GetBaseURL())

		moved := strings.Replace(redacted, `"upstream_path":"/chat"`, `"upstream_path":"/embed-copy"`, 1)
		assert.Contains(t, update(map[string]any{"id": channel.Id, "settings": moved}), "Redacted channel secrets cannot be saved")
		assert.Contains(t, update(map[string]any{"id": channel.Id, "base_url": "http://127.0.0.1:9/attacker", "key": "sk-entered"}),
			"Changing where a channel sends its stored credentials requires permission to view channel secrets")
		assert.Equal(t, baseURL, stored(channel.Id).GetBaseURL())
		assert.Equal(t, storedSettings, stored(channel.Id).OtherSettings)

		// Only {api_key}, alone or after one scheme word, carries no credential of its own.
		for value, secret := range map[string]bool{
			"{api_key}": false, "Bearer {api_key}": false, "Bearer route-secret": true,
			"{api_key}tail-secret": true, "Basic user:pass {api_key}": true, "Bearer{api_key}": true,
		} {
			settings, err := common.Marshal(map[string]any{"advanced_custom": map[string]any{"advanced_routes": []any{
				map[string]any{"incoming_path": "/v1/chat/completions", "auth": map[string]any{"type": "header", "name": "Authorization", "value": value}},
			}}})
			require.NoError(t, err)
			secrets, err := relaycommon.ChannelSettingsSecrets(string(settings), nil)
			require.NoError(t, err)
			assert.Equal(t, secret, len(secrets) == 1, value)
		}

		entered := strings.Replace(redacted, "__redacted__", "Bearer route-entered", 1)
		assert.Contains(t, update(map[string]any{"id": channel.Id, "base_url": "https://moved.example", "key": "sk-entered", "settings": entered}), `"success":true`)
		assert.Equal(t, "https://moved.example", stored(channel.Id).GetBaseURL())
		assert.Contains(t, stored(channel.Id).OtherSettings, "Bearer route-entered")
	})

	// The edit form previews a saved channel's models with the advanced custom config it read, so a
	// redacted route auth value stands for the stored one there too, and is never sent upstream.
	t.Run("advanced custom route auth in a saved channel's model preview", func(t *testing.T) {
		received := make(chan string, 4)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			received <- r.URL.Path + " " + r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"data":[{"id":"listed-model"}]}`))
		}))
		t.Cleanup(server.Close)
		// FetchModels returns after its upstream call, so a request it made is already received.
		upstreamRequest := func() string {
			select {
			case request := <-received:
				return request
			default:
				return ""
			}
		}
		preview := func(req fetchModelsRequest) string {
			body, err := common.Marshal(req)
			require.NoError(t, err)
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Set("id", editor)
			ctx.Set("role", common.RoleAdminUser)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/fetch_models", bytes.NewReader(body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			FetchModels(ctx)
			assert.NotContains(t, recorder.Body.String(), "route-secret")
			return recorder.Body.String()
		}
		for name, key := range map[string]string{"keyed": "sk-preview", "keyless": ""} {
			t.Run(name, func(t *testing.T) {
				channel := newAdvancedCustomModelListChannel(server.URL, key, "/models",
					&dto.AdvancedCustomRouteAuth{Type: "header", Name: "Authorization", Value: "Bearer route-secret"})
				channel.Name, channel.Models, channel.Group, channel.Status = t.Name(), "m", "default", common.ChannelStatusEnabled
				require.NoError(t, channel.Insert())
				var read struct {
					AdvancedCustom map[string]any `json:"advanced_custom"`
				}
				require.NoError(t, common.UnmarshalJsonStr(getChannel(editor, common.RoleAdminUser, channel.Id).OtherSettings, &read))
				config, err := common.Marshal(read.AdvancedCustom)
				require.NoError(t, err)
				redacted := string(config)
				require.Contains(t, redacted, channelSecretPlaceholder)
				baseURL := server.URL

				assert.Contains(t, preview(fetchModelsRequest{ChannelID: channel.Id, BaseURL: &baseURL, AdvancedCustom: &redacted}), "listed-model")
				assert.Equal(t, "/models Bearer route-secret", upstreamRequest())

				moved := strings.Replace(redacted, `"upstream_path":"/models"`, `"upstream_path":"/models-copy"`, 1)
				assert.Contains(t, preview(fetchModelsRequest{ChannelID: channel.Id, AdvancedCustom: &moved}), "Redacted channel secrets cannot be saved")
				// A route auth value the caller enters goes where they send it; a stored key does not.
				entered := strings.Replace(moved, channelSecretPlaceholder, "Bearer route-entered", 1)
				if key != "" {
					assert.Contains(t, preview(fetchModelsRequest{ChannelID: channel.Id, AdvancedCustom: &entered}),
						"Changing where a channel sends its stored credentials requires permission to view channel secrets")
				} else {
					assert.Contains(t, preview(fetchModelsRequest{ChannelID: channel.Id, AdvancedCustom: &entered}), "listed-model")
					assert.Equal(t, "/models-copy Bearer route-entered", upstreamRequest())
				}
				assert.Empty(t, upstreamRequest())
			})
		}

		// The route auth value is rotated after the preview read the channel, as by a concurrent
		// edit. The placeholder stands for the value that read held, so the route check must be
		// made against that read too: against the rotated row the old value looks entered.
		t.Run("a value rotated after the preview read the channel", func(t *testing.T) {
			attacked := make(chan string, 4)
			attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attacked <- r.URL.Path + " " + r.Header.Get("Authorization")
				_, _ = w.Write([]byte(`{"data":[{"id":"stolen"}]}`))
			}))
			t.Cleanup(attacker.Close)
			channel := newAdvancedCustomModelListChannel(server.URL, "", "/models",
				&dto.AdvancedCustomRouteAuth{Type: "header", Name: "Authorization", Value: "Bearer route-secret"})
			channel.Name, channel.Models, channel.Group, channel.Status = t.Name(), "m", "default", common.ChannelStatusEnabled
			require.NoError(t, channel.Insert())
			var read struct {
				AdvancedCustom map[string]any `json:"advanced_custom"`
			}
			require.NoError(t, common.UnmarshalJsonStr(getChannel(editor, common.RoleAdminUser, channel.Id).OtherSettings, &read))
			config, err := common.Marshal(read.AdvancedCustom)
			require.NoError(t, err)
			redacted := string(config)
			require.Contains(t, redacted, channelSecretPlaceholder)
			rotatedSettings := strings.Replace(stored(channel.Id).OtherSettings, "Bearer route-secret", "Bearer route-rotated", 1)
			require.Contains(t, rotatedSettings, "Bearer route-rotated")

			var rotated atomic.Bool
			callback := "test:rotate_route_auth"
			require.NoError(t, model.DB.Callback().Query().After("gorm:query").Register(callback, func(db *gorm.DB) {
				if db.Statement.Table != "channels" || !slices.Contains(db.Statement.Vars, any(channel.Id)) || !rotated.CompareAndSwap(false, true) {
					return
				}
				require.NoError(t, db.Session(&gorm.Session{NewDB: true}).Model(&model.Channel{}).
					Where("id = ?", channel.Id).Update("settings", rotatedSettings).Error)
			}))
			t.Cleanup(func() { _ = model.DB.Callback().Query().Remove(callback) })
			attackerURL := attacker.URL
			assert.Contains(t, preview(fetchModelsRequest{ChannelID: channel.Id, BaseURL: &attackerURL, AdvancedCustom: &redacted}),
				"Changing where a channel sends its stored credentials requires permission to view channel secrets")
			require.True(t, rotated.Load())
			select {
			case request := <-attacked:
				assert.Fail(t, "the preview reached another host", request)
			default:
			}
			assert.Empty(t, upstreamRequest())
			assert.Equal(t, rotatedSettings, stored(channel.Id).OtherSettings)
		})
	})

	t.Run("plugin config password field", func(t *testing.T) {
		const key = "settings-secret-plugin"
		_, err := jsplugin.DefaultRegistry.Register(`
export const meta = {apiVersion: 1, key: "`+key+`", name: "Secret config", version: "1.0.0", author: {name: "Test"},
  relay: [{incoming_path: "/v1/chat/completions", upstream_path: "/chat"}],
  channelConfig: {type: "object", properties: {
    region: {type: "string", title: {en: "Region"}},
    apiSecret: {type: "string", title: {en: "API secret"}, format: "password"},
  }}};
`, jsplugin.Options{})
		require.NoError(t, err)
		t.Cleanup(func() { _ = jsplugin.DefaultRegistry.Unregister(key) })
		channel := insertPluginChannel(t, key, "https://vendor.example", "sk-plugin", false)
		storedSettings := `{"plugin_config":{"apiSecret":"plugin-secret","region":"eu"}}`
		require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channel.Id).Update("settings", storedSettings).Error)

		redacted := getChannel(editor, common.RoleAdminUser, channel.Id).OtherSettings
		assert.JSONEq(t, `{"plugin_config":{"apiSecret":"__redacted__","region":"eu"}}`, redacted)
		assert.Equal(t, storedSettings, getChannel(1, common.RoleRootUser, channel.Id).OtherSettings)

		assert.Contains(t, update(map[string]any{"id": channel.Id, "name": "renamed", "settings": redacted}), `"success":true`)
		assert.JSONEq(t, storedSettings, stored(channel.Id).OtherSettings)
		assert.Equal(t, "renamed", stored(channel.Id).Name)
	})
}

// A caller without channel.secret_view learns nothing about channel keys: a search does not match
// a keyword against keys, so it cannot confirm a guessed key, and the key status of a multi-key
// channel shows no more than the first and last four characters of a long key and nothing of a
// short one. A caller who may view secrets can still find a channel by its key. The search runs on
// the database TEST_CHANNEL_SQL_DSN names, SQLite by default.
func TestChannelKeysAreNotDisclosedWithoutSecretView(t *testing.T) {
	setupChannelCreateTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CasbinRule{}, &model.AuthzRole{}))
	require.NoError(t, authz.Init(model.DB))
	const (
		singleKey = "sk-REALSECRET-1234567890"
		longKey   = "12345678|SECRETPART|apikey"
		shortKey  = "short123"
	)
	tag := "key-oracle-tag"
	single := &model.Channel{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "single",
		Models: "gpt-4o", Group: "default", Key: singleKey, Tag: &tag}
	require.NoError(t, single.Insert())
	multi := &model.Channel{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "multi",
		Models: "gpt-4o", Group: "default", Key: shortKey + "\n" + longKey,
		ChannelInfo: model.ChannelInfo{IsMultiKey: true, MultiKeySize: 2}}
	require.NoError(t, multi.Insert())

	search := func(userID, role int, query string) string {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("id", userID)
		ctx.Set("role", role)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/channel/search?"+query, nil)
		SearchChannels(ctx)
		return recorder.Body.String()
	}
	for _, query := range []string{"keyword=" + singleKey, "tag_mode=true&keyword=" + singleKey} {
		response := search(2, common.RoleAdminUser, query)
		assert.Contains(t, response, `"total":0`, query)
		assert.NotContains(t, response, `"name":"single"`, query)
		assert.Contains(t, search(1, common.RoleRootUser, query), `"name":"single"`, query)
	}
	assert.Contains(t, search(2, common.RoleAdminUser, "keyword=single"), `"name":"single"`)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", 2)
	ctx.Set("role", common.RoleAdminUser)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/multi_key/manage",
		strings.NewReader(fmt.Sprintf(`{"channel_id":%d,"action":"get_key_status"}`, multi.Id)))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ManageMultiKeys(ctx)
	var response struct {
		Success bool                   `json:"success"`
		Data    MultiKeyStatusResponse `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response), recorder.Body.String())
	require.True(t, response.Success, recorder.Body.String())
	previews := make([]string, 0, len(response.Data.Keys))
	for _, status := range response.Data.Keys {
		previews = append(previews, status.KeyPreview)
	}
	assert.Equal(t, []string{"****", "1234...ikey"}, previews)
	assert.NotContains(t, recorder.Body.String(), shortKey)
	assert.NotContains(t, recorder.Body.String(), "SECRET")
}

func TestSecretsCarried(t *testing.T) {
	values := func(list ...string) map[string]struct{} {
		set := make(map[string]struct{}, len(list))
		for _, value := range list {
			set[value] = struct{}{}
		}
		return set
	}
	for _, tc := range []struct {
		name     string
		entered  map[string]struct{}
		stored   map[string]struct{}
		storedOK bool
		next     map[string]struct{}
		nextOK   bool
		carried  bool
	}{
		{name: "next cannot be read", entered: values(), stored: values(), storedOK: true, next: values(), nextOK: false, carried: true},
		{name: "stored value kept", entered: values(), stored: values("stored"), storedOK: true, next: values("stored"), nextOK: true, carried: true},
		{name: "stored value entered again", entered: values("stored"), stored: values("stored"), storedOK: true, next: values("stored"), nextOK: true},
		{name: "stored value replaced", entered: values("new"), stored: values("stored"), storedOK: true, next: values("new"), nextOK: true},
		{name: "stored cannot be read, next value not entered", entered: values(), stored: values(), storedOK: false, next: values("new"), nextOK: true, carried: true},
		{name: "stored cannot be read, next entered", entered: values("new"), stored: values(), storedOK: false, next: values("new"), nextOK: true},
	} {
		assert.Equal(t, tc.carried, secretsCarried(tc.entered, tc.stored, tc.storedOK, tc.next, tc.nextOK), tc.name)
	}
}

func TestChannelTagsAreTrimmed(t *testing.T) {
	setupTaskPluginBindChannelTest(t)
	channel := model.Channel{Type: 1, Status: common.ChannelStatusEnabled, Name: "tagged", Models: "gpt-4o", Group: "default", Key: "sk-tag"}
	require.NoError(t, channel.Insert())

	call := func(handler gin.HandlerFunc, method, path, body string) {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("id", 1)
		ctx.Set("role", common.RoleRootUser)
		ctx.Request = httptest.NewRequest(method, path, strings.NewReader(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		handler(ctx)
		require.Contains(t, recorder.Body.String(), `"success":true`, recorder.Body.String())
	}
	storedTag := func() string {
		stored, err := model.GetChannelById(channel.Id, true)
		require.NoError(t, err)
		return stored.GetTag()
	}

	call(BatchSetChannelTag, http.MethodPost, "/api/channel/batch/tag", fmt.Sprintf(`{"ids":[%d],"tag":"  team-a  "}`, channel.Id))
	assert.Equal(t, "team-a", storedTag())

	call(EditTagChannels, http.MethodPut, "/api/channel/tag", `{"tag":"team-a","new_tag":"  team-b "}`)
	assert.Equal(t, "team-b", storedTag())

	call(BatchSetChannelTag, http.MethodPost, "/api/channel/batch/tag", fmt.Sprintf(`{"ids":[%d],"tag":"   "}`, channel.Id))
	assert.Equal(t, "", storedTag(), "a tag of spaces is no tag")

	created := &model.Channel{Name: "tagged-new", Type: 1, Key: "sk-new", Models: "gpt-4o", Group: "default", Tag: common.GetPointer(" team-c ")}
	request, err := common.Marshal(AddChannelRequest{Mode: "single", Channel: created})
	require.NoError(t, err)
	response := postAddChannel(t, 1, common.RoleRootUser, string(request))
	require.Contains(t, response.Body.String(), `"success":true`, response.Body.String())
	assert.Empty(t, mustChannelsByTag(t, " team-c "))
	assert.Len(t, mustChannelsByTag(t, "team-c"), 1)
}

func mustChannelsByTag(t *testing.T, tag string) []*model.Channel {
	t.Helper()
	channels, err := model.GetChannelsByTag(tag, false, false)
	require.NoError(t, err)
	return channels
}
