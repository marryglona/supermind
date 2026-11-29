package service

import (
	"encoding/binary"
	"math"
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
