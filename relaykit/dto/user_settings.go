package dto

type UserSetting struct {
	NotifyType                       string  `json:"notify_type,omitempty"`                          // Quota warning delivery method
	QuotaWarningThreshold            float64 `json:"quota_warning_threshold,omitempty"`              // Quota warning threshold
	QuotaWarningEnabled              *bool   `json:"quota_warning_enabled,omitempty"`                // Receive low-balance warnings; enabled when unset.
	WebhookUrl                       string  `json:"webhook_url,omitempty"`                          // Webhook URL
	WebhookSecret                    string  `json:"webhook_secret,omitempty"`                       // Webhook secret
	NotificationEmail                string  `json:"notification_email,omitempty"`                   // Email address for notifications
	UpstreamModelUpdateNotifyEnabled bool    `json:"upstream_model_update_notify_enabled,omitempty"` // Receive notifications from scheduled upstream model checks (admins only).
	ChannelNotifyEnabled             *bool   `json:"channel_notify_enabled,omitempty"`               // Receive channel notifications (admins only). When unset, only root receives them.
	AcceptUnsetRatioModel            bool    `json:"accept_unset_model_ratio_model,omitempty"`       // Accept models with no configured price.
	BillingPreference                string  `json:"billing_preference,omitempty"`                   // Billing preference (subscription or wallet)
	Language                         string  `json:"language,omitempty"`                             // Preferred language
}

var (
	NotifyTypeEmail   = "email"   // Email
	NotifyTypeWebhook = "webhook" // Webhook
)
