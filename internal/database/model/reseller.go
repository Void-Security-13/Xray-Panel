package model

// Reseller is kept apart from User on purpose: every row in users is a full
// panel administrator, so a reseller must never be stored there.
type Reseller struct {
	Id              int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Username        string `json:"username" gorm:"uniqueIndex;not null"`
	Password        string `json:"-" gorm:"not null"`
	Enable          bool   `json:"enable"`
	QuotaBytes      int64  `json:"quotaBytes"`
	UsedBytes       int64  `json:"usedBytes"`
	ExpiryMs        int64  `json:"expiryMs"`
	AllowedInbounds []int  `json:"allowedInbounds" gorm:"serializer:json"`
	LoginEpoch      int64  `json:"-" gorm:"default:0"`
}
