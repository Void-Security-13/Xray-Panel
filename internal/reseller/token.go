package reseller

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func setTokenHash(id int, hash string) error {
	return database.GetDB().Model(&model.Reseller{}).Where("id = ?", id).Update("token_hash", hash).Error
}

// NewToken replaces the reseller's API token. Only its hash is kept.
func NewToken(id int) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	return token, setTokenHash(id, tokenHash(token))
}

// RevokeToken makes the current token stop working.
func RevokeToken(id int) error {
	return setTokenHash(id, "")
}

// ByToken returns the enabled reseller that owns token.
func ByToken(token string) (*model.Reseller, error) {
	row := &model.Reseller{}
	if token == "" {
		return nil, ErrCredentials
	}
	if err := database.GetDB().Where("token_hash = ? AND enable = ?", tokenHash(token), true).First(row).Error; err != nil {
		return nil, ErrCredentials
	}
	return row, nil
}
