package operation_setting

import "github.com/SuperMind/supermind/setting/config"

// TokenSetting configures API tokens.
type TokenSetting struct {
	MaxUserTokens int `json:"max_user_tokens"` // Maximum number of tokens per user.
}

// Default configuration.
var tokenSetting = TokenSetting{
	MaxUserTokens: 1000, // Default limit: 1,000 tokens per user.
}

func init() {
	// Register with the global configuration manager.
	config.GlobalConfig.Register("token_setting", &tokenSetting)
}

// GetTokenSetting returns the token configuration.
func GetTokenSetting() *TokenSetting {
	return &tokenSetting
}

// GetMaxUserTokens returns the per-user token limit.
func GetMaxUserTokens() int {
	return GetTokenSetting().MaxUserTokens
}
