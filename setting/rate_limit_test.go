package setting

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Option sync reloads the group limits while requests read them, so a reload
// must never expose a map that is still being filled.
func TestModelRequestRateLimitGroupReloadDuringReads(t *testing.T) {
	previous := ModelRequestRateLimitGroup
	t.Cleanup(func() { ModelRequestRateLimitGroup = previous })
	require.NoError(t, UpdateModelRequestRateLimitGroupByJSONString(`{"vip":[10,5]}`))

	var wg sync.WaitGroup
	wg.Go(func() {
		for range 200 {
			assert.NoError(t, UpdateModelRequestRateLimitGroupByJSONString(`{"vip":[10,5],"free":[2,1],"pro":[20,10]}`))
		}
	})
	wg.Go(func() {
		for range 200 {
			total, success, found := GetGroupRateLimit("vip")
			assert.True(t, found, "a reload must not hide the configured group")
			assert.Equal(t, [2]int{10, 5}, [2]int{total, success})
		}
	})
	wg.Wait()
}
