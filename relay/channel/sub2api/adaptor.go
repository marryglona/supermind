package sub2api

import (
	"github.com/SuperMind/supermind/relay/channel/supermind"
)

type Adaptor struct {
	supermind.Adaptor
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}
