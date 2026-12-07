package volcengine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SuperMind/supermind/constant"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newStallingTTSUpstream accepts the WebSocket handshake, reads the request
// frame and then sends nothing until the test ends.
func newStallingTTSUpstream(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	release := make(chan struct{})
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		requests.Add(1)
		_, _, _ = conn.ReadMessage()
		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	return "ws" + strings.TrimPrefix(server.URL, "http"), &requests
}

func newTTSWebSocketTestContext(ctx context.Context) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/audio/speech", nil).WithContext(ctx)
	return c
}

func TestTTSWebSocketDialUsesChannelProxy(t *testing.T) {
	var upstreamRequests, proxyRequests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamRequests.Add(1)
		http.NotFound(w, nil)
	}))
	defer upstream.Close()
	upstreamURL := "ws" + strings.TrimPrefix(upstream.URL, "http")
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyRequests.Add(1)
		http.Error(w, "egress denied", http.StatusForbidden)
	}))
	defer proxy.Close()

	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ApiKey: "app|token"}}
	info.ChannelSetting.Proxy = proxy.URL
	_, apiErr := handleTTSWebSocketResponse(newTTSWebSocketTestContext(context.Background()), upstreamURL, VolcengineTTSRequest{}, info, "mp3")

	require.NotNil(t, apiErr)
	assert.Equal(t, int32(1), proxyRequests.Load())
	assert.Zero(t, upstreamRequests.Load(), "the dial must go through the channel proxy")
}

// The channel proxy is never asked to reach a metadata address, as on the other WebSocket
// upstreams. The environment proxy goes through the same guard.
func TestTTSWebSocketProxyRefusesMetadataTarget(t *testing.T) {
	var proxyRequests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyRequests.Add(1)
		http.Error(w, "egress denied", http.StatusForbidden)
	}))
	defer proxy.Close()

	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ApiKey: "app|token"}}
	info.ChannelSetting.Proxy = proxy.URL
	_, apiErr := handleTTSWebSocketResponse(newTTSWebSocketTestContext(context.Background()),
		"wss://169.254.169.254/api/v1/tts/ws_binary", VolcengineTTSRequest{}, info, "mp3")
	require.NotNil(t, apiErr)
	assert.Zero(t, proxyRequests.Load(), "the proxy must not be asked to reach a metadata address")
}

func TestTTSWebSocketStopsWhenUpstreamStalls(t *testing.T) {
	for _, tc := range []struct {
		name             string
		cancelClient     bool
		streamingTimeout int
	}{
		{name: "client disconnects", cancelClient: true, streamingTimeout: 300},
		{name: "streaming timeout", streamingTimeout: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previousTimeout := constant.StreamingTimeout
			constant.StreamingTimeout = tc.streamingTimeout
			t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
			upstreamURL, upstreamRequests := newStallingTTSUpstream(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ApiKey: "app|token"}}

			done := make(chan bool, 1)
			go func() {
				_, apiErr := handleTTSWebSocketResponse(newTTSWebSocketTestContext(ctx), upstreamURL, VolcengineTTSRequest{}, info, "mp3")
				done <- apiErr != nil
			}()
			require.Eventually(t, func() bool { return upstreamRequests.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
			if tc.cancelClient {
				cancel()
			}

			select {
			case failed := <-done:
				assert.True(t, failed, "a stalled upstream must end the request with an error")
			case <-time.After(10 * time.Second):
				t.Fatal("the handler stayed blocked on a stalled upstream")
			}
		})
	}
}
