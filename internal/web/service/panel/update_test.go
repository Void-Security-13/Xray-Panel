package panel

import (
	"path/filepath"
	"testing"
)

func TestUpdateInfo(t *testing.T) {
	same := updateInfo("3.3.1", "aaaaaaaaaa", "aaaaaaaaaa")
	if same.UpdateAvailable || same.CurrentVersion != "3.3.1+aaaaaaa" {
		t.Fatalf("same build: %+v", same)
	}
	if got := updateInfo("3.3.1", "aaaaaaaaaa", "bbbbbbbbbb"); !got.UpdateAvailable || got.LatestVersion != "3.3.1+bbbbbbb" {
		t.Fatalf("new build: %+v", got)
	}
	if updateInfo("3.3.1", "", "bbbbbbbbbb").UpdateAvailable {
		t.Fatal("an unstamped build must not offer an update")
	}
}

func TestStartUpdateNeedsHostWatcher(t *testing.T) {
	oldMarker, oldRequest := updateMarker, updateRequest
	t.Cleanup(func() { updateMarker, updateRequest = oldMarker, oldRequest })
	dir := t.TempDir()
	updateMarker, updateRequest = filepath.Join(dir, "marker"), filepath.Join(dir, "request")
	if err := (&PanelService{}).StartUpdate(); err == nil {
		t.Fatal("without the marker the update must be refused")
	}
}
