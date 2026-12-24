package model

// Reseller is kept apart from User on purpose: every row in users is a full
// panel administrator, so a reseller must never be stored there.
type Reseller struct {
	Id       int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Username string `json:"username" gorm:"uniqueIndex;not null"`
	Password string `json:"-" gorm:"not null"`
	// PasswordPlain lets the administrator send the sign-in details again. Only
	// the administrator's list carries it.
	PasswordPlain   string `json:"-"`
	Enable          bool   `json:"enable"`
	QuotaBytes      int64  `json:"quotaBytes"`
	UsedBytes       int64  `json:"usedBytes"`
	ExpiryMs        int64  `json:"expiryMs"`
	AllowedInbounds []int  `json:"allowedInbounds" gorm:"serializer:json"`
	LoginEpoch      int64  `json:"-" gorm:"default:0"`
	// TokenHash is the SHA-256 of the API token the reseller made, empty when none.
	// Groups keeps the reseller's client groups, including empty ones.
	Groups    []string `json:"-" gorm:"serializer:json"`
	TokenHash string   `json:"-" gorm:"index"`
}

// ResellerClient marks a reseller's client, matched by record id and creation
// time so a later client reusing the name or id is never taken over.
type ResellerClient struct {
	Id              int   `json:"id" gorm:"primaryKey;autoIncrement"`
	ResellerId      int   `json:"-" gorm:"index;not null"`
	RecordId        int   `json:"-" gorm:"uniqueIndex;not null"`
	RecordCreatedAt int64 `json:"-"`
	SeenBytes       int64 `json:"-"`
	Suspended       bool  `json:"suspended"`
}

// InboundMultiplier counts an inbound's client traffic at Percent of its size.
type InboundMultiplier struct {
	InboundId int `json:"inboundId" gorm:"primaryKey;autoIncrement:false"`
	Percent   int `json:"percent" gorm:"not null"`
}

// ClientDevice is one app install (x-hwid) that fetched a subscription.
type ClientDevice struct {
	Id        int    `gorm:"primaryKey;autoIncrement"`
	SubId     string `gorm:"uniqueIndex:idx_client_device;not null"`
	Hwid      string `gorm:"uniqueIndex:idx_client_device;not null"`
	CreatedAt int64  `gorm:"autoCreateTime:milli"`
}
