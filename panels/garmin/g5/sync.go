package g5

import (
	"math"

	"github.com/irai/fshub/gns/geo"
)

// Heading Bug Auto Sync Mode (PG 3.3.5.2.1, software 8.70): if the
// installer configured it, a push and hold on the menu's Heading item,
// while the autopilot is engaged and the flight director flies a
// navigation lateral mode (GPS, VOR, LOC, BC), keeps the heading bug on
// the aircraft's heading. The Heading item reads SYNC and HDG SYNC shows
// above and left of the attitude indicator. It ends when the pilot turns
// the bug, the autopilot disengages or the lateral mode is no longer a
// navigation mode.
//
// This is the pilot's own action, so the bug moves through the AP 1
// controls as any heading bug change does (panels/avsys); no coupling
// writes it.

// navModes are the flight director's navigation lateral modes.
var navModes = map[string]bool{"GPS": true, "VOR": true, "LOC": true, "BC": true}

// autoSyncAllowed reports whether Auto Sync can run: the autopilot engaged
// in a navigation lateral mode.
func (st state) autoSyncAllowed() bool {
	m := st.apModes()
	return m.ap && navModes[m.lat]
}

// setSyncing starts or ends Auto Sync.
func (p *Panel) setSyncing(on bool) {
	p.mu.Lock()
	p.syncing = on
	p.mu.Unlock()
}

// autoSync keeps the bug on the heading while Auto Sync runs, and ends it
// when the autopilot leaves a navigation mode. It sends only when the bug
// is a degree or more off, so the controls carry a command a degree at a
// time, not one a frame.
func (p *Panel) autoSync() {
	st := p.snapshot()
	if !st.syncing {
		return
	}
	if !st.in.hdgSync || !st.power.on || !st.autoSyncAllowed() {
		p.setSyncing(false)
		return
	}
	hdg, _, ok := st.heading()
	if !ok || !st.apOK {
		return
	}
	if math.Abs(geo.Norm180(hdg-float64(st.ap.HeadingLock))) >= 1 {
		p.syncHeading(st)
	}
}
