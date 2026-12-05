package openai

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/tokenkit"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// realtimeSocketPair starts a websocket server and dials it. It returns the
// server side and the dialing side of the connection.
func realtimeSocketPair(t *testing.T) (server, dialer *websocket.Conn) {
	t.Helper()
	accepted := make(chan *websocket.Conn, 1)
	upgrader := websocket.Upgrader{}
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		accepted <- conn
	}))
	t.Cleanup(httpServer.Close)

	dialer, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(httpServer.URL, "http"), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = dialer.Close() })
	select {
	case server = <-accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("the websocket server accepted nothing")
	}
	t.Cleanup(func() { _ = server.Close() })
	return server, dialer
}

// The session total is settled once both readers stopped: it holds the usage
// upstream reported and the usage counted from client events, and nothing
// upstream sends after the handler returned reaches the client or the total.
func TestOpenaiRealtimeHandlerSettlesAfterReadersStop(t *testing.T) {
	gatewayClient, client := realtimeSocketPair(t)
	upstream, gatewayTarget := realtimeSocketPair(t)

	const model = "gpt-4o-realtime-preview"
	const instructions = "Answer in one short sentence."
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{
		ClientWs:    gatewayClient,
		TargetWs:    gatewayTarget,
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: model},
	}

	type result struct {
		usage *dto.RealtimeUsage
	}
	done := make(chan result, 1)
	go func() {
		apiErr, usage := OpenaiRealtimeHandler(c, info)
		assert.Nil(t, apiErr)
		done <- result{usage: usage}
	}()

	deadline := time.Now().Add(10 * time.Second)
	require.NoError(t, client.SetReadDeadline(deadline))
	require.NoError(t, upstream.SetReadDeadline(deadline))

	responseDone := `{"type":"response.done","response":{"usage":{"total_tokens":10,"input_tokens":4,"output_tokens":6}}}`
	require.NoError(t, upstream.WriteMessage(websocket.TextMessage, []byte(responseDone)))
	_, forwarded, err := client.ReadMessage()
	require.NoError(t, err)
	assert.JSONEq(t, responseDone, string(forwarded))

	sessionUpdate := `{"type":"session.update","session":{"instructions":"` + instructions + `"}}`
	require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte(sessionUpdate)))
	_, relayed, err := upstream.ReadMessage()
	require.NoError(t, err)
	assert.JSONEq(t, sessionUpdate, string(relayed))

	// A client event that is not JSON ends the session.
	require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte("not json")))
	var settled result
	select {
	case settled = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the realtime handler did not return")
	}
	require.NotNil(t, settled.usage)
	instructionTokens := tokenkit.Count(model, instructions)
	require.Positive(t, instructionTokens)
	want := dto.RealtimeUsage{
		TotalTokens:       10 + instructionTokens,
		InputTokens:       4 + instructionTokens,
		OutputTokens:      6,
		InputTokenDetails: dto.InputTokenDetails{TextTokens: instructionTokens},
	}
	assert.Equal(t, want, *settled.usage)

	// The handler closed both sockets: a late upstream event reaches neither
	// the client nor the settled total.
	_ = upstream.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.done","response":{"usage":{"total_tokens":100,"input_tokens":40,"output_tokens":60}}}`))
	_, late, err := client.ReadMessage()
	require.Error(t, err, "the client received %s after the session was settled", late)
	_, _, err = upstream.ReadMessage()
	require.Error(t, err)
	assert.Equal(t, want, *settled.usage)
}
