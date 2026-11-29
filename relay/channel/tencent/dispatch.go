package tencent

import (
	"strings"

	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/relay/channel"
	"github.com/SuperMind/supermind/relay/channel/openai"
	relaycommon "github.com/SuperMind/supermind/relay/common"
)

// #nosec G101 -- public API endpoint, not a credential
const tokenHubBaseURL = "https://tokenhub.tencentmaas.com"

// DispatchAdaptor routes three-part AK/SK credentials to native TC3 and single-part TokenHub keys to the OpenAI-compatible API.
type DispatchAdaptor struct {
	channel.Adaptor
}

func (a *DispatchAdaptor) Init(info *relaycommon.RelayInfo) {
	if strings.Contains(info.ApiKey, "|") {
		a.Adaptor = &Adaptor{}
	} else {
		a.Adaptor = &openai.Adaptor{}
		if info.ChannelBaseUrl == "" || info.ChannelBaseUrl == constant.ChannelBaseURLs[constant.ChannelTypeTencent] {
			info.ChannelBaseUrl = tokenHubBaseURL
		}
	}
	a.Adaptor.Init(info)
}

func (a *DispatchAdaptor) GetModelList() []string {
	return ModelList
}

func (a *DispatchAdaptor) GetChannelName() string {
	return ChannelName
}
