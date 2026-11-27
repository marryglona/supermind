package common

import "github.com/gin-gonic/gin"

// BillingSettler defines the lifecycle of a billing session.
// RelayInfo holds this interface to avoid an import cycle with service.BillingSession, its implementation.
type BillingSettler interface {
	// Settle applies the difference between actual and prepaid quota to both
	// the funding source (wallet or subscription) and the API token's quota.
	Settle(actualQuota int) error

	// Refund returns all reserved quota to the funding source and the token.
	// It runs asynchronously via gopool and does nothing for a settled or refunded session.
	Refund(c *gin.Context)

	// NeedsRefund reports whether a reservation remains unsettled and unrefunded.
	NeedsRefund() bool

	// GetPreConsumedQuota returns the amount actually reserved, which can be zero for trusted users.
	GetPreConsumedQuota() int

	// Reserve increases the reservation to the target if it exceeds the amount already reserved.
	Reserve(targetQuota int) error

	// ReserveBeforeSubmit increases the reservation when the price is known before submission,
	// e.g. on retrying a more expensive channel. Insufficient wallet balance fails without recording debt.
	ReserveBeforeSubmit(targetQuota int) error
}
