package controller

import (
	"regexp"
	"slices"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"github.com/google/uuid"
)

// clientFields are the settings of the client form that a reseller may choose.
// Omitted fields keep their value, or get the default on a new client.
type clientFields struct {
	// ExpiryTime is in milliseconds; negative starts at the first connection.
	ExpiryTime *int64  `json:"expiryTime"`
	Reset      *int    `json:"reset"`
	Group      *string `json:"group"`
	SubID      string  `json:"subId"`
	UUID       string  `json:"uuid"`
	Password   string  `json:"password"`
	Auth       string  `json:"auth"`
	Flow       *string `json:"flow"`
	Security   string  `json:"security"`
}

var (
	subIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)
	secretPattern = regexp.MustCompile(`^[!-~]{8,128}$`)
	clientFlows   = []string{"", "xtls-rprx-vision", "xtls-rprx-vision-udp443"}
	vmessCiphers  = []string{"", "auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero"}
)

const maxDays = 3650

// valid checks what differs from the current client; current is empty for a new one.
func (f *clientFields) valid(current model.Client) bool {
	if f.ExpiryTime != nil {
		limit := int64(maxDays) * 86_400_000
		if *f.ExpiryTime < -limit || *f.ExpiryTime > time.Now().UnixMilli()+limit {
			return false
		}
	}
	if f.Reset != nil && (*f.Reset < 0 || *f.Reset > maxDays) {
		return false
	}
	if f.Group != nil && len(*f.Group) > 64 {
		return false
	}
	if f.SubID != "" && f.SubID != current.SubID && !subIDPattern.MatchString(f.SubID) {
		return false
	}
	if f.UUID != "" && f.UUID != current.ID {
		if _, err := uuid.Parse(f.UUID); err != nil {
			return false
		}
	}
	if f.Password != "" && f.Password != current.Password && !secretPattern.MatchString(f.Password) {
		return false
	}
	if f.Auth != "" && f.Auth != current.Auth && !secretPattern.MatchString(f.Auth) {
		return false
	}
	return (f.Flow == nil || slices.Contains(clientFlows, *f.Flow)) && slices.Contains(vmessCiphers, f.Security)
}

// taken reports whether another client already uses one of the chosen
// credentials, which would let two people share one identity.
func (f *clientFields) taken(email string) (bool, error) {
	for column, value := range map[string]string{"sub_id": f.SubID, "uuid": f.UUID, "password": f.Password, "auth": f.Auth} {
		if value == "" {
			continue
		}
		var count int64
		err := database.GetDB().Model(&model.ClientRecord{}).
			Where(column+" = ? AND email <> ?", value, email).Count(&count).Error
		if err != nil || count > 0 {
			return count > 0, err
		}
	}
	return false, nil
}

func (f *clientFields) apply(client *model.Client) {
	if f.ExpiryTime != nil {
		client.ExpiryTime = *f.ExpiryTime
	}
	if f.Reset != nil {
		client.Reset = *f.Reset
	}
	if f.Group != nil {
		client.Group = *f.Group
	}
	if f.Flow != nil {
		client.Flow = *f.Flow
	}
	for _, field := range []struct {
		to    *string
		value string
	}{{&client.SubID, f.SubID}, {&client.ID, f.UUID}, {&client.Password, f.Password}, {&client.Auth, f.Auth}, {&client.Security, f.Security}} {
		if field.value != "" {
			*field.to = field.value
		}
	}
}
