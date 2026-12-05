package controller

import (
	"net/url"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/middleware"
	"github.com/SuperMind/supermind/model"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/service"
	"github.com/SuperMind/supermind/service/authz"
	"github.com/gin-gonic/gin"
)

// channelSecretPlaceholder replaces header override values, credential values of parameter
// overrides and proxy credentials in channel responses for callers without channel.secret_view.
// Header overrides commonly carry upstream Authorization headers and API keys, and proxy URLs
// carry user:password. An edit that sends the placeholder back keeps the stored value.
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

// redactChannelSecrets masks the header override values, the parameter override values that
// can carry upstream credentials (see relaycommon.ParamOverrideSecrets), and the proxy
// credentials of a channel response, keeping header names and the proxy scheme, host and port.
func redactChannelSecrets(channel *model.Channel) {
	if channel.HeaderOverride != nil {
		redacted := redactOverrideSecrets(*channel.HeaderOverride, relaycommon.HeaderOverrideSecrets)
		channel.HeaderOverride = &redacted
	}
	if channel.ParamOverride != nil {
		redacted := redactOverrideSecrets(*channel.ParamOverride, relaycommon.ParamOverrideSecrets)
		channel.ParamOverride = &redacted
	}
	channel.Setting = redactChannelSetting(channel.Setting)
}

// overrideSecretsFunc finds the credential values of a header or parameter override.
type overrideSecretsFunc func(raw string) ([]relaycommon.OverrideSecret, error)

// redactOverrideSecrets replaces each credential value of an override with the placeholder and
// keeps every other byte, so numbers and member order read as stored. An override whose
// credentials cannot be found, because it is not a JSON object without duplicate keys, is
// withheld.
func redactOverrideSecrets(raw string, secretsOf overrideSecretsFunc) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	secrets, err := secretsOf(raw)
	if err != nil {
		return channelSecretPlaceholder
	}
	if len(secrets) == 0 {
		return raw
	}
	doc := ojson.NewDocString(raw)
	for _, secret := range secrets {
		if err := doc.Set(secret.Path, channelSecretPlaceholder); err != nil {
			return channelSecretPlaceholder
		}
	}
	redacted := doc.String()
	// Withhold the override unless every credential now reads as the placeholder.
	check, err := secretsOf(redacted)
	if err != nil || len(check) != len(secrets) {
		return channelSecretPlaceholder
	}
	for _, secret := range check {
		if secret.Value.Type != ojson.String || secret.Value.Str != channelSecretPlaceholder {
			return channelSecretPlaceholder
		}
	}
	return redacted
}

// countChannelSecretPlaceholders counts the object keys and text values of a JSON text that
// contain the placeholder, escaped or not. Text that is not JSON counts -1 when it contains
// the placeholder.
func countChannelSecretPlaceholders(raw string) int {
	if !ojson.Valid(raw) {
		if strings.Contains(raw, channelSecretPlaceholder) {
			return -1
		}
		return 0
	}
	var count func(value ojson.Result) int
	count = func(value ojson.Result) int {
		total := 0
		switch {
		case value.Type == ojson.String:
			if strings.Contains(value.Str, channelSecretPlaceholder) {
				total++
			}
		case value.IsObject():
			value.ForEach(func(key, member ojson.Result) bool {
				if strings.Contains(key.Str, channelSecretPlaceholder) {
					total++
				}
				total += count(member)
				return true
			})
		case value.IsArray():
			value.ForEach(func(_, item ojson.Result) bool {
				total += count(item)
				return true
			})
		}
		return total
	}
	return count(ojson.Parse(raw))
}

// restoreOverrideSecrets puts back the stored value of each credential an edit returned as the
// placeholder. A placeholder stands for a stored value only as the whole credential value in
// the same slot: the same header, or the same operation index, mode, path and mapping key of a
// parameter override. A placeholder anywhere else, or with text around it, would be saved and
// sent upstream as written, so the edit is rejected. Only the restored values change; when the
// edit leaves the override as stored, apart from whitespace, the stored text is kept.
func restoreOverrideSecrets(submitted string, stored *string, secretsOf overrideSecretsFunc) (string, error) {
	placeholders := countChannelSecretPlaceholders(submitted)
	if placeholders == 0 {
		return submitted, nil
	}
	storedRaw := ""
	if stored != nil {
		storedRaw = *stored
	}
	if strings.TrimSpace(submitted) == redactOverrideSecrets(storedRaw, secretsOf) {
		return storedRaw, nil
	}
	if placeholders < 0 {
		return "", errRedactedChannelSecret
	}
	secrets, err := secretsOf(submitted)
	if err != nil {
		return "", errRedactedChannelSecret
	}
	storedBySlot := make(map[string]ojson.Result)
	if strings.TrimSpace(storedRaw) != "" {
		storedSecrets, err := secretsOf(storedRaw)
		if err != nil {
			return "", errRedactedChannelSecret
		}
		for _, secret := range storedSecrets {
			storedBySlot[secret.Slot] = secret.Value
		}
	}
	doc := ojson.NewDocString(submitted)
	restored, restoredPlaceholders := 0, 0
	for _, secret := range secrets {
		if secret.Value.Type != ojson.String || secret.Value.Str != channelSecretPlaceholder {
			continue
		}
		storedValue, ok := storedBySlot[secret.Slot]
		if !ok {
			return "", errRedactedChannelSecret
		}
		if err := doc.SetRaw(secret.Path, storedValue.Raw); err != nil {
			return "", errRedactedChannelSecret
		}
		restored++
		restoredPlaceholders += countChannelSecretPlaceholders(storedValue.Raw)
	}
	result := doc.String()
	if restored != placeholders || countChannelSecretPlaceholders(result) != restoredPlaceholders {
		return "", errRedactedChannelSecret
	}
	if ojson.Get(result, "@ugly").Raw == ojson.Get(storedRaw, "@ugly").Raw {
		return storedRaw, nil
	}
	return result, nil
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
		restored, err := restoreOverrideSecrets(*channel.HeaderOverride, origin.HeaderOverride, relaycommon.HeaderOverrideSecrets)
		if err != nil {
			return err
		}
		channel.HeaderOverride = &restored
	}
	if channel.ParamOverride != nil {
		restored, err := restoreOverrideSecrets(*channel.ParamOverride, origin.ParamOverride, relaycommon.ParamOverrideSecrets)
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
