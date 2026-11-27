package operation_setting

import "github.com/SuperMind/supermind/setting/config"

// Quota display modes.
const (
	QuotaDisplayTypeUSD    = "USD"
	QuotaDisplayTypeTokens = "TOKENS"
	QuotaDisplayTypeCustom = "CUSTOM"
)

type GeneralSetting struct {
	DocsLink            string `json:"docs_link"`
	ShowWalletReferrals bool   `json:"show_wallet_referrals"`
	PingIntervalEnabled bool   `json:"ping_interval_enabled"`
	PingIntervalSeconds int    `json:"ping_interval_seconds"`
	// Current site quota display type: USD, TOKENS, or CUSTOM.
	QuotaDisplayType string `json:"quota_display_type"`
	// Currency symbol used in CUSTOM mode.
	CustomCurrencySymbol string `json:"custom_currency_symbol"`
	// Custom currency units per US dollar.
	CustomCurrencyExchangeRate float64 `json:"custom_currency_exchange_rate"`
}

// Default configuration.
var generalSetting = GeneralSetting{
	DocsLink:                   "",
	ShowWalletReferrals:        true,
	PingIntervalEnabled:        false,
	PingIntervalSeconds:        60,
	QuotaDisplayType:           QuotaDisplayTypeUSD,
	CustomCurrencySymbol:       "¤",
	CustomCurrencyExchangeRate: 1.0,
}

func init() {
	// Register with the global configuration manager.
	config.GlobalConfig.Register("general_setting", &generalSetting)
}

func GetGeneralSetting() *GeneralSetting {
	return &generalSetting
}

// IsCurrencyDisplay reports whether quota is displayed as currency.
func IsCurrencyDisplay() bool {
	return generalSetting.QuotaDisplayType != QuotaDisplayTypeTokens
}

// GetQuotaDisplayType returns the quota display mode.
func GetQuotaDisplayType() string {
	return generalSetting.QuotaDisplayType
}
