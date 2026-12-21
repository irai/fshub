package xplane

import (
	"fmt"
	"sync"

	"github.com/irai/fshub/fs"
)

// Landing gear. X-Plane numbers the legs in the order the aircraft's author
// drew them: usually nose, left, right, but the PA-18 has its main wheels
// first and the tail wheel last. So each leg's side comes from where it is
// on the aircraft, not from its number.

const (
	xpGearLegs = 6    // legs read; X-Plane has room for 10, a 747 has 5
	gearCentre = 0.15 // metres from the centre line within which a leg is a nose or tail wheel
)

// Leg positions, as fs.LandingGear has them.
const (
	gearUp     = 0
	gearDown   = 1
	gearMoving = 2 // or not known
)

var (
	varGearRetract = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/gear/acf_gear_retract"}
	varGearDeploy  = gearRefs("sim/flightmodel2/gear/deploy_ratio[%d]", 5) // 0 up, 1 down
	varGearType    = gearRefs("sim/aircraft/parts/acf_gear_type[%d]", 1)   // 0 no leg, 1 skid, 2 and up wheels
	varGearX       = gearRefs("sim/aircraft/parts/acf_gear_xnodef[%d]", 1) // metres right of the centre line
)

func gearRefs(name string, freq int32) (d [xpGearLegs]dataRef) {
	for i := range d {
		d[i] = dataRef{id: newDataRefID(), freq: freq, name: fmt.Sprintf(name, i)}
	}
	return d
}

func init() {
	aircraftDataRefs = append(aircraftDataRefs, varGearRetract)
	aircraftDataRefs = append(aircraftDataRefs, varGearDeploy[:]...)
	aircraftDataRefs = append(aircraftDataRefs, varGearType[:]...)
	aircraftDataRefs = append(aircraftDataRefs, varGearX[:]...)
}

// xpGear holds the gear datarefs as they arrive.
type xpGear struct {
	mu                    sync.Mutex
	retracts, haveRetract bool
	deploy, typ, x        [xpGearLegs]float32
	haveDeploy            [xpGearLegs]bool
}

// gearValue stores a gear dataref value. It reports whether id was one.
func (h *XPlane12) gearValue(id int32, value float32) bool {
	g := &h.gear
	g.mu.Lock()
	defer g.mu.Unlock()
	if id == varGearRetract.id {
		g.retracts, g.haveRetract = value >= 1, true
		return true
	}
	for i := range xpGearLegs {
		switch id {
		case varGearDeploy[i].id:
			g.deploy[i], g.haveDeploy[i] = value, true
			return true
		case varGearType[i].id:
			g.typ[i] = value
			return true
		case varGearX[i].id:
			g.x[i] = value
			return true
		}
	}
	return false
}

// GetLandingGear implements fs.FlightSimulatorInterface.
func (h *XPlane12) GetLandingGear() fs.LandingGear {
	h.gear.mu.Lock()
	defer h.gear.mu.Unlock()
	return h.gear.position()
}

// position is each side's leg. Several legs on a side (an airliner's body
// gear) count as one, up or down only when all are. An aircraft with
// centre legs only, a glider, has them on every side; one with none (four
// float wheels) has its nose follow the sides.
func (g *xpGear) position() fs.LandingGear {
	if g.haveRetract && !g.retracts {
		return fs.LandingGear{Left: gearDown, Right: gearDown, Nose: gearDown}
	}
	const none = -1
	left, right, centre := none, none, none
	for i := range xpGearLegs {
		if g.typ[i] < 2 {
			continue // a tail skid stays down when the wheels go up (S-76)
		}
		side := &centre
		switch {
		case g.x[i] < -gearCentre:
			side = &left
		case g.x[i] > gearCentre:
			side = &right
		}
		at := gearMoving
		switch {
		case !g.haveDeploy[i]:
		case g.deploy[i] <= 0.01:
			at = gearUp
		case g.deploy[i] >= 0.99:
			at = gearDown
		}
		if *side == none {
			*side = at
		} else if *side != at {
			*side = gearMoving
		}
	}
	first := func(vs ...int) int {
		for _, v := range vs {
			if v != none {
				return v
			}
		}
		return gearMoving
	}
	return fs.LandingGear{Left: first(left, right, centre), Right: first(right, left, centre), Nose: first(centre, left, right)}
}
