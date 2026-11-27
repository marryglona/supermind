package service

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SuperMind/supermind/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadFileSourceCachesCompleteAttachmentAndMIME(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	t.Cleanup(func() { CleanupFileSources(c) })
	prefix := strings.Repeat("A", 128)
	for _, tc := range []struct{ suffix, mime string }{
		{"AAAA", "application/octet-stream"}, {"BBBB", "application/octet-stream"}, {"AAAA", "text/plain"},
	} {
		data := prefix + tc.suffix
		cached, err := LoadFileSource(c, types.NewBase64FileSource(data, tc.mime))
		require.NoError(t, err)
		got, err := cached.GetBase64Data()
		require.NoError(t, err)
		assert.Equal(t, data, got)
		assert.Equal(t, tc.mime, cached.MimeType)
	}
}
