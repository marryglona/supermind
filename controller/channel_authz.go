package controller

import (
	"net/url"
	"strings"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/middleware"
	"github.com/SuperMind/supermind/model"
	"github.com/SuperMind/supermind/service"
	"github.com/SuperMind/supermind/service/authz"
	"github.com/gin-gonic/gin"
)

// channelSecretPlaceholder replaces header override values and proxy credentials in channel
// responses for callers without channel.secret_view. Header overrides commonly carry upstream
// Authorization headers and API keys, and proxy URLs carry user:password. An edit that sends
// the placeholder back keeps the stored value.
const channelSecretPlaceholder = "__redacted__"

// errRedactedChannelSecret rejects a placeholder that no stored value stands behind, for
// example under a renamed header or in a proxy whose host was changed.
var errRedactedChannelSecret = common.NewMessage("Redacted channel secrets cannot be saved; enter the full value again")

// canUseChannelPermission reports whether the caller may use a channel permission beyond the
// one its route required: the user must hold it and a personal access token must also grant
// it, as routes guarded by the permission itself require.
func canUseChannelPermission(c *gin.Context, permission authz.Permission) bool {
	return authz.Can(c.GetInt("id"), c.GetInt("role"), permission) &&
		middleware.AccessTokenGrants(c, service.AccessTokenScopeOf(permission))
}

func canViewChannelSecrets(c *gin.Context) bool {
	return canUseChannelPermission(c, authz.ChannelSecretView)
}

// redactChannelSecrets masks the header override values, the header values that parameter
// override operations set, and the proxy credentials of a channel response, keeping header
// names and the proxy scheme, host and port.
func redactChannelSecrets(channel *model.Channel) {
	if channel.HeaderOverride != nil {
		redacted := redactHeaderOverride(*channel.HeaderOverride)
		channel.HeaderOverride = &redacted
	}
	if channel.ParamOverride != nil {
		redacted := redactParamOverride(*channel.ParamOverride)
		channel.ParamOverride = &redacted
	}
	channel.Setting = redactChannelSetting(channel.Setting)
}

// paramOverrideSetHeaderValues returns the operations of a parameter override and, by
// operation index, the text values its set_header operations give, which carry upstream
// credentials just as header overrides do. ok is false when the override does not parse.
func paramOverrideSetHeaderValues(raw string) (override map[string]any, operations []any, values map[int]string, ok bool) {
	if err := common.UnmarshalJsonStr(raw, &override); err != nil || override == nil {
		return nil, nil, nil, false
	}
	operations, _ = override["operations"].([]any)
	values = make(map[int]string)
	for index, item := range operations {
		operation, isObject := item.(map[string]any)
		if !isObject || operation["mode"] != "set_header" {
			continue
		}
		if value, isText := operation["value"].(string); isText {
			values[index] = value
		}
	}
	return override, operations, values, true
}

// redactParamOverride masks the text values of set_header operations. An override that does
// not parse is withheld.
func redactParamOverride(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	override, operations, values, ok := paramOverrideSetHeaderValues(raw)
	if !ok {
		return channelSecretPlaceholder
	}
	if len(values) == 0 {
		return raw
	}
	for index := range values {
		operations[index].(map[string]any)["value"] = channelSecretPlaceholder
	}
	data, err := common.Marshal(override)
	if err != nil {
		return channelSecretPlaceholder
	}
	return string(data)
}

// restoreRedactedParamOverride puts back the stored value of each set_header operation an edit
// returned as the placeholder. The stored operation at the same position must set the same
// header; otherwise no stored value stands behind the placeholder and the edit is rejected.
func restoreRedactedParamOverride(submitted string, stored *string) (string, error) {
	if !strings.Contains(submitted, channelSecretPlaceholder) {
		return submitted, nil
	}
	storedRaw := ""
	if stored != nil {
		storedRaw = *stored
	}
	if strings.TrimSpace(submitted) == redactParamOverride(storedRaw) {
		return storedRaw, nil
	}
	override, operations, values, ok := paramOverrideSetHeaderValues(submitted)
	if !ok {
		return "", errRedactedChannelSecret
	}
	_, storedOperations, storedValues, _ := paramOverrideSetHeaderValues(storedRaw)
	for index, value := range values {
		if !strings.Contains(value, channelSecretPlaceholder) {
			continue
		}
		// Only the bare placeholder stands for the stored value; text around it would be saved
		// and sent upstream as written.
		storedValue, found := storedValues[index]
		if value != channelSecretPlaceholder || !found || operations[index].(map[string]any)["path"] != storedOperations[index].(map[string]any)["path"] {
			return "", errRedactedChannelSecret
		}
		operations[index].(map[string]any)["value"] = storedValue
	}
	data, err := common.Marshal(override)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// redactChannelSetting masks the proxy credentials in a channel setting JSON. A setting that
// does not parse is withheld.
func redactChannelSetting(raw *string) *string {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return raw
	}
	var setting map[string]any
	if err := common.UnmarshalJsonStr(*raw, &setting); err != nil {
		return nil
	}
	proxy, ok := setting["proxy"].(string)
	if !ok || proxy == "" {
		return raw
	}
	setting["proxy"] = redactProxyURL(proxy)
	data, err := common.Marshal(setting)
	if err != nil {
		return nil
	}
	redacted := string(data)
	return &redacted
}

func redactHeaderOverride(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	var headers map[string]any
	if err := common.UnmarshalJsonStr(raw, &headers); err != nil || headers == nil {
		return channelSecretPlaceholder
	}
	for name, value := range headers {
		if _, ok := value.(string); ok {
			headers[name] = channelSecretPlaceholder
		}
	}
	data, err := common.Marshal(headers)
	if err != nil {
		return channelSecretPlaceholder
	}
	return string(data)
}

// redactProxyURL masks the user info of a proxy URL and drops the path, query and fragment,
// which the proxy client ignores.
func redactProxyURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	proxyURL, err := url.Parse(trimmed)
	if err != nil || proxyURL.Host == "" {
		return channelSecretPlaceholder
	}
	if proxyURL.User == nil && proxyURL.RawQuery == "" && !proxyURL.ForceQuery && proxyURL.Fragment == "" && (proxyURL.Path == "" || proxyURL.Path == "/") {
		return raw
	}
	if proxyURL.User != nil {
		if _, hasPassword := proxyURL.User.Password(); hasPassword {
			proxyURL.User = url.UserPassword(channelSecretPlaceholder, channelSecretPlaceholder)
		} else {
			proxyURL.User = url.User(channelSecretPlaceholder)
		}
	}
	proxyURL.Path, proxyURL.RawPath, proxyURL.RawQuery, proxyURL.Fragment, proxyURL.ForceQuery = "", "", "", "", false
	return proxyURL.String()
}

// restoreRedactedHeaderOverride puts back the stored values of headers an edit returned as the
// placeholder. A placeholder with no stored value behind it is an error.
func restoreRedactedHeaderOverride(submitted string, stored *string) (string, error) {
	if !strings.Contains(submitted, channelSecretPlaceholder) {
		return submitted, nil
	}
	storedRaw := ""
	if stored != nil {
		storedRaw = *stored
	}
	if strings.TrimSpace(submitted) == redactHeaderOverride(storedRaw) {
		return storedRaw, nil
	}
	var headers, storedHeaders map[string]any
	if err := common.UnmarshalJsonStr(submitted, &headers); err != nil {
		return "", errRedactedChannelSecret
	}
	if strings.TrimSpace(storedRaw) != "" {
		if err := common.UnmarshalJsonStr(storedRaw, &storedHeaders); err != nil {
			return "", errRedactedChannelSecret
		}
	}
	for name, value := range headers {
		text, isText := value.(string)
		if !isText || !strings.Contains(text, channelSecretPlaceholder) {
			continue
		}
		// Only the bare placeholder stands for the stored value; text around it would be saved
		// and sent upstream as written.
		storedValue, ok := storedHeaders[name].(string)
		if text != channelSecretPlaceholder || !ok {
			return "", errRedactedChannelSecret
		}
		headers[name] = storedValue
	}
	data, err := common.Marshal(headers)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// restoreRedactedProxyURL returns the stored proxy when an edit sent back its redacted form.
func restoreRedactedProxyURL(submitted string, stored string) (string, error) {
	if !strings.Contains(submitted, channelSecretPlaceholder) {
		return submitted, nil
	}
	if strings.TrimSpace(stored) != "" && strings.TrimSpace(submitted) == redactProxyURL(stored) {
		return stored, nil
	}
	return "", errRedactedChannelSecret
}

// restoreRedactedChannelSecrets applies the restore rules to an edit of a stored channel.
func restoreRedactedChannelSecrets(channel *model.Channel, origin *model.Channel) error {
	if channel.HeaderOverride != nil {
		restored, err := restoreRedactedHeaderOverride(*channel.HeaderOverride, origin.HeaderOverride)
		if err != nil {
			return err
		}
		channel.HeaderOverride = &restored
	}
	if channel.ParamOverride != nil {
		restored, err := restoreRedactedParamOverride(*channel.ParamOverride, origin.ParamOverride)
		if err != nil {
			return err
		}
		channel.ParamOverride = &restored
	}
	if channel.Setting == nil || !strings.Contains(*channel.Setting, channelSecretPlaceholder) {
		return nil
	}
	// An unchanged setting keeps the stored text, so the edit is not seen as a setting change.
	if redactedOrigin := redactChannelSetting(origin.Setting); redactedOrigin != nil && strings.TrimSpace(*channel.Setting) == *redactedOrigin {
		channel.Setting = origin.Setting
		return nil
	}
	var setting map[string]any
	if err := common.UnmarshalJsonStr(*channel.Setting, &setting); err != nil {
		return err
	}
	proxy, _ := setting["proxy"].(string)
	storedProxy := ""
	if origin.Setting != nil && strings.TrimSpace(*origin.Setting) != "" {
		var storedSetting map[string]any
		if err := common.UnmarshalJsonStr(*origin.Setting, &storedSetting); err == nil {
			storedProxy, _ = storedSetting["proxy"].(string)
		}
	}
	restored, err := restoreRedactedProxyURL(proxy, storedProxy)
	if err != nil {
		return err
	}
	if restored == proxy {
		return nil
	}
	setting["proxy"] = restored
	data, err := common.Marshal(setting)
	if err != nil {
		return err
	}
	restoredSetting := string(data)
	channel.Setting = &restoredSetting
	return nil
}

func channelHasSensitiveChanges(channel *PatchChannel, origin *model.Channel, requestData map[string]any) bool {
	if _, ok := requestData["type"]; ok && channel.Type != origin.Type {
		return true
	}
	if _, ok := requestData["key"]; ok && channel.Key != "" && channel.Key != origin.Key {
		return true
	}
	if _, ok := requestData["base_url"]; ok && !equalStringPtr(channel.BaseURL, origin.BaseURL) {
		return true
	}
	if _, ok := requestData["openai_organization"]; ok && !equalStringPtr(channel.OpenAIOrganization, origin.OpenAIOrganization) {
		return true
	}
	if _, ok := requestData["header_override"]; ok && !equalStringPtr(channel.HeaderOverride, origin.HeaderOverride) {
		return true
	}
	if _, ok := requestData["param_override"]; ok && !equalStringPtr(channel.ParamOverride, origin.ParamOverride) {
		return true
	}
	if _, ok := requestData["setting"]; ok && !equalStringPtr(channel.Setting, origin.Setting) {
		return true
	}
	if _, ok := requestData["other"]; ok && channel.Other != origin.Other {
		return true
	}
	if _, ok := requestData["settings"]; ok && channel.OtherSettings != origin.OtherSettings {
		return true
	}
	if _, ok := requestData["key_mode"]; ok && channel.KeyMode != nil {
		return true
	}
	// Fail closed: any field present in the request that is neither a known
	// sensitive field (gated above) nor an explicitly classified non-sensitive
	// field must be treated as sensitive. This keeps a newly added channel field
	// from silently becoming editable by ChannelWrite-only admins until it is
	// consciously classified in channelNonSensitiveFields.
	for field := range requestData {
		if _, ok := channelSensitiveFields[field]; ok {
			continue
		}
		if _, ok := channelNonSensitiveFields[field]; ok {
			continue
		}
		if _, ok := channelOperationalFields[field]; ok {
			continue
		}
		if _, ok := channelReadOnlyFields[field]; ok {
			continue
		}
		return true
	}
	return false
}

// channelSensitiveFields lists the channel fields whose modification requires
// ChannelSensitiveWrite. They are each checked individually in
// channelHasSensitiveChanges with a precise old-vs-new comparison; this set is
// used to exclude them from the fail-closed scan for unknown fields.
var channelSensitiveFields = map[string]struct{}{
	"type":                {},
	"key":                 {},
	"base_url":            {},
	"openai_organization": {},
	"header_override":     {},
	"param_override":      {},
	"setting":             {},
	"other":               {},
	"settings":            {},
	"key_mode":            {},
}

// channelOperationalFields lists fields managed by operation endpoints instead
// of the general channel edit endpoint.
var channelOperationalFields = map[string]struct{}{
	"status": {},
}

// channelReadOnlyFields lists server-managed/accounting fields that the general
// channel edit endpoint must ignore even if a client sends them.
var channelReadOnlyFields = map[string]struct{}{
	"created_time":         {},
	"test_time":            {},
	"response_time":        {},
	"balance":              {},
	"balance_updated_time": {},
	"used_quota":           {},
	"balance_detail":       {},
}

func clearChannelReadOnlyFields(channel *PatchChannel, requestData map[string]any) {
	if _, ok := requestData["created_time"]; ok {
		channel.CreatedTime = 0
	}
	if _, ok := requestData["test_time"]; ok {
		channel.TestTime = 0
	}
	if _, ok := requestData["response_time"]; ok {
		channel.ResponseTime = 0
	}
	if _, ok := requestData["balance"]; ok {
		channel.Balance = 0
	}
	if _, ok := requestData["balance_updated_time"]; ok {
		channel.BalanceUpdatedTime = 0
	}
	if _, ok := requestData["used_quota"]; ok {
		channel.UsedQuota = 0
	}
	if _, ok := requestData["balance_detail"]; ok {
		channel.BalanceDetail = nil
	}
}

// channelNonSensitiveFields lists routing / server-managed channel
// fields a ChannelWrite admin may edit without ChannelSensitiveWrite. When a new
// field is added to model.Channel it must be added to either this set or
// channelSensitiveFields or channelOperationalFields; otherwise it falls through
// to the fail-closed branch and is treated as sensitive. The
// TestChannelFieldsAreClassified guard test enforces this.
var channelNonSensitiveFields = map[string]struct{}{
	"id":                  {},
	"test_model":          {},
	"name":                {},
	"weight":              {},
	"models":              {},
	"group":               {},
	"model_mapping":       {},
	"status_code_mapping": {},
	"priority":            {},
	"auto_ban":            {},
	"other_info":          {},
	"tag":                 {},
	"remark":              {},
	"channel_info":        {},
	"multi_key_mode":      {},
}
