package reseller

import (
	"errors"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"

	"gorm.io/gorm"
)

// Lock serialises the usage job with requests that add or remove clients.
var Lock sync.Mutex

var ErrNotOwned = errors.New("no such client")

// Client is one reseller client together with its current state.
type Client struct {
	model.ResellerClient
	Email      string `json:"email"`
	SubID      string `json:"subId"`
	UUID       string `json:"uuid"`
	Password   string `json:"password"`
	Auth       string `json:"auth"`
	Flow       string `json:"flow"`
	Security   string `json:"security"`
	Group      string `json:"group"`
	Reset      int    `json:"reset"`
	Enable     bool   `json:"enable"`
	TotalBytes int64  `json:"totalBytes"`
	ExpiryMs   int64  `json:"expiryMs"`
	UsedBytes  int64  `json:"usedBytes"`
	Up         int64  `json:"up"`
	Down       int64  `json:"down"`
	Comment    string `json:"comment"`
	// Filled in for the portal's client list only.
	InboundIds []int `json:"inboundIds" gorm:"-"`
	Online     bool  `json:"online" gorm:"-"`
}

func record(db *gorm.DB, row model.ResellerClient) (*model.ClientRecord, error) {
	rec := &model.ClientRecord{}
	err := db.Where("id = ? AND created_at = ?", row.RecordId, row.RecordCreatedAt).First(rec).Error
	return rec, err
}

func upDown(db *gorm.DB, email string) (up, down int64, err error) {
	var rows []xray.ClientTraffic
	if err := db.Where("email = ?", email).Find(&rows).Error; err != nil {
		return 0, 0, err
	}
	for _, row := range rows {
		up, down = up+row.Up, down+row.Down
	}
	return up, down, nil
}

func traffic(db *gorm.DB, email string) (int64, error) {
	up, down, err := upDown(db, email)
	return up + down, err
}

// Claim records ownership of the client just created with this name and subId.
// It reports false when no such client exists.
func Claim(resellerID int, email, subID string) (bool, error) {
	db := database.GetDB()
	rec := &model.ClientRecord{}
	err := db.Where("email = ? AND sub_id = ?", email, subID).First(rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	row := &model.ResellerClient{ResellerId: resellerID, RecordId: rec.Id, RecordCreatedAt: rec.CreatedAt}
	return true, db.Create(row).Error
}

// Clients lists what a reseller owns.
func Clients(resellerID int) ([]Client, error) {
	db := database.GetDB()
	var rows []model.ResellerClient
	if err := db.Where("reseller_id = ?", resellerID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := []Client{}
	for _, row := range rows {
		rec, err := record(db, row)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		up, down, err := upDown(db, rec.Email)
		if err != nil {
			return nil, err
		}
		out = append(out, Client{
			ResellerClient: row, Email: rec.Email, SubID: rec.SubID, Enable: rec.Enable,
			TotalBytes: rec.TotalGB, ExpiryMs: rec.ExpiryTime, UsedBytes: up + down,
			Up: up, Down: down, Comment: rec.Comment,
			UUID: rec.UUID, Password: rec.Password, Auth: rec.Auth, Flow: rec.Flow,
			Security: rec.Security, Group: rec.Group, Reset: rec.Reset,
		})
	}
	return out, nil
}

// Owned returns the client only when it belongs to this reseller.
func Owned(resellerID, id int) (*Client, error) {
	all, err := Clients(resellerID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].Id == id {
			return &all[i], nil
		}
	}
	return nil, ErrNotOwned
}

// Rewind marks a client's counter as reset to zero. Call Settle before the
// reset, so what was used until then stays counted.
func Rewind(id int) error {
	return database.GetDB().Model(&model.ResellerClient{}).Where("id = ?", id).Update("seen_bytes", 0).Error
}

// Drop forgets the ownership of one client.
func Drop(id int) error {
	return database.GetDB().Delete(&model.ResellerClient{}, id).Error
}

// Settle adds the traffic used since the last call to each reseller's total. A
// counter lower than the one seen before was reset, so all of it is new.
func Settle() error {
	return database.GetDB().Transaction(func(tx *gorm.DB) error {
		var rows []model.ResellerClient
		if err := tx.Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			rec, err := record(tx, row)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if err := tx.Delete(&model.ResellerClient{}, row.Id).Error; err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			now, err := traffic(tx, rec.Email)
			if err != nil {
				return err
			}
			if now == row.SeenBytes {
				continue
			}
			delta := now - row.SeenBytes
			if delta < 0 {
				delta = now
			}
			if err := tx.Model(&model.ResellerClient{}).Where("id = ?", row.Id).Update("seen_bytes", now).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Reseller{}).Where("id = ?", row.ResellerId).
				Update("used_bytes", gorm.Expr("used_bytes + ?", delta)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// Plan names the clients to switch off and, after a renewal, to switch back on;
// only clients this package switched off are ever switched on.
func Plan(at time.Time) (disable, enable []string, err error) {
	rows, err := List()
	if err != nil {
		return nil, nil, err
	}
	for i := range rows {
		active := rows[i].Enable && AccountOf(&rows[i]).Active(at)
		clients, err := Clients(rows[i].Id)
		if err != nil {
			return nil, nil, err
		}
		for _, c := range clients {
			switch {
			case !active && c.Enable:
				disable = append(disable, c.Email)
			case active && c.Suspended:
				enable = append(enable, c.Email)
			}
		}
	}
	return disable, enable, nil
}

// MarkSuspended remembers which clients were switched off here.
func MarkSuspended(emails []string, suspended bool) error {
	if len(emails) == 0 {
		return nil
	}
	db := database.GetDB()
	ids := db.Model(&model.ClientRecord{}).Select("id").Where("email IN ?", emails)
	return db.Model(&model.ResellerClient{}).Where("record_id IN (?)", ids).Update("suspended", suspended).Error
}
