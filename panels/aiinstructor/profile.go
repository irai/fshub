package aiinstructor

import (
	"math"

	"github.com/irai/fshub/gns/geo"
)

// Profile is how one plate was flown, for the graphs the page shows after
// the lesson: the plate's legs and the aircraft's track over them (the
// horizontal profile), and the plate's altitudes and descent path with the
// aircraft's altitude (the vertical profile). The monitor decides what was
// off the profile; the page only draws it.
//
// A profile is made from the simulator's navigation data, so it stays in
// memory: it is not in the saved debrief.
type Profile struct {
	Plate string `json:"plate"` // the plate in words
	Kind  string `json:"kind"`
	// End is the plate's last fix. Distances are measured to it along the
	// legs, and positions are in NM east (X) and north (Y) of it.
	End   string       `json:"end"`
	Fixes []ProfileFix `json:"fixes"`
	// Path is the plate's descent path, as lines of [distance, altitude]
	// points, one for each fix that has a descent angle into it.
	Path [][][2]float64 `json:"path,omitempty"`
	// Points are the aircraft once a second while a step on the plate was
	// current. Notes are the findings first said then.
	Points []ProfilePoint `json:"points"`
	Notes  []ProfileNote  `json:"notes,omitempty"`
	// Full: the record reached maxProfilePoints and stopped.
	Full bool `json:"full,omitempty"`

	pos  []geo.LatLon // the fixes
	runs int
}

// ProfileFix is a fix of the plate, where it is and what the plate says
// there.
type ProfileFix struct {
	Ident string  `json:"ident"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Dist  float64 `json:"dist"` // NM to the end along the legs
	MinFt float64 `json:"minFt,omitempty"`
	MaxFt float64 `json:"maxFt,omitempty"`
	FAF   bool    `json:"faf,omitempty"`
	MAP   bool    `json:"map,omitempty"`
	// Free: the way to the fix is not a straight line (an arc, a hold, a
	// heading leg). The graph draws a straight dashed line, and the
	// distances along it are the straight line's.
	Free bool `json:"free,omitempty"`
}

// ProfilePoint is the aircraft at one moment on the plate.
type ProfilePoint struct {
	T float64 `json:"t"` // seconds since the lesson began
	// Run counts the steps on the plate: a new run where a step on it
	// begins, so the graph does not join two passes.
	Run   int     `json:"run"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Dist  float64 `json:"dist"` // NM to the end along the legs; below 0 past it
	AltFt float64 `json:"alt"`
	// Xtk is the distance from the plate's track, right positive, and
	// XtkLim its tolerance; XtkLim is 0 where the track is not checked.
	Xtk    float64 `json:"xtk,omitempty"`
	XtkLim float64 `json:"xtkLim,omitempty"`
	// PathFt is the descent path's altitude here and PathLim its
	// tolerance; 0 where there is no path.
	PathFt  float64 `json:"pathFt,omitempty"`
	PathLim float64 `json:"pathLim,omitempty"`
	// FloorFt is the altitude not to be below: the plate's, or the
	// lesson's minimum; 0: none.
	FloorFt float64 `json:"floorFt,omitempty"`
	// Off are the kinds of deviation past their tolerance here (track,
	// path, minimum), whether or not the instructor has said it yet. Out
	// are the findings in effect.
	Off []string `json:"off,omitempty"`
	Out []string `json:"out,omitempty"`
}

// ProfileNote is a finding the instructor said, at the point it was first
// said.
type ProfileNote struct {
	I    int    `json:"i"` // the index in Points
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// maxProfilePoints bounds a plate's record: two hours at one a second.
const maxProfilePoints = 7200

// profileFor is the record of the lesson's plate key, flown on plate d (the
// whole plate, not a step's part of it), and the number of this pass.
func (m *Monitor) profileFor(key string, d *PlateData) (*Profile, int) {
	if i, ok := m.profileAt[key]; ok {
		p := m.profiles[i]
		p.runs++
		return p, p.runs
	}
	p := newProfile(d)
	p.runs = 1
	m.profileAt[key] = len(m.profiles)
	m.profiles = append(m.profiles, p)
	return p, 1
}

func newProfile(d *PlateData) *Profile {
	fx := d.Fixes
	n := len(fx)
	p := &Profile{Plate: d.Title, Kind: d.Kind, End: fx[n-1].Ident, Fixes: make([]ProfileFix, n), pos: make([]geo.LatLon, n)}
	end := fx[n-1].Pos
	dist := 0.0
	for i := n - 1; i >= 0; i-- {
		f := fx[i]
		if i < n-1 {
			dist += geo.Distance(f.Pos, fx[i+1].Pos)
		}
		x, y := plane(end, f.Pos)
		p.Fixes[i] = ProfileFix{Ident: f.Ident, X: r3(x), Y: r3(y), Dist: r3(dist), MinFt: f.MinFt, MaxFt: f.MaxFt, FAF: f.FAF, MAP: f.MAP, Free: f.Free}
		p.pos[i] = f.Pos
	}
	// the descent path as the monitor checks it: from the fix's altitude
	// up at its angle, level at the altitude of the fix before
	for i := 1; i < n; i++ {
		path, ok := d.pathInto(i)
		if !ok {
			continue
		}
		a, b := p.Fixes[i-1].Dist, p.Fixes[i].Dist
		climb := ftPerNM * math.Tan(path.AngleDeg*math.Pi/180)
		top := path.ToAltFt + (a-b)*climb
		line := [][2]float64{}
		if path.FromAltFt > 0 && top > path.FromAltFt {
			line = append(line, [2]float64{a, path.FromAltFt}, [2]float64{r3(b + (path.FromAltFt-path.ToAltFt)/climb), path.FromAltFt})
		} else {
			line = append(line, [2]float64{a, math.Round(top)})
		}
		p.Path = append(p.Path, append(line, [2]float64{b, path.ToAltFt}))
	}
	return p
}

// add records the aircraft at pos, flying to fix `to` of the whole plate,
// with what the monitor found there.
func (p *Profile) add(t float64, to int, pos geo.LatLon, pt ProfilePoint, raised []Event) {
	if len(p.Points) >= maxProfilePoints {
		p.Full = true
		return
	}
	x, y := plane(p.pos[len(p.pos)-1], pos)
	pt.T, pt.X, pt.Y, pt.Dist = math.Round(t), r3(x), r3(y), r3(p.distTo(to, pos))
	pt.AltFt, pt.Xtk = math.Round(pt.AltFt), r3(pt.Xtk)
	pt.PathFt, pt.FloorFt = math.Round(pt.PathFt), math.Round(pt.FloorFt)
	for _, e := range raised {
		p.Notes = append(p.Notes, ProfileNote{I: len(p.Points), Kind: e.Kind, Text: e.Text})
	}
	p.Points = append(p.Points, pt)
}

// distTo is the distance from pos to the plate's end along its legs, for an
// aircraft flying to fix `to`. Before the first fix it adds the distance to
// it; past the last it is negative.
func (p *Profile) distTo(to int, pos geo.LatLon) float64 {
	n := len(p.pos)
	switch {
	case to <= 0 || n == 1:
		return p.Fixes[0].Dist + geo.Distance(pos, p.pos[0])
	case to >= n:
		a, b := p.pos[n-2], p.pos[n-1]
		return geo.Distance(a, b) - geo.AlongTrack(a, b, pos)
	}
	a, b := p.pos[to-1], p.pos[to]
	return p.Fixes[to].Dist + math.Max(0, geo.Distance(a, b)-geo.AlongTrack(a, b, pos))
}

// plane is pos in NM east and north of o.
func plane(o, pos geo.LatLon) (x, y float64) {
	d, b := geo.Distance(o, pos), geo.Rad(geo.Bearing(o, pos))
	return d * math.Sin(b), d * math.Cos(b)
}

// r3 rounds to a thousandth (6 ft in NM), to keep the page's data small.
func r3(v float64) float64 { return math.Round(v*1000) / 1000 }
