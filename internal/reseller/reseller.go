// Package reseller holds the quota rules for reseller accounts.
// Resellers can sign in; creating and cutting off their clients is not built yet.
package reseller

import (
	"slices"
	"time"
)

// Account is one reseller. A zero QuotaBytes or ExpiryMs means no limit.
type Account struct {
	QuotaBytes      int64
	UsedBytes       int64
	ExpiryMs        int64
	AllowedInbounds []int
}

// Active reports whether the reseller and their users may stay connected.
func (a Account) Active(now time.Time) bool {
	if a.ExpiryMs > 0 && now.UnixMilli() >= a.ExpiryMs {
		return false
	}
	return a.QuotaBytes <= 0 || a.UsedBytes < a.QuotaBytes
}

// CanUse reports whether every requested inbound is allowed. An empty request is refused.
func (a Account) CanUse(inbounds ...int) bool {
	if len(inbounds) == 0 {
		return false
	}
	for _, id := range inbounds {
		if !slices.Contains(a.AllowedInbounds, id) {
			return false
		}
	}
	return true
}
