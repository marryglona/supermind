package common

import (
	"strings"
)

func isOutlookServer(server string) bool {
	// Use LOGIN for regional Outlook and Office for Business mailboxes.
	// This is a temporary compatibility measure until the authentication method is configurable.
	return strings.Contains(server, "outlook") || strings.Contains(server, "onmicrosoft")
}
