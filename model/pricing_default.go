package model

import (
	"slices"
	"strings"
)

// Default model name patterns and their vendors.
var defaultVendorRules = map[string]string{
	"gpt":      "OpenAI",
	"dall-e":   "OpenAI",
	"whisper":  "OpenAI",
	"o1":       "OpenAI",
	"o3":       "OpenAI",
	"claude":   "Anthropic",
	"gemini":   "Google",
	"moonshot": "Moonshot",
	"kimi":     "Moonshot",
	"chatglm":  "Zhipu",
	"glm-":     "Zhipu",
	"qwen":     "Alibaba",
	"deepseek": "DeepSeek",
	"abab":     "MiniMax",
	"minimax":  "MiniMax",
	"ernie":    "Baidu",
	"spark":    "iFlytek",
	"hunyuan":  "Tencent",
	"command":  "Cohere",
	"@cf/":     "Cloudflare",
	"360":      "360",
	"yi":       "01.AI",
	"jina":     "Jina",
	"mistral":  "Mistral",
	"grok":     "xAI",
	"llama":    "Meta",
	"doubao":   "ByteDance",
	"kling":    "Kuaishou",
	"jimeng":   "Jimeng",
	"vidu":     "Vidu",
}

// Default vendor icons.
var defaultVendorIcons = map[string]string{
	"OpenAI":       "OpenAI",
	"Anthropic":    "Claude.Color",
	"Google":       "Gemini.Color",
	"Moonshot":     "Moonshot",
	"Zhipu":        "Zhipu.Color",
	"Alibaba":      "Qwen.Color",
	"DeepSeek":     "DeepSeek.Color",
	"MiniMax":      "Minimax.Color",
	"Baidu":        "Wenxin.Color",
	"iFlytek":      "Spark.Color",
	"Tencent":      "Hunyuan.Color",
	"Cohere":       "Cohere.Color",
	"Cloudflare":   "Cloudflare.Color",
	"360":          "Ai360.Color",
	"01.AI":        "Yi.Color",
	"Jina":         "Jina",
	"Mistral":      "Mistral.Color",
	"xAI":          "XAI",
	"Meta":         "Ollama",
	"ByteDance":    "Doubao.Color",
	"Kuaishou":     "Kling.Color",
	"Jimeng":       "Jimeng.Color",
	"Vidu":         "Vidu",
	"\u5fae\u8f6f": "AzureAI", // Legacy name for Microsoft.
	"Microsoft":    "AzureAI",
	"Azure":        "AzureAI",
}

// initDefaultVendorMapping infers a vendor for models without metadata.
func initDefaultVendorMapping(metaMap map[string]*Model, vendorMap map[int]*Vendor, enableAbilities []AbilityWithChannel) {
	patterns := make([]string, 0, len(defaultVendorRules))
	for pattern := range defaultVendorRules {
		patterns = append(patterns, pattern)
	}
	slices.SortFunc(patterns, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	for _, ability := range enableAbilities {
		modelName := ability.Model
		if _, exists := metaMap[modelName]; exists {
			continue
		}

		// Match the model name against the vendor patterns.
		vendorID := 0
		modelLower := strings.ToLower(modelName)
		for _, pattern := range patterns {
			vendorName := defaultVendorRules[pattern]
			if strings.Contains(modelLower, pattern) {
				vendorID = getDisplayVendor(vendorName, vendorMap)
				break
			}
		}

		// Create display metadata for the model.
		metaMap[modelName] = &Model{
			ModelName: modelName,
			VendorID:  vendorID,
			Status:    1,
			NameRule:  NameRuleExact,
		}
	}
}

// Default vendor entries are presentation data. Reading pricing must never
// recreate a deleted/merged database record.
var defaultVendorDisplayIDs = map[string]int{
	"360":        -1001,
	"Anthropic":  -1002,
	"Cloudflare": -1003,
	"Cohere":     -1004,
	"DeepSeek":   -1005,
	"Google":     -1006,
	"Jina":       -1007,
	"Meta":       -1008,
	"MiniMax":    -1009,
	"Mistral":    -1010,
	"Moonshot":   -1011,
	"OpenAI":     -1012,
	"Vidu":       -1013,
	"xAI":        -1014,
	"Jimeng":     -1015,
	"ByteDance":  -1016,
	"Kuaishou":   -1017,
	"Zhipu":      -1018,
	"Baidu":      -1019,
	"Tencent":    -1020,
	"iFlytek":    -1021,
	"Alibaba":    -1022,
	"01.AI":      -1023,
}

// Older installations may have stored these vendor names in Chinese.
var legacyVendorNames = map[string]string{
	"Zhipu":     "\u667a\u8c31",
	"Alibaba":   "\u963f\u91cc\u5df4\u5df4",
	"Baidu":     "\u767e\u5ea6",
	"iFlytek":   "\u8baf\u98de",
	"Tencent":   "\u817e\u8baf",
	"01.AI":     "\u96f6\u4e00\u4e07\u7269",
	"ByteDance": "\u5b57\u8282\u8df3\u52a8",
	"Kuaishou":  "\u5feb\u624b",
	"Jimeng":    "\u5373\u68a6",
}

func getDisplayVendor(vendorName string, vendorMap map[int]*Vendor) int {
	for id, vendor := range vendorMap {
		if strings.EqualFold(vendor.Name, vendorName) {
			return id
		}
	}
	if legacyName, ok := legacyVendorNames[vendorName]; ok {
		for id, vendor := range vendorMap {
			if vendor.Name == legacyName {
				return id
			}
		}
	}
	id := defaultVendorDisplayIDs[vendorName]
	if id == 0 {
		return 0
	}
	vendorMap[id] = &Vendor{Id: id, Name: vendorName, Status: 1, Icon: getDefaultVendorIcon(vendorName)}
	return id
}

// getDefaultVendorIcon returns the default icon for a vendor.
func getDefaultVendorIcon(vendorName string) string {
	if icon, exists := defaultVendorIcons[vendorName]; exists {
		return icon
	}
	return ""
}
