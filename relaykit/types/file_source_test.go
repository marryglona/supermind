package types

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiskCacheCloseRetriesFailedRemoval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	require.NoError(t, os.Mkdir(path, 0700))
	child := filepath.Join(path, "child")
	require.NoError(t, os.WriteFile(child, nil, 0600))
	cache := NewDiskCachedData(path, "", 3)
	cache.DiskSize = 4
	var released []int64
	cache.OnClose = func(size int64) { released = append(released, size) }
	require.Error(t, cache.Close()) // nonempty directory cannot be removed
	assert.Empty(t, released)
	require.NoError(t, os.Remove(child))
	require.NoError(t, cache.Close())
	assert.NoDirExists(t, path)
	require.NoError(t, cache.Close())
	assert.Equal(t, []int64{4}, released)
}

func TestDiskCacheAlreadyRemovedBySweeper(t *testing.T) {
	cache := NewDiskCachedData(filepath.Join(t.TempDir(), "absent"), "", 3)
	cache.OnClose = func(int64) { t.Error("the sweeper already accounted for the removal") }
	require.NoError(t, cache.Close())
	require.NoError(t, cache.Close())
}
