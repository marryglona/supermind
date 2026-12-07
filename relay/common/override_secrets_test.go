package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The relay decodes channel settings with keys matched in any letter case, while secrets are found
// and redacted at exact paths, so settings the two would read differently are refused.
func TestChannelSettingsSecretsRejectsKeysTheRelayReadsInAnotherCase(t *testing.T) {
	pluginSecretPaths := func(string) [][]string { return [][]string{{"api_token"}} }
	for name, raw := range map[string]string{
		"plugin config in another case": `{"Plugin_Config":{"api_token":"plugin-secret"}}`,
		"route key beside the same key in another case": `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions",` +
			`"upstream_path":"/chat","auth":{"type":"header","name":"Authorization","value":"Bearer route-secret"},"Upstream_Path":"/other"}]}}`,
		"route secret spelled only in another case": `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions",` +
			`"upstream_path":"/chat","AUTH":{"type":"header","name":"Authorization","value":"Bearer route-secret"}}]}}`,
	} {
		_, err := ChannelSettingsSecrets(raw, pluginSecretPaths)
		assert.Error(t, err, name)
	}

	// The plugin config is the plugin's own JSON, read with exact keys.
	secrets, err := ChannelSettingsSecrets(`{"plugin_config":{"api_token":"plugin-secret","API_TOKEN":"other"}}`, pluginSecretPaths)
	require.NoError(t, err)
	require.Len(t, secrets, 1)
	assert.Equal(t, "plugin_config.api_token", secrets[0].Path)
	assert.Equal(t, "plugin-secret", secrets[0].Value.Str)
}
