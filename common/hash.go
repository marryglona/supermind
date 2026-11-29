package common

import (
	"crypto/sha256"
	"encoding/hex"
)

// ReferenceDigest returns an opaque 40-character hex identifier derived from
// data: the leading 20 bytes of its SHA-256 digest, the length of the SHA-1
// digest it replaced, so stored trade numbers keep their size.
func ReferenceDigest(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:20])
}
