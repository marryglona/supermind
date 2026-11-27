package constant

type MultiKeyMode string

const (
	MultiKeyModeRandom  MultiKeyMode = "random"  // Random selection.
	MultiKeyModePolling MultiKeyMode = "polling" // Round-robin selection.
)
