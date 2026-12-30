package ui

import (
	"slices"
	"sync"

	"github.com/fosrl/newt/logger"
	"github.com/fosrl/windows-linux/tunnel"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// The device requirements window: shown when the organization refuses this
// device because of its security settings, with what it doesn't meet and how to
// fix it. DevicePostureWindow is the same window on macOS.

const (
	postureWindowHeight    = 320
	postureWindowMaxHeight = 640
	postureErrorMessage    = "This device doesn't meet your organization's security requirements."
)

// PostureCheckRow is one requirement this device doesn't meet.
type PostureCheckRow struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Message string `json:"message"`
	// Unknown means the check couldn't be read, rather than that it failed.
	Unknown bool `json:"unknown"`
	// SettingsLabel is the button that opens where this is fixed, or "" for none.
	SettingsLabel string `json:"settingsLabel"`
}

// PostureInfo is what the device requirements window shows.
type PostureInfo struct {
	Checks []PostureCheckRow `json:"checks"`
	// Busy is set while the tunnel is starting or stopping.
	Busy bool `json:"busy"`
}

var (
	postureMu     sync.Mutex
	postureWindow *application.WebviewWindow
	postureChecks []tunnel.PostureCheck
)

// PostureService backs the device requirements window.
type PostureService struct{}

func (PostureService) State() PostureInfo { return currentPostureInfo() }
func (PostureService) Close()             { hidePostureWindow() }

// Retry connects again, with the device's settings read afresh.
func (PostureService) Retry() { retryPostureConnect() }

// OpenSettings opens where the check with this ID is fixed.
func (PostureService) OpenSettings(checkID string) {
	if _, url := postureSettings(checkID); url != "" {
		openURL(url)
	}
}

// Grow makes the window taller, or shorter, by this many pixels so its content fits.
func (PostureService) Grow(by int) { growPostureWindow(by) }

func buildPostureInfo(checks []tunnel.PostureCheck, state tunnel.State) PostureInfo {
	info := PostureInfo{Checks: []PostureCheckRow{}, Busy: state != tunnel.StateStopped}
	for _, c := range checks {
		label, _ := postureSettings(c.ID)
		info.Checks = append(info.Checks, PostureCheckRow{
			ID:            c.ID,
			Label:         c.Label,
			Message:       c.Message,
			Unknown:       c.Status == "unknown",
			SettingsLabel: label,
		})
	}
	return info
}

func failedPostureChecks() []tunnel.PostureCheck {
	postureMu.Lock()
	defer postureMu.Unlock()
	return slices.Clone(postureChecks)
}

func currentPostureInfo() PostureInfo {
	return buildPostureInfo(failedPostureChecks(), currentTunnelState())
}

// publishPosture sends the window its current state.
func publishPosture() {
	postureMu.Lock()
	w := postureWindow
	postureMu.Unlock()
	if w != nil {
		w.EmitEvent(eventPostureState, currentPostureInfo())
	}
}

// setPostureFailure records the requirements the device failed and shows them.
func setPostureFailure(checks []tunnel.PostureCheck) {
	postureMu.Lock()
	postureChecks = slices.Clone(checks)
	postureMu.Unlock()
	showPostureWindow()
}

// clearPostureFailure forgets the failed requirements and closes the window:
// the device connected, or they no longer explain why it isn't connected.
func clearPostureFailure() {
	postureMu.Lock()
	had := len(postureChecks) > 0
	postureChecks = nil
	postureMu.Unlock()
	if had {
		hidePostureWindow()
	}
}

func showPostureWindow() {
	if len(failedPostureChecks()) == 0 {
		return
	}
	postureMu.Lock()
	if postureWindow == nil {
		postureWindow = newDialogWindow("posture", "Device Requirements", "posture", postureWindowHeight, hidePostureWindow)
		// GTK ignores size changes to a window that can't be resized, and the
		// page fits this one to its content.
		postureWindow.SetResizable(true)
	}
	w := postureWindow
	postureMu.Unlock()

	publishPosture()
	w.Show()
	if w.IsMinimised() {
		w.Restore()
	}
	focusWindow(w)
}

func hidePostureWindow() {
	postureMu.Lock()
	w := postureWindow
	postureMu.Unlock()
	if w != nil {
		w.Hide()
	}
}

func growPostureWindow(by int) {
	postureMu.Lock()
	w := postureWindow
	postureMu.Unlock()
	if w == nil || by == 0 {
		return
	}
	limits := application.WebviewWindowOptions{Width: by, Height: postureWindowMaxHeight}
	scaleWindowOptions(&limits) // CSS pixels to window units
	width, height := w.Size()
	if height == 0 {
		return
	}
	if fitted := min(height+limits.Width, limits.Height); fitted != height {
		w.SetSize(width, fitted)
	}
}

func retryPostureConnect() {
	if currentTunnelState() != tunnel.StateStopped {
		logger.Info("Not retrying: the tunnel is already starting or stopping")
		return
	}
	toggleConnection()
}
