package avsys

import (
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/cockpit"
)

// APSettings are what the flight control systems of one AP system share,
// whatever their type: the modes and references they fly, and the switches.
// A reference is 0 when its mode is not engaged, so equal settings compare
// equal. The heading bug and the selected altitude are not here: they are
// the aircraft's (AP_STATE), the same for every unit.
type APSettings struct {
	Modes uint16 // labels.APMode* bits
	Extra uint8  // labels.APExtra* bits
	Turn  int    // turn knob, clicks
	Alt   int    // the altitude held, ft
	VS    int    // fpm
	IAS   int    // kt
}

// Has reports whether every mode bit of m is set.
func (s APSettings) Has(m uint16) bool { return s.Modes&m == m }

// Is reports whether every extra bit of x is set.
func (s APSettings) Is(x uint8) bool { return s.Extra&x == x }

// APUnit is a flight control system's side of APShare.
type APUnit interface {
	// APSettings returns the unit's settings as the others are to see them,
	// and a count of the controls worked on it. prev is what the system had:
	// a unit keeps the parts it has no notion of.
	APSettings(prev APSettings) (s APSettings, presses uint64)
	// LoadAPSettings takes the system's settings, as far as the unit has
	// them. It reports false, and changes nothing, when a control was worked
	// since presses, or when the unit can't take them yet.
	LoadAPSettings(s APSettings, presses uint64) bool
}

// apHold is how long the primary waits for a unit of its own kind to send
// its whole settings, before it tells the others what it really does.
const apHold = 500 * time.Millisecond

// APShare keeps the flight control systems of one AP system the same: the
// autopilot is one, whichever unit's keys are pressed and whichever unit
// flies. It follows the shared-state rules (Shared), over a label rather
// than an object so that nothing outlives its sender: every unit sends the
// system's settings with their version, so a unit that joins gets them from
// any other, also when the one they were set on has gone.
//
// Two things differ from a radio. A flight control system changes its own
// modes (a capture, a disconnect), so the primary, the unit that flies,
// raises the version for those too. And units of different types do not have
// the same modes: the primary sends back what it made of a change, and the
// others show that.
//
// Tick is called from the panel's loop only.
type APShare struct {
	// Whole reports a unit that also sends this one its settings in full
	// (the GFCs' afcs.settings object). Its versions are kept, its settings
	// are not taken from here. May be nil.
	Whole func(bus.PanelInfo) bool

	state   APSettings
	ver     Version
	seen    uint32     // highest counter seen (Lamport)
	last    APSettings // the unit's settings at the last Tick
	presses uint64
	holdTo  time.Time
}

// Describe adds the label to the panel's descriptor.
func (a *APShare) Describe(d *bus.Descriptor) {
	d.Publishes = append(d.Publishes, bus.LabelRate{Label: labels.APShared, MaxHz: labels.Info(labels.APShared).MaxHz})
	d.Subscribes = append(d.Subscribes, labels.APShared)
}

// newest returns the newest settings the other units of the system send.
func (a *APShare) newest(port bus.Port, now time.Time) (st APSettings, v Version, from bus.PanelInfo) {
	prof := cockpit.Current(port)
	n := NumberOf(prof, port.Descriptor().Name(), AP)
	for _, p := range port.Directory().ByRole(Role(AP)) {
		if p.Addr == port.Addr() || Number(prof, p, AP) != n {
			continue
		}
		sig, ok := port.Latest(labels.APShared, p.Addr)
		if !ok || sig.Status != bus.Normal || now.Sub(sig.At) > MaxAge(APC) {
			continue
		}
		r := labels.DecodeAPShared(sig.Rec)
		pv := versionOf(r.Ver)
		a.seen = max(a.seen, pv.N)
		// of two units with the same version, one that is not of our own
		// kind: its settings are taken from here
		if pv.Newer(v) || pv == v && !v.IsZero() && a.whole(from) {
			v, from = pv, p
			st = APSettings{Modes: r.Modes, Extra: r.Extra, Turn: int(r.Turn), Alt: int(r.AltitudeFt), VS: int(r.VSFPM), IAS: int(r.IASKt)}
		}
	}
	return st, v, from
}

func (a *APShare) whole(p bus.PanelInfo) bool { return a.Whole != nil && a.Whole(p) }

// Tick sends the unit's settings and takes a newer version from the other
// units. Call it after each step of the autopilot.
func (a *APShare) Tick(port bus.Port, now time.Time, u APUnit) {
	st, v, from := a.newest(port, now)
	cur, presses := u.APSettings(a.state)
	joined := !a.ver.IsZero() || v.IsZero() // else adopt before anything pressed here counts
	if presses != a.presses && cur != a.last && cur != a.state && joined {
		a.raise(port, cur)
		// what the keys asked of the system can be more than the unit did by
		// itself: HDG on a GFC engages a System 50 that is on in STB
		u.LoadAPSettings(cur, presses)
	}
	a.presses, a.last = presses, cur
	if v.Newer(a.ver) {
		if a.whole(from) {
			a.state, a.ver, a.holdTo = st, v, now.Add(apHold)
		} else if u.LoadAPSettings(st, presses) {
			a.state, a.ver = st, v
			// taking them is not a change of the unit's own; a control worked
			// meanwhile still counts at the next Tick
			var p uint64
			if cur, p = u.APSettings(a.state); p == presses {
				a.last = cur
			}
		} else {
			return // the next Tick tries again
		}
	}
	// the unit that flies says what the autopilot does
	if active, ok := ActiveUnit(port, AP, NumberOf(cockpit.Current(port), port.Descriptor().Name(), AP)); ok &&
		active == port.Addr() && cur != a.state && !now.Before(a.holdTo) {
		a.raise(port, cur)
	}
	a.send(port)
}

func (a *APShare) raise(port bus.Port, s APSettings) {
	a.seen++
	a.state, a.ver = s, Version{N: a.seen, Origin: port.Addr()}
}

func (a *APShare) send(port bus.Port) {
	s := a.state
	port.Publish(labels.APShared, bus.Normal, labels.APSharedRec{Modes: s.Modes, Extra: s.Extra, Turn: int16(s.Turn),
		AltitudeFt: int32(s.Alt), VSFPM: int32(s.VS), IASKt: uint16(max(0, s.IAS)), Ver: sysVersion(a.ver)}.Append(nil))
}

// FlownBy returns the unit that flies the AP system this panel is on, when
// that is another panel. The panel is then a standby: it shows what that
// unit does, and nothing it senses itself may change a mode.
func FlownBy(port bus.Port) (bus.PanelInfo, bool) {
	a, ok := ActiveUnit(port, AP, NumberOf(cockpit.Current(port), port.Descriptor().Name(), AP))
	if !ok || a == port.Addr() {
		return bus.PanelInfo{}, false
	}
	return port.Directory().Get(a)
}
