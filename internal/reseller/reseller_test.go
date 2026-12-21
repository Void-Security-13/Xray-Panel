package reseller

import (
	"testing"
	"time"
)

func TestAccount(t *testing.T) {
	now := time.UnixMilli(1000)
	a := Account{QuotaBytes: 10, UsedBytes: 9, ExpiryMs: 2000, AllowedInbounds: []int{1, 2}}
	if !a.Active(now) || !a.CanUse(1, 2) {
		t.Fatal("account within limits must be usable")
	}
	if a.CanUse() || a.CanUse(1, 3) {
		t.Fatal("empty or foreign inbound must be refused")
	}
	if a.Active(time.UnixMilli(2000)) {
		t.Fatal("expired account must be inactive")
	}
	a.UsedBytes = 10
	if a.Active(now) {
		t.Fatal("exhausted account must be inactive")
	}
}
