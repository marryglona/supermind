package service

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/i18n"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/types"
	"github.com/SuperMind/supermind/setting/system_setting"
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

// One relay request cannot make the gateway download more than maxRemoteMediaURLsPerRequest
// remote media URLs; the excess is a 400 the relay does not retry on another channel.
func TestCountRequestTokenCapsRemoteMediaDownloadsPerRequest(t *testing.T) {
	require.NoError(t, i18n.Init())
	fetchSetting := system_setting.GetFetchSetting()
	originalFetchSetting := *fetchSetting
	originalGetMediaToken, originalGetMediaTokenNotStream := constant.GetMediaToken, constant.GetMediaTokenNotStream
	originalMaxFileDownloadMB := constant.MaxFileDownloadMB
	t.Cleanup(func() {
		*fetchSetting = originalFetchSetting
		constant.GetMediaToken, constant.GetMediaTokenNotStream = originalGetMediaToken, originalGetMediaTokenNotStream
		constant.MaxFileDownloadMB = originalMaxFileDownloadMB
		InitHttpClient()
	})
	fetchSetting.EnableSSRFProtection = false
	constant.GetMediaToken, constant.GetMediaTokenNotStream = true, true
	constant.MaxFileDownloadMB = 1
	InitHttpClient()

	var downloads atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("media"))
	}))
	t.Cleanup(server.Close)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	t.Cleanup(func() { CleanupFileSources(c) })
	info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAI, IsStream: true}
	countFiles := func(urls ...string) error {
		meta := &types.TokenCountMeta{TokenType: types.TokenTypeTokenizer}
		for _, url := range urls {
			meta.Files = append(meta.Files, &types.FileMeta{FileType: types.FileTypeFile, Source: types.NewURLFileSource(url)})
		}
		_, err := CountRequestToken(c, meta, info)
		return err
	}

	urls := make([]string, 0, maxRemoteMediaURLsPerRequest)
	for i := range maxRemoteMediaURLsPerRequest {
		urls = append(urls, fmt.Sprintf("%s/media/%d", server.URL, i))
	}
	// Repeating a URL reuses the request's download instead of counting it again.
	require.NoError(t, countFiles(append(urls, urls[0])...))
	assert.EqualValues(t, maxRemoteMediaURLsPerRequest, downloads.Load())

	err := countFiles(server.URL + "/media/one-too-many")
	require.Error(t, err)
	var apiErr *types.SuperMindError
	require.True(t, errors.As(err, &apiErr), "cap error must stay a SuperMindError: %v", err)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, types.ErrorCodeInvalidRequest, apiErr.GetErrorCode())
	assert.True(t, types.IsSkipRetryError(apiErr))
	assert.EqualValues(t, maxRemoteMediaURLsPerRequest, downloads.Load())
}

// The remote media of one relay request may total at most MAX_FILE_DOWNLOAD_MB: files that
// each fit the per-file limit but together exceed it fail with a 400 that is not retried.
func TestLoadFileSourceCapsRemoteMediaBytesPerRequest(t *testing.T) {
	require.NoError(t, i18n.Init())
	fetchSetting := system_setting.GetFetchSetting()
	originalFetchSetting := *fetchSetting
	originalMaxFileDownloadMB := constant.MaxFileDownloadMB
	t.Cleanup(func() {
		*fetchSetting = originalFetchSetting
		constant.MaxFileDownloadMB = originalMaxFileDownloadMB
		InitHttpClient()
	})
	fetchSetting.EnableSSRFProtection = false
	constant.MaxFileDownloadMB = 1
	InitHttpClient()

	payload := make([]byte, 600*1024)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	t.Cleanup(func() { CleanupFileSources(c) })

	first, err := LoadFileSource(c, types.NewURLFileSource(server.URL+"/a.pdf"))
	require.NoError(t, err)
	assert.EqualValues(t, len(payload), first.Size)

	_, err = LoadFileSource(c, types.NewURLFileSource(server.URL+"/b.pdf"))
	require.Error(t, err)
	var apiErr *types.SuperMindError
	require.True(t, errors.As(err, &apiErr), "budget error must stay a SuperMindError: %v", err)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, types.ErrorCodeInvalidRequest, apiErr.GetErrorCode())
	assert.True(t, types.IsSkipRetryError(apiErr))

	// The first file stays usable: loading it again reuses the request's copy.
	again, err := LoadFileSource(c, types.NewURLFileSource(server.URL+"/a.pdf"))
	require.NoError(t, err)
	assert.Same(t, first, again)
}

// heifBox encodes one ISOBMFF box with a 32-bit size header.
func heifBox(boxType string, payload []byte) []byte {
	box := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))
	return append(append(box, boxType...), payload...)
}

func TestParseHEIFDimensionsRejectsOversizedBoxes(t *testing.T) {
	ispe := heifBox("ispe", []byte{0, 0, 0, 0, 0, 0, 0x01, 0x40, 0, 0, 0, 0xf0})
	meta := heifBox("meta", append([]byte{0, 0, 0, 0}, heifBox("iprp", heifBox("ipco", ispe))...))
	valid := append(heifBox("ftyp", []byte("heic")), meta...)
	width, height, ok := parseHEIFDimensions(valid)
	require.True(t, ok)
	assert.Equal(t, 320, width)
	assert.Equal(t, 240, height)

	// A 64-bit box size past the data must be rejected, including sizes whose
	// sum with the offset wraps past the int range and sizes beyond it.
	for _, extended := range []uint64{math.MaxInt64, math.MaxInt64 - 11, 1 << 63, 1<<64 - 1} {
		box := binary.BigEndian.AppendUint32(nil, 1)
		box = append(box, "meta"...)
		box = binary.BigEndian.AppendUint64(box, extended)
		data := append(heifBox("ftyp", []byte("heic")), append(box, make([]byte, 16)...)...)
		assert.NotPanics(t, func() {
			_, _, ok := parseHEIFDimensions(data)
			assert.False(t, ok)
		}, "extended size %d", extended)
	}
}
