package common_test

import (
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
	"github.com/stretchr/testify/assert"
)

func TestWanEndpointsDistinguishImagesFromVideos(t *testing.T) {
	for _, name := range []string{
		"wan2.7-image-pro", "wan2.7-image", "wan2.6-image", "wan2.6-t2i",
		"wan2.5-t2i-preview", "wan2.2-t2i-flash", "wan2.2-t2i-plus",
		"wanx2.1-t2i-turbo", "wanx2.1-t2i-plus", "wanx2.0-t2i-turbo",
	} {
		t.Run(name, func(t *testing.T) {
			assert.Contains(t, common.GetEndpointTypesByChannelType(constant.ChannelTypeAli, name), constant.EndpointTypeImageGeneration)
		})
	}
	for _, name := range []string{
		"wanx2.1-t2v-plus", "wanx2.1-t2v-turbo", "wanx2.1-i2v-plus", "wanx2.1-i2v-turbo",
	} {
		t.Run(name, func(t *testing.T) {
			assert.NotContains(t, common.GetEndpointTypesByChannelType(constant.ChannelTypeAli, name), constant.EndpointTypeImageGeneration)
		})
	}
}

// /v1/models reports the DeepSeek Search and Fetch routing names with their
// own endpoint on the channels that relay them; chat models report every
// protocol DeepSeek serves.
func TestDeepSeekToolRoutingNamesReportTheirEndpoint(t *testing.T) {
	for _, channelType := range []int{constant.ChannelTypeDeepSeek, constant.ChannelTypeSuperMind} {
		assert.Equal(t, []constant.EndpointType{constant.EndpointTypeDeepSeekToolsSearch}, common.GetEndpointTypesByChannelType(channelType, constant.DeepSeekSearchModel))
		assert.Equal(t, []constant.EndpointType{constant.EndpointTypeDeepSeekToolsFetch}, common.GetEndpointTypesByChannelType(channelType, constant.DeepSeekFetchModel))
	}
	assert.Equal(t, []constant.EndpointType{
		constant.EndpointTypeOpenAI,
		constant.EndpointTypeOpenAIResponse,
		constant.EndpointTypeAnthropic,
	}, common.GetEndpointTypesByChannelType(constant.ChannelTypeDeepSeek, "deepseek-flash"))
}

// An embedding or rerank model answers only on that endpoint. Listed with the
// chat endpoint, the catalogue sent clients to /v1/chat/completions and its
// Embeddings filter counted no model.
func TestEmbeddingAndRerankModelsReportOnlyTheirEndpoint(t *testing.T) {
	embeddings := []constant.EndpointType{constant.EndpointTypeEmbeddings}
	rerank := []constant.EndpointType{constant.EndpointTypeJinaRerank}
	cases := []struct {
		channelType int
		model       string
		want        []constant.EndpointType
	}{
		{constant.ChannelTypeOpenAI, "text-embedding-3-small", embeddings},
		{constant.ChannelTypeOpenAI, "text-embedding-ada-002", embeddings},
		{constant.ChannelTypeGemini, "gemini-embedding-001", embeddings},
		{constant.ChannelTypeAli, "text-embedding-v3", embeddings},
		{constant.ChannelTypeOllama, "nomic-embed-text", embeddings},
		{constant.ChannelTypeSiliconFlow, "BAAI/bge-m3", embeddings},
		{constant.ChannelTypeOpenAI, "m3e-base", embeddings},
		{constant.ChannelTypeJina, "jina-embeddings-v3", embeddings},
		// bge- names both families; the rerank one is not an embedding model.
		{constant.ChannelTypeSiliconFlow, "BAAI/bge-reranker-v2-m3", rerank},
		{constant.ChannelTypeJina, "jina-reranker-v2-base-multilingual", rerank},
		{constant.ChannelTypeCohere, "rerank-v3.5", rerank},
		{constant.ChannelTypeOpenAI, "gpt-4o-mini", []constant.EndpointType{constant.EndpointTypeOpenAI}},
	}
	for _, tc := range cases {
		t.Run(tc.model, func(t *testing.T) {
			assert.Equal(t, tc.want, common.GetEndpointTypesByChannelType(tc.channelType, tc.model))
		})
	}
}

// A vLLM or SGLang channel answers only on the routes of its fixed preset. An
// embedding or rerank model lists only its endpoint when the preset routes it;
// a rerank model on vLLM, whose preset has no rerank route, keeps the preset's
// routes.
func TestPresetChannelsNarrowToTheModelEndpointTheyRoute(t *testing.T) {
	assert.Equal(t, []constant.EndpointType{constant.EndpointTypeEmbeddings},
		common.GetEndpointTypesByChannelType(constant.ChannelTypeVLLM, "BAAI/bge-m3"))
	assert.Equal(t, []constant.EndpointType{constant.EndpointTypeEmbeddings},
		common.GetEndpointTypesByChannelType(constant.ChannelTypeSGLang, "BAAI/bge-m3"))
	assert.Equal(t, []constant.EndpointType{constant.EndpointTypeJinaRerank},
		common.GetEndpointTypesByChannelType(constant.ChannelTypeSGLang, "BAAI/bge-reranker-v2-m3"))

	vllmRoutes := common.GetAdvancedCustomPreset(constant.ChannelTypeVLLM).SupportedEndpointTypesForModel("BAAI/bge-reranker-v2-m3")
	assert.NotContains(t, vllmRoutes, constant.EndpointTypeJinaRerank)
	assert.Equal(t, vllmRoutes,
		common.GetEndpointTypesByChannelType(constant.ChannelTypeVLLM, "BAAI/bge-reranker-v2-m3"))
	assert.Equal(t, common.GetAdvancedCustomPreset(constant.ChannelTypeVLLM).SupportedEndpointTypesForModel("Qwen/Qwen3-8B"),
		common.GetEndpointTypesByChannelType(constant.ChannelTypeVLLM, "Qwen/Qwen3-8B"))
}
