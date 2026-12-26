package airspace

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"

	"github.com/irai/fshub/gns/geo"
)

// Encoding of airspaces for the bus (gzipped JSON). The class goes as its
// OpenAir name and a limit's reference by name, so the numbers of Class and
// Ref stay out of it.

type wireLimit struct {
	Ref string  `json:"r"`
	Ft  float64 `json:"f,omitempty"`
}

type wireAirspace struct {
	Name    string       `json:"n"`
	AC      string       `json:"c"`
	Floor   wireLimit    `json:"l"`
	Ceiling wireLimit    `json:"h"`
	Freq    string       `json:"q,omitempty"`
	Station string       `json:"s,omitempty"`
	Points  [][2]float64 `json:"p"` // latitude, longitude
}

// refNames are the references on the bus; one a reader does not know is
// RefUnknown.
var refNames = map[Ref]string{RefMSL: "msl", RefAGL: "agl", RefFL: "fl", RefSurface: "sfc", RefUnlimited: "unl", RefUnknown: "?"}

func toWire(l Limit) wireLimit { return wireLimit{refNames[l.Ref], l.Ft} }

func fromWire(w wireLimit) Limit {
	for r, n := range refNames {
		if n == w.Ref {
			return Limit{Ref: r, Ft: w.Ft}
		}
	}
	return Limit{Ref: RefUnknown}
}

// Encode packs airspaces to send to another host. Points are rounded to
// about a metre.
func Encode(list []*Airspace) ([]byte, error) {
	round := func(v float64) float64 { return math.Round(v*1e5) / 1e5 }
	out := make([]wireAirspace, len(list))
	for i, a := range list {
		w := wireAirspace{Name: a.Name, AC: a.AC, Floor: toWire(a.Floor), Ceiling: toWire(a.Ceiling), Freq: a.Freq, Station: a.Station,
			Points: make([][2]float64, len(a.Points))}
		for j, p := range a.Points {
			w.Points[j] = [2]float64{round(p.Lat), round(p.Lon)}
		}
		out[i] = w
	}
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if err := json.NewEncoder(zw).Encode(out); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Decode unpacks Encode's data. An airspace that prev (which may be nil) has
// too is prev's own, so a Notifier still knows it.
func Decode(b []byte, prev *Set) (*Set, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("airspace: %w", err)
	}
	var in []wireAirspace
	if err := json.NewDecoder(zr).Decode(&in); err != nil {
		return nil, fmt.Errorf("airspace: %w", err)
	}
	type key struct {
		name, ac       string
		floor, ceiling Limit
		first          geo.LatLon
		points         int
	}
	keyOf := func(a *Airspace) key {
		return key{a.Name, a.AC, a.Floor, a.Ceiling, a.Points[0], len(a.Points)}
	}
	known := map[key]*Airspace{}
	if prev != nil {
		for _, a := range prev.All {
			known[keyOf(a)] = a
		}
	}
	s := &Set{}
	for _, w := range in {
		if len(w.Points) < 3 {
			continue
		}
		a := &Airspace{Name: w.Name, AC: w.AC, Class: parseClass(w.AC), Floor: fromWire(w.Floor), Ceiling: fromWire(w.Ceiling),
			Freq: w.Freq, Station: w.Station, Points: make([]geo.LatLon, len(w.Points))}
		for i, p := range w.Points {
			a.Points[i] = geo.LatLon{Lat: p[0], Lon: p[1]}
		}
		if old := known[keyOf(a)]; old != nil {
			a = old
		} else {
			a.bounds()
		}
		s.All = append(s.All, a)
	}
	return s, nil
}
