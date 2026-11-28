package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateOptionValueRejectsInvalidMaxTokenAutoGroups(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "1.5", "invalid"} {
		t.Run(value, func(t *testing.T) {
			assert.Error(t, validateOptionValue("MaxTokenAutoGroups", value))
		})
	}
	require.NoError(t, validateOptionValue("MaxTokenAutoGroups", "999999"))
}

func TestValidateOptionValueRejectsSystemTaskRetentionBelowOneDay(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "1.5", "invalid"} {
		t.Run(value, func(t *testing.T) {
			assert.Error(t, validateOptionValue("system_task_setting.retention_days", value))
		})
	}
	require.NoError(t, validateOptionValue("system_task_setting.retention_days", "1"))
	require.NoError(t, validateOptionValue("system_task_setting.retention_days", "30"))
}

func TestValidateOptionValueRejectsUnusableNumbersAndAddresses(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"QuotaPerUnit", "0"},
		{"QuotaPerUnit", "-1"},
		{"QuotaPerUnit", ""},
		{"QuotaPerUnit", "Inf"},
		{"Price", "abc"},
		{"Price", "-9"},
		{"USDExchangeRate", "NaN"},
		{"MinTopUp", "1.5"},
		{"QuotaForNewUser", "-100"},
		{"RetryTimes", "many"},
		{"ServerAddress", "javascript:alert(1)"},
		{"TopUpLink", "javascript:alert(1)"},
		{"PayAddress", "ftp://pay.example.com"},
	} {
		assert.Error(t, validateOptionValue(tc.key, tc.value), "%s=%q", tc.key, tc.value)
	}
	for _, tc := range []struct{ key, value string }{
		{"QuotaPerUnit", "500000"},
		{"Price", "7.3"},
		{"Price", ""},
		{"MinTopUp", "0"},
		{"RetryTimes", "2"},
		{"ChannelDisableThreshold", "5.5"},
		{"ServerAddress", ""},
		{"ServerAddress", "https://gateway.example.com"},
		{"TopUpLink", "http://shop.example.com/buy"},
	} {
		assert.NoError(t, validateOptionValue(tc.key, tc.value), "%s=%q", tc.key, tc.value)
	}
}

func TestValidateOptionValueBoundsSystemName(t *testing.T) {
	assert.Error(t, validateOptionValue("SystemName", strings.Repeat("Ж", 65)))
	assert.Error(t, validateOptionValue("SystemName", "Super\nMind"))
	assert.NoError(t, validateOptionValue("SystemName", strings.Repeat("Ж", 64)))
	assert.NoError(t, validateOptionValue("SystemName", "SuperMind"))
}

// The setting is a list of port strings with ranges; a value the server
// cannot apply must be refused instead of being stored and ignored.
func TestValidateOptionValueRequiresApplicableAllowedPorts(t *testing.T) {
	for _, value := range []string{`[80,443]`, `["http"]`, `["9000-8000"]`, `["70000"]`, `80,443`} {
		assert.Error(t, validateOptionValue("fetch_setting.allowed_ports", value), value)
	}
	assert.NoError(t, validateOptionValue("fetch_setting.allowed_ports", `["80","443","8000-9000"]`))
	assert.NoError(t, validateOptionValue("fetch_setting.allowed_ports", `[]`))
}
