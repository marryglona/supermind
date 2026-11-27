package common

import (
	"context"
	"math"

	"github.com/bytedance/gopkg/util/gopool"
)

type stopChanContextKey struct{}

// StopChanContextKey carries the stream stop channel signalled when a relay goroutine panics.
var StopChanContextKey = stopChanContextKey{}

var relayGoPool gopool.Pool

func init() {
	relayGoPool = gopool.NewPool("gopool.RelayPool", math.MaxInt32, gopool.NewConfig())
	relayGoPool.SetPanicHandler(func(ctx context.Context, i any) {
		if stopChan, ok := ctx.Value(StopChanContextKey).(chan bool); ok {
			SafeSendBool(stopChan, true)
		}
		SysError(LogText("panic in gopool.RelayPool: %v", i))
	})
}

func RelayCtxGo(ctx context.Context, f func()) {
	relayGoPool.CtxGo(ctx, f)
}
