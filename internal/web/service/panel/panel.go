package panel

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/web/global"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// PanelService provides business logic for panel management operations.
// It handles panel restart, updates, and system-level panel controls.
type PanelService struct{}

// PanelUpdateInfo contains the current and latest available panel versions.
type PanelUpdateInfo struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
}

func (s *PanelService) RestartPanel(delay time.Duration) error {
	go func() {
		time.Sleep(delay)
		if global.TriggerRestart() {
			return
		}
		if runtime.GOOS == "windows" {
			logger.Error("panel restart: no restart hook registered (SIGHUP unsupported on Windows)")
			return
		}
		p, err := os.FindProcess(syscall.Getpid())
		if err != nil {
			logger.Error("panel restart: FindProcess failed:", err)
			return
		}
		if err := p.Signal(syscall.SIGHUP); err != nil {
			logger.Error("failed to send SIGHUP signal:", err)
		}
	}()
	return nil
}

const (
	latestBuildURL = "https://api.github.com/repos/Void-Security-13/Xray-Panel/actions/workflows/image.yml/runs" +
		"?branch=v3.3.1-void&status=success&per_page=1"
	installCommand = "curl -fsSL https://raw.githubusercontent.com/Void-Security-13/Xray-Panel/v3.3.1-void/docker-install.sh | sh"
)

// The installer creates the marker when the host watches for the request file.
var (
	updateMarker  = "/etc/x-ui/.self-update"
	updateRequest = "/etc/x-ui/update-request"
	// The installer writes how far it got: a percentage, or "failed".
	updateProgress = "/etc/x-ui/update-status"
)

// UpdateStatus is read while an update runs, so it never asks GitHub.
type UpdateStatus struct {
	CurrentVersion string `json:"currentVersion"`
	Percent        int    `json:"percent"`
	Failed         bool   `json:"failed"`
}

func (s *PanelService) GetUpdateStatus() UpdateStatus {
	build := os.Getenv("VOID_BUILD")
	status := UpdateStatus{CurrentVersion: updateInfo(config.GetVersion(), build, "").CurrentVersion}
	raw, err := os.ReadFile(updateProgress)
	if err != nil {
		return status
	}
	text := strings.TrimSpace(string(raw))
	if text == "failed" {
		status.Failed = true
	} else if n, err := strconv.Atoi(text); err == nil {
		status.Percent = min(max(n, 0), 100)
	}
	return status
}

// GetUpdateInfo compares the running build with the last image published for this panel.
func (s *PanelService) GetUpdateInfo() (*PanelUpdateInfo, error) {
	latest, err := fetchLatestBuild()
	if err != nil {
		return nil, err
	}
	return updateInfo(config.GetVersion(), os.Getenv("VOID_BUILD"), latest), nil
}

func updateInfo(version, build, latest string) *PanelUpdateInfo {
	label := func(commit string) string {
		if len(commit) < 7 {
			return version
		}
		return version + "+" + commit[:7]
	}
	return &PanelUpdateInfo{
		CurrentVersion:  label(build),
		LatestVersion:   label(latest),
		UpdateAvailable: build != "" && latest != "" && build != latest,
	}
}

func fetchLatestBuild() (string, error) {
	client := (&service.SettingService{}).NewProxiedHTTPClient(10 * time.Second)
	resp, err := client.Get(latestBuildURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
	}
	var runs struct {
		WorkflowRuns []struct {
			HeadSha string `json:"head_sha"`
		} `json:"workflow_runs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&runs); err != nil {
		return "", err
	}
	if len(runs.WorkflowRuns) == 0 {
		return "", fmt.Errorf("no published build found")
	}
	return runs.WorkflowRuns[0].HeadSha, nil
}

// StartUpdate asks the host to run the installer; the container can not replace itself.
func (s *PanelService) StartUpdate() error {
	if _, err := os.Stat(updateMarker); err != nil {
		return fmt.Errorf("run this on the server to update: %s", installCommand)
	}
	// Replaces what the last update left behind.
	if err := os.WriteFile(updateProgress, []byte("5\n"), 0o600); err != nil {
		return err
	}
	return os.WriteFile(updateRequest, []byte("update\n"), 0o600)
}

func isNewerVersion(latest string, current string) bool {
	cmp, ok := compareVersionStrings(latest, current)
	if !ok {
		return normalizeVersionTag(latest) != normalizeVersionTag(current)
	}
	return cmp > 0
}

func compareVersionStrings(a string, b string) (int, bool) {
	aParts, okA := parseVersionParts(a)
	bParts, okB := parseVersionParts(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range len(aParts) {
		if aParts[i] > bParts[i] {
			return 1, true
		}
		if aParts[i] < bParts[i] {
			return -1, true
		}
	}
	return 0, true
}

func parseVersionParts(version string) ([3]int, bool) {
	var result [3]int
	parts := strings.Split(normalizeVersionTag(version), ".")
	if len(parts) != 3 {
		return result, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return result, false
		}
		result[i] = n
	}
	return result, true
}

func normalizeVersionTag(version string) string {
	return strings.TrimPrefix(strings.TrimSpace(version), "v")
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
