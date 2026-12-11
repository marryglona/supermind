package model

import (
	"github.com/SuperMind/supermind/common"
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

// Usage is a share of what is available, so a threshold above 100% would never trip.
func TestValidateOptionValueBoundsMonitorThresholds(t *testing.T) {
	for _, resource := range []string{"cpu", "memory", "disk"} {
		key := "performance_setting.monitor_" + resource + "_threshold"
		for _, value := range []string{"-1", "101", "150", "abc"} {
			assert.Error(t, validateOptionValue(key, value), "%s=%s", key, value)
		}
		for _, value := range []string{"0", "90", "100"} {
			assert.NoError(t, validateOptionValue(key, value), "%s=%s", key, value)
		}
	}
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
		{"general_setting.docs_link", "javascript:alert(1)"},
		{"general_setting.docs_link", "docs.example.com"},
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
		{"general_setting.docs_link", ""},
		{"general_setting.docs_link", "https://docs.example.com/start"},
	} {
		assert.NoError(t, validateOptionValue(tc.key, tc.value), "%s=%q", tc.key, tc.value)
	}
}

func TestValidateOptionValueBoundsSystemName(t *testing.T) {
	assert.Error(t, validateOptionValue("SystemName", strings.Repeat("Ж", 65)))
	assert.Error(t, validateOptionValue("SystemName", "Super\nMind"))
	assert.Error(t, validateOptionValue("SystemName", ""))
	assert.Error(t, validateOptionValue("SystemName", "   "))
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

// A setting that cannot be saved must not take effect in memory and report success,
// or it would be lost at the next restart while the console says it was saved.
func TestUpdateOptionReportsAFailedSaveAndKeepsTheRunningValue(t *testing.T) {
	db := useMatrixDatabase(t, "sqlite", "option_save_failure_", &User{})
	require.False(t, db.Migrator().HasTable(&Option{}))
	common.OptionMapRWMutex.Lock()
	previousMap := common.OptionMap
	common.OptionMap = map[string]string{"SystemName": "Before"}
	common.OptionMapRWMutex.Unlock()
	previousName := common.SystemName
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousMap
		common.OptionMapRWMutex.Unlock()
		common.SystemName = previousName
	})

	assert.Error(t, UpdateOption("SystemName", "After"))
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	assert.Equal(t, "Before", common.OptionMap["SystemName"])
	assert.Equal(t, previousName, common.SystemName)
}
