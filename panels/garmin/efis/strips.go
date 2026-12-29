package efis

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
)

// Where the runways are, for the views that draw them on the ground:
// synthetic vision, the moving maps and the Demo Aircraft window.

const ftNM = 6076.12

// RunwayEnd is a runway seen from one of its ends: where it starts, and the true
// course from there to the other end.
type RunwayEnd struct {
	Name      string // "16R"
	Threshold geo.LatLon
	Course    float64
}

// At is the point ft along the runway from the threshold and right ft to
// the right of the centre line.
func (e RunwayEnd) At(ft, right float64) geo.LatLon {
	return geo.Destination(geo.Destination(e.Threshold, e.Course, ft/ftNM), e.Course+90, right/ftNM)
}

// Strip is one runway.
type Strip struct {
	Ends           [2]RunwayEnd
	LongFt, HalfFt float64 // the length, and half the width, feet
	Airport        string
}

// Strips are an airport's runways. They lie between the thresholds the
// gateway gives (thr, "RW16R"). A runway it has none for is drawn through
// the airport's reference point along the heading its name gives.
func Strips(w *navdb.Waypoint, thr map[string]geo.LatLon) []Strip {
	mv := w.MagVar
	if math.IsNaN(mv) {
		mv = 0
	}
	var out []Strip
	done := map[string]bool{}
	add := func(na, nb string, a, b geo.LatLon, widthFt int) {
		long := geo.Distance(a, b) * ftNM
		if widthFt <= 0 { // the simulator's data has no width
			widthFt = 100
			if long > 6500 {
				widthFt = 150
			}
		}
		crs := geo.Bearing(a, b)
		out = append(out, Strip{[2]RunwayEnd{{na, a, crs}, {nb, b, geo.Bearing(b, a)}}, long, float64(max(widthFt, 75)) / 2, w.Ident})
		done[na], done[nb] = true, true
	}
	for _, r := range w.Runways {
		na, nb, _ := strings.Cut(r.Name, "/")
		na, nb = strings.TrimSpace(na), strings.TrimSpace(nb)
		if nb == "" {
			nb = OtherEnd(na)
		}
		a, okA := thr["RW"+na]
		b, okB := thr["RW"+nb]
		if !okA || !okB || geo.Distance(a, b) < 0.1 {
			hdg, ok := RunwayHeading(r.Name)
			if !ok || r.LengthFt <= 0 {
				continue
			}
			half := float64(r.LengthFt) / 2 / ftNM
			a, b = geo.Destination(w.Pos, hdg+mv+180, half), geo.Destination(w.Pos, hdg+mv, half)
		}
		add(na, nb, a, b, r.WidthFt)
	}
	names := make([]string, 0, len(thr))
	for n := range thr {
		names = append(names, strings.TrimPrefix(n, "RW"))
	}
	sort.Strings(names)
	for _, na := range names {
		nb := OtherEnd(na)
		if b, ok := thr["RW"+nb]; ok && !done[na] && !done[nb] && geo.Distance(thr["RW"+na], b) >= 0.1 {
			add(na, nb, thr["RW"+na], b, 0)
		}
	}
	return out
}

// OtherEnd is the name of the same runway the other way: "34L" of "16R".
func OtherEnd(n string) string {
	num := strings.TrimRight(n, "LRCTW")
	v, err := strconv.Atoi(num)
	if err != nil || v < 1 || v > 36 {
		return ""
	}
	s := strconv.Itoa((v+17)%36 + 1)
	if len(s) < 2 {
		s = "0" + s
	}
	switch side := n[len(num):]; side {
	case "L":
		return s + "R"
	case "R":
		return s + "L"
	default:
		return s + side
	}
}

// StripsNear are the runways of the airports within nm of here. procs, the
// panel's procedures over the bus, gives the thresholds: it asks the gateway
// for an airport the first time it is near, and until the answer is there the
// runway is placed by its name. A gateway whose sim panel has no airport
// records is not asked, as each try would fail and be logged; this host's
// procedure file is used then. env, port and procs may be nil.
func StripsNear(port bus.Port, env *navbus.Env, procs *navdb.ProcDB, here geo.LatLon, nm float64) (out []Strip) {
	if env == nil || env.DB == nil {
		return nil
	}
	from := env.CIFP
	if port != nil {
		for _, s := range port.Directory().ByRole("sim") {
			if s.Desc != nil && s.Desc.HasCap(navbus.CapProcs) {
				from = procs
			}
		}
	}
	for _, w := range env.DB.InBox(here, nm) {
		if w.Kind != navdb.Airport || geo.Distance(here, w.Pos) > nm {
			continue
		}
		var thr map[string]geo.LatLon
		if navdb.FetchableIdent(w.Ident) {
			if ap, ok := from.Known(w.Ident); ok && ap != nil {
				thr = ap.Runways
			}
		}
		out = append(out, Strips(w, thr)...)
	}
	return out
}

// RunwayFinder finds the runways of the airports within nm of a point.
type RunwayFinder func(here geo.LatLon, nm float64) []Strip

// RunwaysFrom is StripsNear for a panel, for the views of one frame: a map
// can be centred away from the aircraft.
func RunwaysFrom(port bus.Port, env *navbus.Env, procs *navdb.ProcDB) RunwayFinder {
	return func(here geo.LatLon, nm float64) []Strip { return StripsNear(port, env, procs, here, nm) }
}
