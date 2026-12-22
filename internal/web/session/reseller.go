package session

import (
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// A reseller session uses its own keys, so GetLoginUser never sees it.
const (
	resellerKey      = "RESELLER_ID"
	resellerEpochKey = "RESELLER_EPOCH"
)

// SetReseller replaces whatever the cookie held, an admin login included.
func SetReseller(c *gin.Context, id int, epoch int64) error {
	s := sessions.Default(c)
	s.Clear()
	s.Set(resellerKey, id)
	s.Set(resellerEpochKey, epoch)
	return s.Save()
}

// Reseller returns the signed-in reseller id and the epoch it signed in with.
func Reseller(c *gin.Context) (id int, epoch int64, ok bool) {
	s := sessions.Default(c)
	id, ok = s.Get(resellerKey).(int)
	if !ok {
		return 0, 0, false
	}
	epoch, ok = s.Get(resellerEpochKey).(int64)
	return id, epoch, ok
}
