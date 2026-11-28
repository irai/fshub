package sim

import (
	"context"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
)

// AFCSDisplay gives an aircraft with no autopilot of its own (the demo
// aircraft, fs.AutopilotDisplay) the state of fshub's autopilot, so its
// AP_STATE shows the autopilot that flies it: AP on, in the GFC's modes,
// while the GFC flies through the servos. On a simulator with its own
// autopilot (MSFS, X-Plane) it does nothing: AP_STATE stays the
// simulator's.
//
// The flight control system in charge is AP 1's active unit
// (panels/avsys).
type AFCSDisplay struct{}

// afcsMaxAge is how old AFCS_STATE may be before the aircraft is told no
// flight control system is running.
const afcsMaxAge = time.Second

// Describe implements Extension.
func (AFCSDisplay) Describe(d *bus.Descriptor) {
	d.Subscribes = append(d.Subscribes, labels.AFCSState)
}

// Run implements Extension.
func (AFCSDisplay) Run(ctx context.Context, p *Panel, port bus.Port) {
	ad, ok := p.Sim.(fs.AutopilotDisplay)
	if !ok {
		return
	}
	port.Subscribe(labels.AFCSState)
	tk := time.NewTicker(200 * time.Millisecond)
	defer tk.Stop()
	defer ad.ShowAutopilot(fs.Autopilot{}, false)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tk.C:
			ap, ok := afcsAutopilot(port, now)
			ad.ShowAutopilot(ap, ok)
		}
	}
}

// afcsAutopilot is the state of the flight control system in charge, if
// one is running.
func afcsAutopilot(port bus.Port, now time.Time) (fs.Autopilot, bool) {
	src, ok := avsys.ActiveUnit(port, avsys.AP, 1)
	if !ok {
		return fs.Autopilot{}, false
	}
	st, ok := port.Latest(labels.AFCSState, src)
	if !ok || now.Sub(st.At) > afcsMaxAge || st.Status != bus.Normal {
		return fs.Autopilot{}, false
	}
	return AFCSToAutopilot(labels.DecodeAFCSState(st.Rec)), true
}

// AFCSToAutopilot maps a flight control system's modes onto the
// simulator-style autopilot flags AP_STATE carries. The GFC's lateral
// modes GPS, VOR and LOC are NAV; an approach (VAPP, or GS or GP armed or
// active) is APR; IAS is FLC (speed held with pitch); PIT is attitude hold.
// The heading bug and selected altitude are not set: they are the
// aircraft's.
func AFCSToAutopilot(s labels.AFCSStateRec) fs.Autopilot {
	ap := fs.Autopilot{Master: s.AP, FDActive: s.FD, FDPitch: float64(s.FDPitch), FDBank: float64(s.FDBank)}
	nav := func(m string) bool { return m == "NAV" || m == "GPS" || m == "VOR" || m == "LOC" || m == "VAPP" }
	glide := func(m string) bool { return m == "GS" || m == "GP" }
	switch {
	case s.LatActive == "HDG":
		ap.HeadingHold = true
	case nav(s.LatActive):
		ap.NavHold = true
	}
	switch {
	case s.LatArmed == "HDG":
		ap.HeadingArm = true
	case nav(s.LatArmed):
		ap.NavArm = true
	}
	switch s.VertActive {
	case "ALT":
		ap.AltitudeHold = true
	case "VS":
		ap.VsHold, ap.VerticalHoldLock = true, s.VSRefFPM
	case "IAS":
		ap.FLC, ap.AirspeedHold, ap.AirspeedTarget = true, true, float64(s.IASRefKt)
	case "PIT":
		ap.AttitudeHold = true
	case "GS", "GP":
		ap.ApproachHold = true
	}
	for _, m := range []string{s.VertArm1, s.VertArm2} {
		switch {
		case m == "ALTS":
			ap.AltitudeArm = true
		case glide(m):
			ap.ApproachArm = true
		}
	}
	if s.LatActive == "VAPP" {
		ap.ApproachHold = true
	}
	return ap
}
