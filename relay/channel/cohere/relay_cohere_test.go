package cohere

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// goneClientWriter is a response writer whose client has already disconnected.
type goneClientWriter struct {
	*httptest.ResponseRecorder
	gone chan bool
}

func (w *goneClientWriter) CloseNotify() <-chan bool { return w.gone }

// A client that disconnects mid-stream must not leave the upstream reader
// goroutine blocked on a channel nobody reads, holding the upstream body open.
func TestCohereStreamReleasesUpstreamWhenClientLeaves(t *testing.T) {
	gin.SetMode(gin.TestMode)
	writer := &goneClientWriter{ResponseRecorder: httptest.NewRecorder(), gone: make(chan bool)}
	close(writer.gone)
	c, _ := gin.CreateTestContext(writer)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	upstreamBody, upstream := io.Pipe()
	t.Cleanup(func() { _ = upstream.Close() })

	_, apiErr := cohereStreamHandler(c, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "command-r"}}, &http.Response{StatusCode: http.StatusOK, Body: upstreamBody})
	require.Nil(t, apiErr)

	// The upstream keeps streaming after the handler returned. Once the
	// handler is gone its body must be closed, so the writes fail instead of
	// blocking on a reader that waits for the handler forever.
	written := make(chan error, 1)
	go func() {
		for range 3 {
			if _, err := io.WriteString(upstream, `{"text":"more","is_finished":false}`+"\n"); err != nil {
				written <- err
				return
			}
		}
		written <- nil
	}()
	select {
	case err := <-written:
		require.ErrorIs(t, err, io.ErrClosedPipe)
	case <-time.After(5 * time.Second):
		t.Fatal("the upstream body is still held by a blocked stream reader")
	}
}
