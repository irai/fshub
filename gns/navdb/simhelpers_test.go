package navdb

import (
	"time"

	"github.com/irai/fshub/gns/geo"
)

// simApt is an airport as the simulator gives it.
func simApt(ident string, lat, lon float64) *Waypoint {
	return &Waypoint{Ident: ident, Kind: Airport, Name: ident + " SIM", Pos: geo.LatLon{Lat: lat, Lon: lon}, MagVar: 12,
		Runways: []Runway{{Name: "17/35", LengthFt: 5600}}, Freqs: []Frequency{{Type: "CTAF", Desc: ident, MHz: 127.35}}}
}

// fakeProcs is a procedure source that knows the airports in apts.
func fakeProcs(db *DB, apts map[string]*Waypoint) *ProcDB {
	return NewFetchProcDB(func(ident string) (func() *AirportProcs, error) {
		a := apts[ident]
		if a == nil {
			return nil, nil
		}
		return func() *AirportProcs {
			w := db.Match(ident, Airport, "", a.Pos, a.MagVar)
			w.Name, w.Runways, w.Freqs, w.FromSim = a.Name, a.Runways, a.Freqs, true // as simnav marks it
			return NewAirportProcs(w, a.MagVar, nil)
		}, nil
	}, time.Second, nil)
}
