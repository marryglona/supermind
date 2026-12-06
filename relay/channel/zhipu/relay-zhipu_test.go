package zhipu

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SuperMind/supermind/common"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A malformed key fails the request instead of sending it with an empty
// Authorization header, and neither the error nor the log names the key.
func TestMalformedZhipuKeyFailsWithoutRevealingIt(t *testing.T) {
	var output bytes.Buffer
	common.LogWriterMu.Lock()
	previousWriter := gin.DefaultWriter
	gin.DefaultWriter = &output
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultWriter = previousWriter
		common.LogWriterMu.Unlock()
	})

	for _, key := range []string{"sk-SECRETPROVIDERKEY", "id.SECRETPROVIDERKEY.extra"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		header := http.Header{}
		err := (&Adaptor{}).SetupRequestHeader(c, &header, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ApiKey: key}})
		require.ErrorIs(t, err, errInvalidZhipuKey, key)
		assert.NotContains(t, err.Error(), "SECRETPROVIDERKEY")
		assert.Empty(t, header.Values("Authorization"), key)
	}
	assert.NotContains(t, output.String(), "SECRETPROVIDERKEY")

	token, err := getZhipuToken("id.secret")
	require.NoError(t, err)
	assert.NotEmpty(t, token)
}
