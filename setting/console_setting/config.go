package console_setting

import "github.com/SuperMind/supermind/setting/config"

type ConsoleSetting struct {
	ApiInfo              string `json:"api_info"`              // Console API information as a JSON array string.
	UptimeKumaGroups     string `json:"uptime_kuma_groups"`    // Uptime Kuma groups as a JSON array string.
	Announcements        string `json:"announcements"`         // System announcements as a JSON array string.
	FAQ                  string `json:"faq"`                   // Frequently asked questions as a JSON array string.
	ApiInfoEnabled       bool   `json:"api_info_enabled"`      // Show the API information panel.
	UptimeKumaEnabled    bool   `json:"uptime_kuma_enabled"`   // Show the Uptime Kuma panel.
	AnnouncementsEnabled bool   `json:"announcements_enabled"` // Show the announcements panel.
	FAQEnabled           bool   `json:"faq_enabled"`           // Show the FAQ panel.
}

// Default configuration.
var defaultConsoleSetting = ConsoleSetting{
	ApiInfo:              "",
	UptimeKumaGroups:     "",
	Announcements:        "",
	FAQ:                  "",
	ApiInfoEnabled:       true,
	UptimeKumaEnabled:    true,
	AnnouncementsEnabled: true,
	FAQEnabled:           true,
}

// Global instance.
var consoleSetting = defaultConsoleSetting

func init() {
	// Register the console settings under console_setting.
	config.GlobalConfig.Register("console_setting", &consoleSetting)
}

// GetConsoleSetting returns the console configuration.
func GetConsoleSetting() *ConsoleSetting {
	return &consoleSetting
}
