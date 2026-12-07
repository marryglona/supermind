package controller

import (
	"maps"
	"net/url"
	"reflect"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/middleware"
	"github.com/SuperMind/supermind/model"
	"github.com/SuperMind/supermind/pkg/jsplugin"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/service"
	"github.com/SuperMind/supermind/service/authz"
	"github.com/gin-gonic/gin"
)

// channelSecretPlaceholder replaces header override values, credential values of parameter
// overrides and other settings, and proxy credentials in channel responses for callers without
// channel.secret_view.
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
// can carry upstream credentials (see relaycommon.ParamOverrideSecrets), the credentials of the
// other settings (see channelSettingsSecretsOf) and the proxy credentials of a channel response,
// keeping header names and the proxy scheme, host and port.
func redactChannelSecrets(channel *model.Channel) {
	channel.OtherSettings = redactOverrideSecrets(channel.OtherSettings, channelSettingsSecretsOf(channel))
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

// overrideSecretsFunc finds the credential values of a header or parameter override, or of the
// other settings.
type overrideSecretsFunc func(raw string) ([]relaycommon.OverrideSecret, error)

// channelSettingsSecretsOf returns the function that finds the credentials in other settings of
// channel: the literal auth values of advanced custom routes and, on a task plugin channel, the
// plugin config fields its plugin declares with format password.
func channelSettingsSecretsOf(channel *model.Channel) overrideSecretsFunc {
	var pluginSecretPaths func(config string) [][]string
	if channel.Type == constant.ChannelTypeTaskPlugin {
		if plugin, ok := jsplugin.DefaultRegistry.Get(strings.TrimSpace(channel.GetSetting().TaskPluginKey)); ok {
			pluginSecretPaths = func(config string) [][]string { return plugin.ChannelConfigSecretPaths([]byte(config)) }
		}
	}
	return func(raw string) ([]relaycommon.OverrideSecret, error) {
		return relaycommon.ChannelSettingsSecrets(raw, pluginSecretPaths)
	}
}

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
	if channel.OtherSettings != "" {
		restored, err := restoreOverrideSecrets(channel.OtherSettings, &origin.OtherSettings, channelSettingsSecretsOf(origin))
		if err != nil {
			return err
		}
		channel.OtherSettings = restored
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

// errChannelCredentialRoute refuses an edit by a caller without channel.secret_view that would send
// the credentials stored on a channel somewhere else, or let a parameter override read them. Such an
// edit is accepted when it enters those credentials again, so nothing stored is carried over.
var errChannelCredentialRoute = common.NewMessage("Changing where a channel sends its stored credentials requires permission to view channel secrets; enter the key and every redacted credential again")

// channelBehaviourSettings lists the channel setting fields that shape a request but cannot change
// where the channel's credentials are sent. Every other field, including the proxy, TLS
// verification, plugin bindings and fields added later, is part of the credential route.
var channelBehaviourSettings = map[string]struct{}{
	"force_format":                {},
	"thinking_to_content":         {},
	"pass_through_body_enabled":   {},
	"responses_websocket_enabled": {},
	"system_prompt":               {},
	"system_prompt_override":      {},
	"http_protocol":               {},
	"http2_connection_shards":     {},
}

// channelBehaviourOtherSettings lists the fields of the channel's other settings that shape a
// request but cannot change where its credentials are sent, as channelBehaviourSettings does for
// the setting. Advanced custom routes, plugin configuration, cloud key types and project IDs and
// fields added later are part of the credential route.
var channelBehaviourOtherSettings = map[string]struct{}{
	"azure_responses_version":                    {},
	"vertex_api_version":                         {},
	"openrouter_enterprise":                      {},
	"claude_beta_query":                          {},
	"allow_service_tier":                         {},
	"allow_inference_geo":                        {},
	"allow_speed":                                {},
	"allow_safety_identifier":                    {},
	"disable_store":                              {},
	"allow_include_obfuscation":                  {},
	"disable_task_polling_sleep":                 {},
	"upstream_model_update_check_enabled":        {},
	"upstream_model_update_auto_sync_enabled":    {},
	"upstream_model_update_last_check_time":      {},
	"upstream_model_update_last_detected_models": {},
	"upstream_model_update_last_removed_models":  {},
	"upstream_model_update_ignored_models":       {},
	"ollama_openai_chat":                         {},
	"tool_loss_policy":                           {},
}

// credentialRouteSettings returns the fields of a setting JSON object that are part of the
// credential route. A field set to its zero value reads as one left out, as the settings decode.
// Text that is not a JSON object is returned whole.
func credentialRouteSettings(raw string, behaviour map[string]struct{}) any {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}
	}
	var fields map[string]any
	if err := common.UnmarshalJsonStr(raw, &fields); err != nil {
		return raw
	}
	for name, value := range fields {
		if _, ok := behaviour[name]; ok || value == nil || reflect.ValueOf(value).IsZero() {
			delete(fields, name)
			continue
		}
		if nested, ok := value.(map[string]any); ok && len(nested) == 0 {
			delete(fields, name)
		} else if list, ok := value.([]any); ok && len(list) == 0 {
			delete(fields, name)
		}
	}
	return fields
}

// sameCredentialRouteOtherSettings reports whether the other settings next and stored send the
// channel's credentials to the same places. Both are compared as the relay reads them, decoded into
// dto.ChannelOtherSettings, so JSON spellings that decode alike, such as a key in another letter
// case or a null that clears a field, cannot hide a change; fields outside the advanced custom
// routes must also match as written. Advanced custom routes compare by where they send the
// credentials: an edit may rename a route's incoming path, reorder routes or remove them, but every
// route it leaves must match a stored one in all but its incoming path.
func sameCredentialRouteOtherSettings(next string, stored string) bool {
	nextFields := credentialRouteSettings(next, channelBehaviourOtherSettings)
	storedFields := credentialRouteSettings(stored, channelBehaviourOtherSettings)
	for _, fields := range []any{nextFields, storedFields} {
		if object, ok := fields.(map[string]any); ok {
			delete(object, "advanced_custom")
		}
	}
	if !reflect.DeepEqual(nextFields, storedFields) {
		return false
	}
	nextSettings, nextRoutes, nextOK := decodeCredentialRouteOtherSettings(next)
	storedSettings, storedRoutes, storedOK := decodeCredentialRouteOtherSettings(stored)
	if !nextOK || !storedOK || !reflect.DeepEqual(nextSettings, storedSettings) {
		return false
	}
	for destination := range nextRoutes {
		if _, ok := storedRoutes[destination]; !ok {
			return false
		}
	}
	return true
}

// decodeCredentialRouteOtherSettings decodes other settings as the relay does and returns their
// credential route fields without the advanced custom routes, and where each route sends the
// channel's credentials: the route without its incoming path, as JSON. ok is false when the
// settings do not decode.
func decodeCredentialRouteOtherSettings(raw string) (fields any, destinations map[string]struct{}, ok bool) {
	var settings dto.ChannelOtherSettings
	if strings.TrimSpace(raw) != "" {
		if err := common.UnmarshalJsonStr(raw, &settings); err != nil {
			return nil, nil, false
		}
	}
	destinations = map[string]struct{}{}
	if settings.AdvancedCustom != nil {
		for _, route := range settings.AdvancedCustom.Routes {
			route.IncomingPath = ""
			data, err := common.Marshal(route)
			if err != nil {
				return nil, nil, false
			}
			destinations[string(data)] = struct{}{}
		}
		settings.AdvancedCustom = nil
	}
	data, err := common.Marshal(settings)
	if err != nil {
		return nil, nil, false
	}
	return credentialRouteSettings(string(data), channelBehaviourOtherSettings), destinations, true
}

// overrideCanSetHost reports whether a header or parameter override may write the Host header,
// which sends the request to another site served at the same address. Any key or value naming the
// Host header counts, so the check errs on the side of treating an override as a route change.
func overrideCanSetHost(raw *string) bool {
	if raw == nil || !ojson.Valid(*raw) {
		return raw != nil && strings.Contains(strings.ToLower(*raw), "host")
	}
	namesHost := func(text string) bool {
		text = strings.ToLower(strings.TrimSpace(text))
		return text == "host" || strings.TrimSpace(strings.TrimPrefix(text, "header:")) == "host"
	}
	var walk func(value ojson.Result) bool
	walk = func(value ojson.Result) bool {
		found := false
		switch {
		case value.Type == ojson.String:
			found = namesHost(value.Str)
		case value.IsObject() || value.IsArray():
			value.ForEach(func(key, member ojson.Result) bool {
				found = (key.Type == ojson.String && namesHost(key.Str)) || walk(member)
				return !found
			})
		}
		return found
	}
	return walk(ojson.Parse(*raw))
}

// channelCredentialRouteChanged reports whether next sends the channel's credentials anywhere
// stored does not: another channel type, base URL, provider option, proxy or TLS verification,
// plugin, advanced route destination or cloud project, or a Host header written by an override.
func channelCredentialRouteChanged(next *model.Channel, stored *model.Channel) bool {
	baseURL := func(channel *model.Channel) string {
		if url := strings.TrimRight(strings.TrimSpace(channel.GetBaseURL()), "/"); url != "" {
			return url
		}
		return strings.TrimRight(constant.GetChannelBaseURL(channel.Type), "/")
	}
	settingText := func(raw *string) string {
		if raw == nil {
			return ""
		}
		return *raw
	}
	switch {
	case next.Type != stored.Type, baseURL(next) != baseURL(stored), next.Other != stored.Other:
		return true
	case !reflect.DeepEqual(credentialRouteSettings(settingText(next.Setting), channelBehaviourSettings),
		credentialRouteSettings(settingText(stored.Setting), channelBehaviourSettings)):
		return true
	case !sameCredentialRouteOtherSettings(next.OtherSettings, stored.OtherSettings):
		return true
	}
	overridesChanged := !sameOverride(next.HeaderOverride, stored.HeaderOverride) ||
		!sameOverride(next.ParamOverride, stored.ParamOverride)
	return overridesChanged && (overrideCanSetHost(next.HeaderOverride) || overrideCanSetHost(next.ParamOverride))
}

// sameOverride reports whether two header or parameter overrides hold the same JSON, apart from
// formatting. A missing override is the same as an empty one.
func sameOverride(a *string, b *string) bool {
	text := func(raw *string) string {
		if raw == nil {
			return ""
		}
		if trimmed := strings.TrimSpace(*raw); ojson.Valid(trimmed) {
			return ojson.Get(trimmed, "@ugly").Raw
		}
		return strings.TrimSpace(*raw)
	}
	return text(a) == text(b)
}

// overrideSecretValues returns the raw JSON of each credential value in a header or parameter
// override or in other settings, without the redaction placeholder. ok is false when the text's
// credentials cannot be told, so callers must assume it carries some.
func overrideSecretValues(raw *string, secretsOf overrideSecretsFunc) (values map[string]struct{}, ok bool) {
	values = map[string]struct{}{}
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return values, true
	}
	secrets, err := secretsOf(*raw)
	if err != nil {
		return values, false
	}
	for _, secret := range secrets {
		if !strings.Contains(secret.Value.Raw, channelSecretPlaceholder) {
			values[secret.Value.Raw] = struct{}{}
		}
	}
	return values, true
}

// secretsCarried reports whether next keeps a stored credential the edit did not enter itself:
// a value of stored that next still holds and entered does not. Credentials that cannot be told
// in next count as carried. When stored cannot be read, every value of next the edit did not
// enter counts as carried, so settings the edit replaces entirely are not.
func secretsCarried(entered map[string]struct{}, stored map[string]struct{}, storedOK bool, next map[string]struct{}, nextOK bool) bool {
	if !nextOK {
		return true
	}
	for value := range next {
		_, wasStored := stored[value]
		_, wasEntered := entered[value]
		if (wasStored || !storedOK) && !wasEntered {
			return true
		}
	}
	return false
}

// overrideSecretsCarried reports whether next keeps a credential value of the stored header or
// parameter overrides that the edit did not enter itself: through a placeholder, or by leaving
// the override out. submittedHeader and submittedParam are the overrides as the edit sent them.
func overrideSecretsCarried(next *model.Channel, stored *model.Channel, submittedHeader *string, submittedParam *string) bool {
	enteredHeader, _ := overrideSecretValues(submittedHeader, relaycommon.HeaderOverrideSecrets)
	enteredParam, _ := overrideSecretValues(submittedParam, relaycommon.ParamOverrideSecrets)
	maps.Copy(enteredHeader, enteredParam)
	storedHeader, storedHeaderOK := overrideSecretValues(stored.HeaderOverride, relaycommon.HeaderOverrideSecrets)
	storedParam, storedParamOK := overrideSecretValues(stored.ParamOverride, relaycommon.ParamOverrideSecrets)
	maps.Copy(storedHeader, storedParam)
	nextHeader, nextHeaderOK := overrideSecretValues(next.HeaderOverride, relaycommon.HeaderOverrideSecrets)
	nextParam, nextParamOK := overrideSecretValues(next.ParamOverride, relaycommon.ParamOverrideSecrets)
	maps.Copy(nextHeader, nextParam)
	return secretsCarried(enteredHeader, storedHeader, storedHeaderOK && storedParamOK, nextHeader, nextHeaderOK && nextParamOK)
}

// settingsSecretsCarried reports whether next keeps a credential of the stored other settings that
// the edit did not enter itself: through a placeholder, or by leaving the settings out.
// submittedSettings is the other settings as the edit sent them.
func settingsSecretsCarried(next *model.Channel, stored *model.Channel, submittedSettings string) bool {
	secretsOf := channelSettingsSecretsOf(stored)
	entered, _ := overrideSecretValues(&submittedSettings, secretsOf)
	storedValues, storedOK := overrideSecretValues(&stored.OtherSettings, secretsOf)
	nextValues, nextOK := overrideSecretValues(&next.OtherSettings, secretsOf)
	return secretsCarried(entered, storedValues, storedOK, nextValues, nextOK)
}

// checkChannelCredentialRoute applies the rule that keeps stored channel credentials from a caller
// who may change a channel but not read its secrets: an edit that changes where the credentials
// are sent must not carry over the stored key or a stored override credential, and an edit of the
// parameter override, which can copy header and body values into the request or test them in
// conditions, must not carry over a stored override credential. next is the channel as the edit
// leaves it; keyCarried reports whether it keeps stored key material the edit did not enter.
// Callers that may view channel secrets are not restricted.
func checkChannelCredentialRoute(c *gin.Context, next *model.Channel, stored *model.Channel, keyCarried bool, submittedHeader *string, submittedParam *string, submittedSettings string) error {
	if canViewChannelSecrets(c) {
		return nil
	}
	secretsCarried := overrideSecretsCarried(next, stored, submittedHeader, submittedParam)
	if channelCredentialRouteChanged(next, stored) && (keyCarried || secretsCarried || settingsSecretsCarried(next, stored, submittedSettings)) {
		return errChannelCredentialRoute
	}
	if !sameOverride(next.ParamOverride, stored.ParamOverride) && secretsCarried {
		return errChannelCredentialRoute
	}
	return nil
}

// channelAfterEdit returns stored with the fields of edit that decide where the channel's
// credentials go laid over it, as Channel.Update writes them: a zero type, a nil pointer and empty
// other text or other settings keep the stored value.
func channelAfterEdit(edit *model.Channel, stored *model.Channel) *model.Channel {
	next := *stored
	if edit.Type != 0 {
		next.Type = edit.Type
	}
	if edit.BaseURL != nil {
		next.BaseURL = edit.BaseURL
	}
	if edit.Other != "" {
		next.Other = edit.Other
	}
	if edit.Setting != nil {
		next.Setting = edit.Setting
	}
	if edit.OtherSettings != "" {
		next.OtherSettings = edit.OtherSettings
	}
	if edit.HeaderOverride != nil {
		next.HeaderOverride = edit.HeaderOverride
	}
	if edit.ParamOverride != nil {
		next.ParamOverride = edit.ParamOverride
	}
	return &next
}
