package console_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A required text made only of spaces would show as an empty entry on the console, so it is
// refused like a missing one.
func TestConsoleSettingsRefuseBlankRequiredText(t *testing.T) {
	for _, tc := range []struct{ kind, value string }{
		{"Announcements", `[{"content":"   ","publishDate":"2026-12-11T00:00:00Z"}]`},
		{"FAQ", `[{"question":" ","answer":"Yes"}]`},
		{"FAQ", `[{"question":"Why?","answer":"\n\t"}]`},
		{"ApiInfo", `[{"url":"https://api.example.com","route":" ","description":"Main","color":"blue"}]`},
		{"UptimeKumaGroups", `[{"categoryName":"  ","url":"https://status.example.com","slug":"main"}]`},
	} {
		assert.Error(t, ValidateConsoleSettings(tc.value, tc.kind), "%s %s", tc.kind, tc.value)
	}
	require.NoError(t, ValidateConsoleSettings(`[{"content":"Maintenance tonight","publishDate":"2026-12-11T00:00:00Z"}]`, "Announcements"))
	require.NoError(t, ValidateConsoleSettings(`[{"question":"Why?","answer":"Yes"}]`, "FAQ"))
}
