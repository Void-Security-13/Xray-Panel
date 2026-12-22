package reseller_test

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/reseller"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestUsageAndCutOff(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "x-ui.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })
	db := database.GetDB()
	inbound := &model.Inbound{Tag: "in", Port: 23457, Protocol: model.VLESS}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	in := reseller.Input{Username: "seller", Password: "correct-horse", Enable: true, QuotaBytes: 100, AllowedInbounds: []int{inbound.Id}}
	seller, err := reseller.Create(in)
	if err != nil {
		t.Fatal(err)
	}
	record := &model.ClientRecord{Email: "bob", SubID: "sub-bob", Enable: true}
	stat := &xray.ClientTraffic{Email: "bob", InboundId: inbound.Id, Enable: true}
	for _, row := range []any{record, stat} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if owned, err := reseller.Claim(seller.Id, "bob", "someone-else"); err != nil || owned {
		t.Fatalf("claimed a client with another subId: %v %v", owned, err)
	}
	if owned, err := reseller.Claim(seller.Id, "bob", "sub-bob"); err != nil || !owned {
		t.Fatalf("claim: %v %v", owned, err)
	}

	used := func(up int64) int64 {
		t.Helper()
		if err := db.Model(stat).Update("up", up).Error; err != nil {
			t.Fatal(err)
		}
		if err := reseller.Settle(); err != nil {
			t.Fatal(err)
		}
		row, err := reseller.Get(seller.Id)
		if err != nil {
			t.Fatal(err)
		}
		return row.UsedBytes
	}
	if got := used(60); got != 60 {
		t.Fatalf("used = %d, want 60", got)
	}
	// The counter was reset and then moved again.
	if got := used(50); got != 110 {
		t.Fatalf("used after reset = %d, want 110", got)
	}

	disable, _, err := reseller.Plan(time.Now())
	if err != nil || !slices.Equal(disable, []string{"bob"}) {
		t.Fatalf("over quota: disable = %v, %v", disable, err)
	}
	if err := reseller.MarkSuspended(disable, true); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(record).Update("enable", false).Error; err != nil {
		t.Fatal(err)
	}
	in.Password, in.ResetUsage = "", true
	if err := reseller.Update(seller.Id, in); err != nil {
		t.Fatal(err)
	}
	_, enable, err := reseller.Plan(time.Now())
	if err != nil || !slices.Equal(enable, []string{"bob"}) {
		t.Fatalf("after renewal: enable = %v, %v", enable, err)
	}

	other, err := reseller.Create(reseller.Input{Username: "other", Password: "correct-horse", Enable: true, AllowedInbounds: []int{inbound.Id}})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := reseller.Clients(seller.Id)
	if err != nil || len(mine) != 1 {
		t.Fatalf("clients: %v %v", mine, err)
	}
	if _, err := reseller.Owned(other.Id, mine[0].Id); err == nil {
		t.Fatal("another reseller reached the client")
	}
}
