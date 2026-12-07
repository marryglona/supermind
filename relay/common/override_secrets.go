package common

import (
	"errors"
	"strconv"
	"strings"
	"unicode"

	"github.com/MoeForge/moego/ojson"
	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/relaykit/dto"
)

// OverrideSecret is a value of a channel header or parameter override that can carry an
// upstream credential.
type OverrideSecret struct {
	// Path locates the value in the override JSON, in the path syntax of ojson.Doc.Set.
	Path string
	// Slot names what the value stands for. The same header, operation index and mode,
	// body or condition path and mapping key give the same slot, so a stored value can be
	// put back only where it was.
	Slot  string
	Value ojson.Result
}

var errOverrideNotObject = errors.New("override is not a JSON object")

var errOverrideDuplicateKey = errors.New("override has a duplicate object key")

// errRouteSecretSpelling refuses channel settings that hold keys differing only in letter case
// outside plugin_config, or an advanced custom route auth value the relay would read from another
// key than advanced_custom.advanced_routes.N.auth.value.
var errRouteSecretSpelling = errors.New("channel settings spell a key so the relay reads another value")

// credentialNameWords are the words of a field, header or path name that mark the value
// written to it as a credential.
var credentialNameWords = map[string]struct{}{
	"apikey":        {},
	"auth":          {},
	"authorization": {},
	"cookie":        {},
	"credential":    {},
	"credentials":   {},
	"key":           {},
	"passwd":        {},
	"password":      {},
	"secret":        {},
	"token":         {},
}

// credentialNameSuffixes catch the same words run together with others, as in accesstoken.
var credentialNameSuffixes = []string{"apikey", "token", "secret", "password", "passwd", "credential", "credentials"}

// looksLikeCredentialName reports whether a field, header or path name names a credential:
// one of its words, split at punctuation and camel case and compared without case, is a
// credential word such as key, token, secret, password or authorization. max_tokens does
// not match; api_key, x-api-key, accessToken and client_secret do.
func looksLikeCredentialName(name string) bool {
	var word strings.Builder
	matches := func() bool {
		current := word.String()
		word.Reset()
		if current == "" {
			return false
		}
		if _, ok := credentialNameWords[current]; ok {
			return true
		}
		for _, suffix := range credentialNameSuffixes {
			if strings.HasSuffix(current, suffix) {
				return true
			}
		}
		return false
	}
	previousLower := false
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			if matches() {
				return true
			}
			previousLower = false
			continue
		}
		if unicode.IsUpper(r) && previousLower && matches() {
			return true
		}
		previousLower = unicode.IsLower(r) || unicode.IsDigit(r)
		word.WriteRune(unicode.ToLower(r))
	}
	return matches()
}

// parseOverrideObject parses an override that is a JSON object without duplicate keys at
// any depth. A duplicate key is refused because a path finds its first member while the
// relay decodes the last one.
func parseOverrideObject(raw string) (ojson.Result, error) {
	if !ojson.Valid(raw) {
		return ojson.Result{}, errOverrideNotObject
	}
	root := ojson.Parse(raw)
	if !root.IsObject() {
		return ojson.Result{}, errOverrideNotObject
	}
	if hasDuplicateObjectKey(root) {
		return ojson.Result{}, errOverrideDuplicateKey
	}
	return root, nil
}

func hasDuplicateObjectKey(value ojson.Result) bool {
	duplicate := false
	switch {
	case value.IsObject():
		seen := make(map[string]struct{})
		value.ForEach(func(key, member ojson.Result) bool {
			if _, ok := seen[key.Str]; ok {
				duplicate = true
				return false
			}
			seen[key.Str] = struct{}{}
			duplicate = hasDuplicateObjectKey(member)
			return !duplicate
		})
	case value.IsArray():
		value.ForEach(func(_, item ojson.Result) bool {
			duplicate = hasDuplicateObjectKey(item)
			return !duplicate
		})
	}
	return duplicate
}

func overrideSecretSlot(parts ...string) string {
	quoted := make([]string, len(parts))
	for i, part := range parts {
		quoted[i] = strconv.Quote(part)
	}
	return strings.Join(quoted, ",")
}

// HeaderOverrideSecrets returns the header values of a header override: every text or
// number value, which the relay sends as a header. Rule values such as "*": true carry no
// credential. A header override that is not a JSON object without duplicate keys is an error.
func HeaderOverrideSecrets(raw string) ([]OverrideSecret, error) {
	root, err := parseOverrideObject(raw)
	if err != nil {
		return nil, err
	}
	var secrets []OverrideSecret
	root.ForEach(func(name, value ojson.Result) bool {
		if value.Type == ojson.String || value.Type == ojson.Number {
			secrets = append(secrets, OverrideSecret{Path: ojson.Escape(name.Str), Slot: overrideSecretSlot(name.Str), Value: value})
		}
		return true
	})
	return secrets, nil
}

// ParamOverrideSecrets returns the values of a parameter override that can carry an upstream
// credential:
//   - every text or number leaf of a set_header value, including the replacement and
//     $append values of a token mapping, since each becomes header text;
//   - every text or number leaf that set, prepend, append, ensure_prefix or ensure_suffix
//     writes, in either format, and the replacement of replace and regex_replace, where the
//     body path or a key inside the value looks like a credential name (see
//     looksLikeCredentialName);
//   - every text or number leaf of a condition value whose path looks like a credential name,
//     such as request_headers.authorization, since it holds the value that path is compared to.
//
// Header names, the header lists of pass_headers, copy_header, move_header and sync_fields,
// return_error and prune_objects values hold no credential the override itself supplies. A
// parameter override that is not a JSON object without duplicate keys is an error.
func ParamOverrideSecrets(raw string) ([]OverrideSecret, error) {
	root, err := parseOverrideObject(raw)
	if err != nil {
		return nil, err
	}
	var secrets []OverrideSecret
	root.ForEach(func(key, value ojson.Result) bool {
		if key.Str == "operations" && value.IsArray() {
			for index, operation := range value.Array() {
				if operation.IsObject() {
					secrets = appendOperationSecrets(secrets, index, operation)
				}
			}
			return true
		}
		// The legacy format sets each top-level key as a body field.
		path := ojson.Escape(key.Str)
		secrets = appendValueSecrets(secrets, path, []string{"field", key.Str}, value, looksLikeCredentialName(key.Str))
		return true
	})
	return secrets, nil
}

func appendOperationSecrets(secrets []OverrideSecret, index int, operation ojson.Result) []OverrideSecret {
	textOf := func(name string) string {
		value := operation.Get(name)
		if value.Type != ojson.String {
			return ""
		}
		return value.Str
	}
	mode, path := textOf("mode"), textOf("path")
	prefix := "operations." + strconv.Itoa(index)
	slot := []string{"operation", strconv.Itoa(index), mode, path}
	switch mode {
	case "set_header":
		secrets = appendValueSecrets(secrets, prefix+".value", append(slot, "value"), operation.Get("value"), true)
	case "set", "prepend", "append", "ensure_prefix", "ensure_suffix":
		secrets = appendValueSecrets(secrets, prefix+".value", append(slot, "value"), operation.Get("value"), looksLikeCredentialName(path))
	case "replace", "regex_replace":
		if to := operation.Get("to"); to.Type == ojson.String && looksLikeCredentialName(path) {
			secrets = append(secrets, OverrideSecret{Path: prefix + ".to", Slot: overrideSecretSlot(append(slot, "to")...), Value: to})
		}
	}

	conditions := operation.Get("conditions")
	switch {
	case conditions.IsArray():
		for conditionIndex, condition := range conditions.Array() {
			if !condition.IsObject() {
				continue
			}
			conditionPath, conditionMode := condition.Get("path"), condition.Get("mode")
			if conditionPath.Type != ojson.String || !looksLikeCredentialName(conditionPath.Str) {
				continue
			}
			conditionSlot := append(slot[:len(slot):len(slot)], "condition", strconv.Itoa(conditionIndex), conditionPath.Str, conditionMode.String(), "value")
			secrets = appendValueSecrets(secrets, prefix+".conditions."+strconv.Itoa(conditionIndex)+".value", conditionSlot, condition.Get("value"), true)
		}
	case conditions.IsObject():
		// The object form compares each path key to its value.
		conditions.ForEach(func(conditionPath, value ojson.Result) bool {
			if looksLikeCredentialName(conditionPath.Str) {
				conditionSlot := append(slot[:len(slot):len(slot)], "condition", conditionPath.Str)
				secrets = appendValueSecrets(secrets, prefix+".conditions."+ojson.Escape(conditionPath.Str), conditionSlot, value, true)
			}
			return true
		})
	}
	return secrets
}

// appendValueSecrets adds the text and number leaves of value that are credentials: all of
// them when secret is set, and otherwise those below an object key that looks like a
// credential name.
func appendValueSecrets(secrets []OverrideSecret, path string, slot []string, value ojson.Result, secret bool) []OverrideSecret {
	switch {
	case value.IsObject():
		value.ForEach(func(key, member ojson.Result) bool {
			memberSlot := append(slot[:len(slot):len(slot)], key.Str)
			secrets = appendValueSecrets(secrets, path+"."+ojson.Escape(key.Str), memberSlot, member, secret || looksLikeCredentialName(key.Str))
			return true
		})
	case value.IsArray():
		for index, item := range value.Array() {
			itemSlot := append(slot[:len(slot):len(slot)], strconv.Itoa(index))
			secrets = appendValueSecrets(secrets, path+"."+strconv.Itoa(index), itemSlot, item, secret)
		}
	case value.Type == ojson.String || value.Type == ojson.Number:
		if secret {
			secrets = append(secrets, OverrideSecret{Path: path, Slot: overrideSecretSlot(slot...), Value: value})
		}
	}
	return secrets
}

// ChannelSettingsSecrets returns the credentials a channel's other settings carry:
//   - the auth value of each advanced custom route, unless it only places the channel key (see
//     isAPIKeyAuthTemplate), in the slot of the route's incoming path, upstream path and auth
//     type and name;
//   - the plugin config values at the paths pluginSecretPaths returns for the plugin config, the
//     fields the channel's plugin declares with format password.
//
// Route values are read as the relay decodes the settings, which matches keys in any letter case.
// So settings are an error when they are not a JSON object without duplicate keys, when two keys
// of one object outside the plugin config differ only in letter case, when a top-level key
// spells plugin_config in another case, or when a route secret in the JSON is not the value the
// relay decodes for that route.
func ChannelSettingsSecrets(raw string, pluginSecretPaths func(config string) [][]string) ([]OverrideSecret, error) {
	root, err := parseOverrideObject(raw)
	if err != nil {
		return nil, err
	}
	// The relay decodes these settings with keys matched in any letter case and the last one
	// winning, so two keys that differ only in case would let the text read here and the value
	// the relay uses differ. Plugin config is the plugin's own JSON, where case matters.
	foldKey := func(key string) string {
		return strings.Map(func(r rune) rune {
			for {
				next := unicode.SimpleFold(r)
				if next <= r {
					return next
				}
				r = next
			}
		}, key)
	}
	var caseVariant func(value ojson.Result, top bool) bool
	caseVariant = func(value ojson.Result, top bool) bool {
		found := false
		switch {
		case value.IsObject():
			seen := map[string]struct{}{}
			value.ForEach(func(key, member ojson.Result) bool {
				folded := foldKey(key.Str)
				if _, ok := seen[folded]; ok {
					found = true
					return false
				}
				seen[folded] = struct{}{}
				if top && key.Str != "plugin_config" && folded == foldKey("plugin_config") {
					// The relay would read this as the plugin config, whose secrets are found
					// at plugin_config only.
					found = true
					return false
				}
				found = !(top && key.Str == "plugin_config") && caseVariant(member, false)
				return !found
			})
		case value.IsArray():
			value.ForEach(func(_, item ojson.Result) bool {
				found = caseVariant(item, false)
				return !found
			})
		}
		return found
	}
	if caseVariant(root, true) {
		return nil, errRouteSecretSpelling
	}
	var secrets []OverrideSecret
	// A route secret's slot is the route it belongs to: its incoming path, upstream path and auth
	// type and name. The route's position is not part of it, so other routes can be added,
	// removed or reordered around it; only routes that agree on all four are told apart by
	// position, and moving one of them needs its secret entered again. Secrets and slots are read
	// from the routes as the relay decodes them, and each secret must also be the text at
	// advanced_custom.advanced_routes.N.auth.value, where it is redacted and restored.
	var settings dto.ChannelOtherSettings
	if err := common.UnmarshalJsonStr(raw, &settings); err != nil {
		return nil, err
	}
	var decoded []dto.AdvancedCustomRoute
	if settings.AdvancedCustom != nil {
		decoded = settings.AdvancedCustom.Routes
	}
	routeSlot := func(route dto.AdvancedCustomRoute) string {
		authType, authName := "", ""
		if route.Auth != nil {
			authType, authName = route.Auth.Type, route.Auth.Name
		}
		return overrideSecretSlot("advanced_route", route.IncomingPath, route.UpstreamPath, authType, authName)
	}
	slotRoutes := make(map[string]int, len(decoded))
	for _, route := range decoded {
		slotRoutes[routeSlot(route)]++
	}
	isSecret := func(value string) bool { return value != "" && !isAPIKeyAuthTemplate(value) }
	routes := root.Get("advanced_custom.advanced_routes").Array()
	for index := range max(len(routes), len(decoded)) {
		var value ojson.Result
		if index < len(routes) {
			value = routes[index].Get("auth.value")
		}
		decodedValue := ""
		if index < len(decoded) && decoded[index].Auth != nil {
			decodedValue = decoded[index].Auth.Value
		}
		if !(value.Type == ojson.String && isSecret(value.Str)) && !isSecret(decodedValue) {
			continue
		}
		if len(routes) != len(decoded) || value.Type != ojson.String || value.Str != decodedValue {
			return nil, errRouteSecretSpelling
		}
		slot := routeSlot(decoded[index])
		if slotRoutes[slot] > 1 {
			slot = overrideSecretSlot(slot, strconv.Itoa(index))
		}
		path := "advanced_custom.advanced_routes." + strconv.Itoa(index) + ".auth.value"
		secrets = append(secrets, OverrideSecret{Path: path, Slot: slot, Value: value})
	}
	config := root.Get("plugin_config")
	if pluginSecretPaths == nil || !config.IsObject() {
		return secrets, nil
	}
	for _, components := range pluginSecretPaths(config.Raw) {
		escaped := make([]string, len(components))
		for i, component := range components {
			escaped[i] = ojson.Escape(component)
		}
		path := strings.Join(escaped, ".")
		if value := config.Get(path); value.Type == ojson.String {
			slot := overrideSecretSlot(append([]string{"plugin_config"}, components...)...)
			secrets = append(secrets, OverrideSecret{Path: "plugin_config." + path, Slot: slot, Value: value})
		}
	}
	return secrets, nil
}

// isAPIKeyAuthTemplate reports whether an advanced route auth value only places the channel key:
// it is {api_key}, alone or after one auth scheme word and a space, as in "Bearer {api_key}".
func isAPIKeyAuthTemplate(value string) bool {
	scheme, found := strings.CutSuffix(strings.TrimSpace(value), "{api_key}")
	if !found {
		return false
	}
	if scheme == "" {
		return true
	}
	word := strings.TrimRightFunc(scheme, unicode.IsSpace)
	if word == scheme {
		return false
	}
	for _, r := range word {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return false
		}
	}
	return true
}
