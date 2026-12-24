package reseller

import (
	"errors"
	"regexp"
	"slices"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/crypto"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

// bcrypt ignores everything after 72 bytes.
const maxPassword = 72

var (
	ErrUsername    = errors.New("username: 3-32 characters, letters, digits, _ . -")
	ErrPassword    = errors.New("password: required, up to 72 characters")
	ErrLimits      = errors.New("quota and expiry can not be negative")
	ErrInbounds    = errors.New("choose at least one existing inbound")
	ErrCredentials = errors.New("invalid credentials")
)

// Input is what the administrator may set. UsedBytes is deliberately absent.
type Input struct {
	Username        string `json:"username"`
	Password        string `json:"password"`
	Enable          bool   `json:"enable"`
	QuotaBytes      int64  `json:"quotaBytes"`
	ExpiryMs        int64  `json:"expiryMs"`
	AllowedInbounds []int  `json:"allowedInbounds"`
	ResetUsage      bool   `json:"resetUsage"`
}

func (in Input) validate() error {
	if !usernamePattern.MatchString(in.Username) {
		return ErrUsername
	}
	if in.QuotaBytes < 0 || in.ExpiryMs < 0 {
		return ErrLimits
	}
	if len(in.AllowedInbounds) == 0 {
		return ErrInbounds
	}
	ids := slices.Clone(in.AllowedInbounds)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	var found int64
	if err := database.GetDB().Model(&model.Inbound{}).Where("id IN ?", ids).Count(&found).Error; err != nil {
		return err
	}
	if found != int64(len(ids)) {
		return ErrInbounds
	}
	return nil
}

func hash(password string) (string, error) {
	if password == "" || len(password) > maxPassword {
		return "", ErrPassword
	}
	return crypto.HashPasswordAsBcrypt(password)
}

func List() ([]model.Reseller, error) {
	rows := []model.Reseller{}
	err := database.GetDB().Order("id").Find(&rows).Error
	return rows, err
}

func Get(id int) (*model.Reseller, error) {
	row := &model.Reseller{}
	if err := database.GetDB().First(row, id).Error; err != nil {
		return nil, err
	}
	return row, nil
}

func Create(in Input) (*model.Reseller, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	hashed, err := hash(in.Password)
	if err != nil {
		return nil, err
	}
	row := &model.Reseller{
		Username: in.Username, Password: hashed, PasswordPlain: in.Password, Enable: in.Enable,
		QuotaBytes: in.QuotaBytes, ExpiryMs: in.ExpiryMs, AllowedInbounds: in.AllowedInbounds,
	}
	if err := database.GetDB().Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// Update keeps the password when the new one is empty. A new password or a
// disabled account ends the sessions already open.
func Update(id int, in Input) error {
	if err := in.validate(); err != nil {
		return err
	}
	row, err := Get(id)
	if err != nil {
		return err
	}
	if in.Password != "" {
		if row.Password, err = hash(in.Password); err != nil {
			return err
		}
		row.PasswordPlain = in.Password
		row.LoginEpoch++
	}
	if row.Enable && !in.Enable {
		row.LoginEpoch++
	}
	row.Username, row.Enable = in.Username, in.Enable
	row.QuotaBytes, row.ExpiryMs, row.AllowedInbounds = in.QuotaBytes, in.ExpiryMs, in.AllowedInbounds
	// The usage job owns used_bytes; saving the row must not overwrite it.
	if err := database.GetDB().Omit("UsedBytes").Save(row).Error; err != nil {
		return err
	}
	if !in.ResetUsage {
		return nil
	}
	return database.GetDB().Model(&model.Reseller{}).Where("id = ?", id).Update("used_bytes", 0).Error
}

// Delete removes the account. The caller switches its clients off first; they
// stay in the panel for the administrator.
func Delete(id int) error {
	if err := database.GetDB().Where("reseller_id = ?", id).Delete(&model.ResellerClient{}).Error; err != nil {
		return err
	}
	return database.GetDB().Delete(&model.Reseller{}, id).Error
}

// compared for unknown names, so response time does not reveal which exist.
var dummyHash, _ = crypto.HashPasswordAsBcrypt("no-such-reseller")

func Authenticate(username, password string) (*model.Reseller, error) {
	row := &model.Reseller{}
	if err := database.GetDB().Where("username = ?", username).First(row).Error; err != nil {
		crypto.CheckPasswordHash(dummyHash, password)
		return nil, ErrCredentials
	}
	if !crypto.CheckPasswordHash(row.Password, password) || !row.Enable {
		return nil, ErrCredentials
	}
	return row, nil
}

// AccountOf applies the quota rules to a stored reseller.
func AccountOf(r *model.Reseller) Account {
	return Account{QuotaBytes: r.QuotaBytes, UsedBytes: r.UsedBytes, ExpiryMs: r.ExpiryMs, AllowedInbounds: r.AllowedInbounds}
}

// ValidName reports whether a name is acceptable for an account or a client.
func ValidName(name string) bool { return usernamePattern.MatchString(name) }
