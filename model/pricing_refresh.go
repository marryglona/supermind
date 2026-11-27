package model

// RefreshPricing immediately rebuilds the pricing caches.
// Internal admin APIs call it when they need current data without waiting for
// the usual one-minute refresh interval.
func RefreshPricing() {
	updatePricingLock.Lock()
	defer updatePricingLock.Unlock()

	modelSupportEndpointsLock.Lock()
	defer modelSupportEndpointsLock.Unlock()

	updatePricing()
}
