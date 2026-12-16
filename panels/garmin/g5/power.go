package g5

import (
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The power button and the battery (PG 1.1, 1.3, 1.4.2, 2.1.7). A press
// turns the unit on; once on, a press opens the backlight page, and a
// press there selects Auto. Held for 5 s it turns the unit off.
//
// The G5's battery keeps it going for up to 4 hours when the aircraft's
// power is lost (PG 1). fshub has no battery to read, so it keeps one:
// with the bus voltage the simulator reports below 10 V the unit runs on
// it and drains it over 4 hours; with external power back it charges.
//
// Automatic Power Off is an installer setting, On Ground Only by default
// (IM 5.3.1, Battery page): with it, losing external power on the ground
// turns the unit off instead of running it on the battery. Neither manual
// says more; fshub takes "on the ground" as an airspeed under 30 kt.

// powerState is the unit's power and its battery.
type powerState struct {
	on          bool
	onAt        time.Time // when it was turned on: ALIGNING for alignFor
	battPct     float64   // the battery's charge, 0 to 100 %
	onBatt      bool      // running on the battery: external power lost
	onBattSince time.Time
	charging    bool
	at          time.Time // the last tick
	// backlightOpen: the power button opened the backlight page; with 'On
	// Battery Only' the battery status shows while it is open
	backlightOpen bool
}

const (
	battHours  = 4.0 // endurance from full (PG 1)
	chargeH    = 2.0 // a full charge from empty; the guide does not say
	lowBattPct = 20.0
	// alignFor is how long ALIGNING shows after the unit is turned on: the
	// guide says valid attitude "typically within the first minute" (PG
	// 1.3); the simulator's attitude is good at once, so a short time.
	alignFor = 10 * time.Second
	// externalVolts is the bus voltage below which the G5 has lost
	// external power.
	externalVolts = 10
)

// externalPower reports whether the aircraft powers the unit: with no
// airframe data it is assumed powered.
func externalPower(afr labels.AirframeRec, ok bool) bool { return !ok || afr.BusVolts >= externalVolts }

// tickPower charges or drains the battery, every second.
func (p *Panel) tickPower(port bus.Port) {
	var afr labels.AirframeRec
	rec, ok := efis.Fresh(port, labels.Airframe, 0)
	if ok {
		afr = labels.DecodeAirframe(rec)
	}
	ground := false
	if rec, ok := efis.Fresh(port, labels.AirData, 0); ok {
		ground = labels.DecodeAirData(rec).IAS < groundKt
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.updatePower(p.now(), externalPower(afr, ok), ground)
}

// groundKt is the airspeed under which the unit takes itself to be on the
// ground, for Automatic Power Off.
const groundKt = 30

// updatePower moves the battery on to now. p.mu is held.
func (p *Panel) updatePower(now time.Time, external, ground bool) {
	ps := &p.power
	dt := 0.0
	if !ps.at.IsZero() {
		dt = now.Sub(ps.at).Seconds()
		if dt < 0 || dt > 5 {
			dt = 0 // a gap: count nothing
		}
	}
	ps.at = now
	ps.charging = false
	switch {
	case external:
		if !ps.on && ps.onBatt {
			p.turnOnLocked() // power applied: the unit starts and aligns (PG 1.3)
		}
		ps.onBatt = false
		if ps.battPct < 100 {
			ps.battPct = min(100, ps.battPct+dt*100/(chargeH*3600))
			ps.charging = ps.battPct < 100
		}
	case p.in.battery == battNone, ps.on && !ps.onBatt && p.in.autoOff && ground:
		// no battery, or Automatic Power Off on the ground: the unit goes
		// off with the aircraft's power. Auto Off acts as the power goes;
		// turned on again, the unit runs on its battery.
		ps.onBatt, ps.on = true, false
		p.menu = menuState{}
		ps.backlightOpen = false
	case ps.on:
		if !ps.onBatt {
			ps.onBatt, ps.onBattSince = true, now
		}
		ps.battPct = max(0, ps.battPct-dt*100/(battHours*3600))
		if ps.battPct == 0 {
			ps.on = false // the battery is empty
			p.menu = menuState{}
			ps.backlightOpen = false
		}
	}
}

// pressPower is a press of the power button.
func (p *Panel) pressPower() {
	p.mu.Lock()
	defer p.mu.Unlock()
	ps := &p.power
	switch {
	case !ps.on:
		if !ps.onBatt || (ps.battPct > 0 && p.in.battery != battNone) {
			p.turnOnLocked()
		}
	case ps.backlightOpen:
		p.set.blAuto = true // a second press selects Auto (PG 1.4.2)
		p.saveLocked()
	default:
		p.menu = menuState{}
		ps.backlightOpen = true
	}
}

// holdPower is the power button held for 5 s: the unit turns off.
func (p *Panel) holdPower() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.power.on {
		if ps := &p.power; !ps.onBatt || (ps.battPct > 0 && p.in.battery != battNone) {
			p.turnOnLocked()
		}
		return
	}
	p.power.on = false
	p.power.backlightOpen = false
	p.menu = menuState{}
}

// turnOnLocked turns the unit on: it aligns, and shows the page it is
// configured to start on (PG 1.3, 1.5.1). p.mu is held.
func (p *Panel) turnOnLocked() {
	p.power.on, p.power.onAt = true, p.now()
	p.set.page = pagePFD
	if p.in.startHSI && p.in.hsiPage {
		p.set.page = pageHSI
	}
}

// aligning reports whether the attitude is still aligning after power on.
func (st state) aligning() bool {
	return !st.power.onAt.IsZero() && st.now.Sub(st.power.onAt) < alignFor
}

// showBattery reports whether the Battery Status Indicator shows (PG
// 2.1.7): always, or on battery power, or while the power button's page
// is open with 'On Battery Only'.
func (st state) showBattery() bool {
	switch st.in.battery {
	case battAlways:
		return true
	case battOnBattery:
		return st.power.onBatt || st.power.backlightOpen
	}
	return false
}

// turnBacklight steps the manual backlight level: a turn leaves Auto.
func (p *Panel) turnBacklight(n int) {
	p.edit(func(s *settings) {
		s.blAuto = false
		s.backlight = max(1, min(100, s.backlight+n*5))
	})
}
