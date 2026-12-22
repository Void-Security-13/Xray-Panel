package service

import (
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"

	"gorm.io/gorm"
)

// Only users the local Xray core serves can be counted under an alias.
var multiplierProtocols = []model.Protocol{model.VLESS, model.VMESS, model.Trojan, model.Shadowsocks, model.Hysteria}

// InboundFactor is an inbound that may carry a multiplier, with its current one.
type InboundFactor struct {
	Id      int    `json:"id"`
	Remark  string `json:"remark"`
	Port    int    `json:"port"`
	Tag     string `json:"-"`
	Percent int    `json:"percent"`
}

func inboundFactors(db *gorm.DB) ([]InboundFactor, error) {
	rows := []InboundFactor{}
	err := db.Model(&model.Inbound{}).
		Select("inbounds.id, inbounds.remark, inbounds.port, inbounds.tag, COALESCE(m.percent, 100) AS percent").
		Joins("LEFT JOIN inbound_multipliers m ON m.inbound_id = inbounds.id").
		Where("inbounds.node_id IS NULL AND inbounds.protocol IN ?", multiplierProtocols).
		Order("inbounds.id").Scan(&rows).Error
	return rows, err
}

// ListInboundFactors lists the inbounds that accept a multiplier.
func ListInboundFactors() ([]InboundFactor, error) {
	return inboundFactors(database.GetDB())
}

// SetInboundMultiplier stores percent (10 to 1000) for one inbound.
func SetInboundMultiplier(inboundID, percent int) error {
	if percent < 10 || percent > 1000 {
		return common.NewError("multiplier must be between 0.1 and 10")
	}
	rows, err := ListInboundFactors()
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Id == inboundID {
			return database.GetDB().Save(&model.InboundMultiplier{InboundId: inboundID, Percent: percent}).Error
		}
	}
	return common.NewError("this inbound can not have a multiplier")
}

func multiplierTags(db *gorm.DB) (map[string]int, error) {
	rows, err := inboundFactors(db)
	if err != nil {
		return nil, err
	}
	percents := map[string]int{}
	for _, row := range rows {
		if row.Percent != 100 {
			percents[row.Tag] = row.Percent
		}
	}
	return percents, nil
}
