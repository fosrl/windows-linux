package ui

import (
	"testing"

	"github.com/fosrl/windows-linux/tunnel"
)

func TestBuildPostureInfo(t *testing.T) {
	checks := []tunnel.PostureCheck{
		{ID: "firewallEnabled", Label: "Firewall", Status: "fail", Message: "Firewall is off."},
		{ID: "tpmAvailable", Label: "TPM", Status: "unknown", Message: "TPM couldn't be checked."},
	}
	info := buildPostureInfo(checks, tunnel.StateStopped)
	if info.Busy || len(info.Checks) != 2 {
		t.Fatalf("got %+v", info)
	}
	if info.Checks[0].Unknown || !info.Checks[1].Unknown {
		t.Errorf("unknown flags wrong: %+v", info.Checks)
	}
	if info.Checks[1].SettingsLabel != "" {
		t.Errorf("the TPM has no settings page, got %q", info.Checks[1].SettingsLabel)
	}
	if !buildPostureInfo(checks, tunnel.StateStarting).Busy {
		t.Error("should be busy while connecting")
	}
	// The frontend maps over it, so it must not be null.
	if buildPostureInfo(nil, tunnel.StateStopped).Checks == nil {
		t.Error("checks should be an empty list")
	}
}

func TestTunnelSectionPostureFailure(t *testing.T) {
	ids := func(in menuInputs) (labels string, view bool) {
		for _, i := range tunnelSection(in) {
			if i.Kind == MenuKindLabel {
				labels += i.Label
			}
			view = view || i.ID == menuIDPosture
		}
		return
	}
	in := menuInputs{TunnelPhase: phaseStopped, ConnectionError: postureErrorMessage, PostureFailed: true}
	if text, view := ids(in); text != postureErrorMessage || !view {
		t.Errorf("got label %q, view item %v", text, view)
	}
	in.PostureFailed = false
	if _, view := ids(in); view {
		t.Error("other errors must not offer the requirements")
	}
	// While retrying the error is cleared, but the checks are kept for the window.
	in = menuInputs{TunnelPhase: phaseStarting, PostureFailed: true}
	if _, view := ids(in); view {
		t.Error("nothing to view while connecting")
	}
}
