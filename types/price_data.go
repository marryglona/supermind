package types

// Long-lived cache writes cost a fixed multiple of the short write price.
const (
	// https://docs.claude.com/en/docs/build-with-claude/prompt-caching#1-hour-cache-duration
	ClaudeCacheCreation1hMultiplier = 6 / 3.75
	// https://developers.openai.com/api/docs/guides/prompt-caching
	OpenAICacheCreation12hMultiplier = 2
)

type GroupRatioInfo struct {
	GroupRatio        float64
	GroupSpecialRatio float64
	HasSpecialRatio   bool
}

type PriceData struct {
	FreeModel         bool
	Quota             int // Final charge of a task submission or Midjourney request
	QuotaToPreConsume int // Quota to reserve before the upstream request
	GroupRatioInfo    GroupRatioInfo
}
