package operation_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaymentMethodsAllowEmptyAndCustomConfiguration(t *testing.T) {
	original := PayMethods
	t.Cleanup(func() { PayMethods = original })
	require.NoError(t, UpdatePayMethodsByJsonString("[]"))
	assert.Equal(t, "[]", PayMethods2JsonString())
	assert.False(t, ContainsPayMethod("alipay"))
	require.NoError(t, UpdatePayMethodsByJsonString(`[{"name":"My payment","type":"my_payment"}]`))
	assert.True(t, ContainsPayMethod("my_payment"))
	assert.Equal(t, "My payment", PayMethods[0]["name"])
}
