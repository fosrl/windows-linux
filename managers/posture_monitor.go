package managers

import (
	"reflect"
	"sync"
	"time"

	"github.com/fosrl/newt/logger"
	"github.com/fosrl/windows-linux/fingerprint"
	"github.com/fosrl/windows-linux/tunnel"
)

// The server checks the device posture that olm sends with every ping and
// disconnects a device that stops meeting the organization's requirements. This
// keeps what olm sends current while a tunnel is up.

const (
	postureCheckInterval = time.Minute
	postureFullInterval  = 3 * time.Hour

	// Connecting reads the posture again, but waits no longer than this for it.
	// A first read after the device was refused may take longer: the cached values
	// are the ones that were refused.
	postureConnectWait = time.Second
	postureRetryWait   = 5 * time.Second
)

// posturePusher hands posture values to the running tunnel when they change.
type posturePusher struct {
	push func(map[string]any) error

	mu   sync.Mutex
	last map[string]any // what the tunnel has, or nil if not known
}

var tunnelPosture = &posturePusher{push: tunnel.UpdatePostures}

// started records the values a new tunnel was started with.
func (p *posturePusher) started(postures map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last = postures
}

// update sends the values if the tunnel doesn't have them yet. One that failed
// to send is sent again next time.
func (p *posturePusher) update(postures map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last != nil && reflect.DeepEqual(p.last, postures) {
		return
	}
	if err := p.push(postures); err != nil {
		logger.Debug("Posture: could not update the running tunnel: %v", err)
		return
	}
	p.last = postures
	logger.Info("Posture: sent changed values to the running tunnel: %v", postures)
}

// monitorPosture fills the posture cache, then keeps it and the running tunnel
// current. It never returns.
func monitorPosture() {
	fingerprint.EnsurePostureMemory()
	lastFull := time.Now()
	ticker := time.NewTicker(postureCheckInterval)
	defer ticker.Stop()
	for range ticker.C {
		if time.Since(lastFull) >= postureFullInterval {
			fingerprint.RefreshPostureMemory()
			lastFull = time.Now()
		} else if tunnel.OLMRunning() {
			fingerprint.RefreshPostureChecks(false)
		} else {
			continue
		}
		if snapshot, ok := fingerprint.CachedDevicePosture(); ok && tunnel.OLMRunning() {
			tunnelPosture.update(snapshot.Postures)
		}
	}
}

// postureForConnect returns the posture to start a tunnel with. refused means
// the server just turned the device away for the cached values.
func postureForConnect(refused bool) (fingerprint.DevicePostureSnapshot, bool) {
	if _, ok := fingerprint.CachedDevicePosture(); !ok {
		fingerprint.EnsurePostureMemory()
	} else if refused {
		fingerprint.RefreshPostureChecksWithin(postureRetryWait, true)
	} else {
		fingerprint.RefreshPostureChecksWithin(postureConnectWait, false)
	}
	return fingerprint.CachedDevicePosture()
}
