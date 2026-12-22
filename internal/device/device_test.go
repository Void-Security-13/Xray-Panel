package device

import (
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

// The first install keeps working, a second one past the limit is refused until reset.
func TestDeviceLimitKeepsFirstInstall(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "x-ui.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })
	rec := &model.ClientRecord{Email: "ali", SubID: "s1", LimitIP: 1}
	if err := database.GetDB().Create(rec).Error; err != nil {
		t.Fatal(err)
	}
	check := func(hwid string, want bool) {
		t.Helper()
		if got, err := Allow("s1", hwid); err != nil || got != want {
			t.Errorf("Allow(%q) = %v, %v; want %v", hwid, got, err, want)
		}
	}
	check("phone-a", true)
	check("phone-b", false)
	check("phone-a", true)
	check("", true)
	if err := Reset("ali"); err != nil {
		t.Fatal(err)
	}
	check("phone-b", true)
}
