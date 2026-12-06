package zhipu

import (
	"bytes"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetZhipuTokenDoesNotLogMalformedKey(t *testing.T) {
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
		assert.Empty(t, getZhipuToken(key), key)
	}
	require.Contains(t, output.String(), "invalid zhipu key")
	assert.NotContains(t, output.String(), "SECRETPROVIDERKEY")
}
