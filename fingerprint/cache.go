package fingerprint

import (
	"maps"
	"sync"
	"time"

	"github.com/fosrl/newt/logger"
)

// maxMissedReads is how many refreshes in a row may fail to read a check before
// its last value is dropped. The server disconnects a device whose check can't
// be read, so one failed read must not be reported.
const maxMissedReads = 5

var (
	// gatherMu allows one gather at a time; a second caller waits for the first
	// instead of doing the same work alongside it.
	gatherMu sync.Mutex

	postureMemMu       sync.RWMutex
	postureMemFP       map[string]any
	postureMemPostures map[string]any
	postureMemMissed   map[string]int
	postureMemOK       bool
)

// RefreshPostureMemory gathers everything again: the fingerprint, which can take
// seconds on Windows, and the posture checks.
func RefreshPostureMemory() {
	gatherMu.Lock()
	defer gatherMu.Unlock()
	refreshPostureMemoryLocked()
}

// EnsurePostureMemory fills the cache if nothing has yet, waiting for a gather
// that is already running.
func EnsurePostureMemory() {
	gatherMu.Lock()
	defer gatherMu.Unlock()
	postureMemMu.RLock()
	ok := postureMemOK
	postureMemMu.RUnlock()
	if !ok {
		refreshPostureMemoryLocked()
	}
}

func refreshPostureMemoryLocked() {
	started := time.Now()
	fingerprint, checks := gatherDevicePosture()
	fp := fingerprint.ToMap()

	postureMemMu.Lock()
	defer postureMemMu.Unlock()
	postureMemFP = fp
	storeChecksLocked(checks)
	postureMemOK = len(fp) > 0
	logger.Debug("Fingerprint: gathered fingerprint and posture in %v (ok=%v)", time.Since(started), postureMemOK)
}

// RefreshPostureChecks reads only the posture checks again. It is cheap enough
// to run every minute. fresh also reads what is otherwise read less often.
func RefreshPostureChecks(fresh bool) {
	gatherMu.Lock()
	defer gatherMu.Unlock()
	started := time.Now()
	checks := gatherPostureChecks(fresh)

	postureMemMu.Lock()
	defer postureMemMu.Unlock()
	storeChecksLocked(checks)
	logger.Debug("Fingerprint: read posture checks in %v", time.Since(started))
}

// RefreshPostureChecksWithin is RefreshPostureChecks, but returns after limit
// even if it isn't done, so that connecting never waits on a slow read. The
// read finishes in the background.
func RefreshPostureChecksWithin(limit time.Duration, fresh bool) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		RefreshPostureChecks(fresh)
	}()
	select {
	case <-done:
	case <-time.After(limit):
		logger.Info("Fingerprint: posture checks are taking longer than %v, using the last known values", limit)
	}
}

func storeChecksLocked(checks *PostureChecks) {
	if postureMemMissed == nil {
		postureMemMissed = make(map[string]int)
	}
	postureMemPostures = mergePostures(postureMemPostures, checks.ToMap(), postureMemMissed)
}

// mergePostures returns next, plus the previous value of each check that next
// couldn't read, for up to maxMissedReads refreshes. missed counts them.
func mergePostures(previous, next map[string]any, missed map[string]int) map[string]any {
	merged := maps.Clone(next)
	for key := range next {
		delete(missed, key)
	}
	for key, value := range previous {
		if _, read := next[key]; read {
			continue
		}
		missed[key]++
		if missed[key] <= maxMissedReads {
			merged[key] = value
		}
	}
	return merged
}

// SnapshotPostureMemory returns the cached values. The maps are replaced, never
// changed, by a refresh.
func SnapshotPostureMemory() (fp map[string]any, postures map[string]any, ok bool) {
	postureMemMu.RLock()
	defer postureMemMu.RUnlock()
	if !postureMemOK {
		logger.Debug("Fingerprint: SnapshotPostureMemory() miss (cache not ready)")
		return nil, nil, false
	}
	return postureMemFP, postureMemPostures, true
}
