package common

import (
	"io"
	"os"
	"runtime/pprof"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCPUProfileConflictLeavesNoEmptyFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, pprof.StartCPUProfile(io.Discard))
	defer pprof.StopCPUProfile()
	require.Error(t, writeCPUProfile(dir, 0))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries)
}
