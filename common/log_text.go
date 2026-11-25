package common

import "fmt"

// LogText formats a server log line. Server log lines are English.
func LogText(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}
