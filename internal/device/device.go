// Package device binds a subscription to as many app installs as its device limit.
package device

import (
	"sync"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

var lock sync.Mutex

// Allow reports whether the install named hwid may fetch subID. The first ones up to
// the client's device limit stay; an app that sends no id is left to the IP limit.
func Allow(subID, hwid string) (bool, error) {
	if hwid == "" || len(hwid) > 128 {
		return hwid == "", nil
	}
	lock.Lock()
	defer lock.Unlock()
	db := database.GetDB()
	var limit int
	if err := db.Model(&model.ClientRecord{}).Where("sub_id = ?", subID).
		Select("COALESCE(MAX(limit_ip), 0)").Scan(&limit).Error; err != nil || limit <= 0 {
		return err == nil, err
	}
	var bound []model.ClientDevice
	if err := db.Where("sub_id = ?", subID).Order("id").Find(&bound).Error; err != nil {
		return false, err
	}
	for i, d := range bound {
		if d.Hwid == hwid {
			return i < limit, nil
		}
	}
	if len(bound) >= limit {
		return false, nil
	}
	return true, db.Create(&model.ClientDevice{SubId: subID, Hwid: hwid}).Error
}

// Reset forgets the installs bound to the client called email.
func Reset(email string) error {
	db := database.GetDB()
	rec := &model.ClientRecord{}
	if err := db.Where("email = ?", email).First(rec).Error; err != nil {
		return err
	}
	return db.Where("sub_id = ?", rec.SubID).Delete(&model.ClientDevice{}).Error
}
