package constant

import "sync/atomic"

// Setup reports a system whose first-run setup is complete. Anonymous status
// requests set it once they find a setup record another node stored.
var Setup atomic.Bool
