package navdb

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/geo"
)

// Navaids come from several sources that have most of them in common. The
// simulator's are used first: its frequencies are the ones a radio in it
// receives. X-Plane's file is next, then the open data. A station that
// several sources have is one waypoint, and the ones used later still fill
// in what the first does not say (MSFS lists no names).

// How far apart, in NM, waypoints of one ident and kind may be and still be
// one station. The sources disagree by up to about 20 NM on a few, and then
// the frequency tells.
const (
	sameNavaid     = 5
	sameNavaidFreq = 30
)

// sameStation reports whether two navaids of one ident and kind, dNM apart,
// are one station.
func sameStation(a, b *Waypoint, dNM float64) bool {
	return dNM < sameNavaid || dNM < sameNavaidFreq && a.Source != b.Source && a.FreqKHz != 0 && math.Abs(a.FreqKHz-b.FreqKHz) < 0.5
}

// navaidRank orders the sources of navaids: the highest is used.
func navaidRank(s Source) int {
	switch s {
	case SourceSimulator:
		return 3
	case SourceXPlaneFix:
		return 2
	case SourceOpenData:
		return 1
	}
	return 0
}

// AddNavaids adds VORs and NDBs, and returns how many it added. One that the
// database has from a source used before stays; one from a source used later
// is replaced. A fix of the same ident at the station goes, because the
// simulator lists its navaids among its waypoints too. A DME that belongs to
// an NDB is left out: it would show as a VOR on top of it.
func (db *DB) AddNavaids(ws []*Waypoint) int {
	db.mu.Lock()
	defer db.mu.Unlock()
	gone := map[*Waypoint]bool{}
	added := map[string][]*Waypoint{}
	var add []*Waypoint
next:
	for _, w := range ws {
		ident := strings.ToUpper(strings.TrimSpace(w.Ident))
		if ident == "" || w.Kind != VOR && w.Kind != NDB || !db.permits(w) {
			continue
		}
		var drop []*Waypoint
		have := append(append([]*Waypoint(nil), db.byIdent[ident]...), added[ident]...)
		for _, x := range have {
			if gone[x] {
				continue
			}
			d := geo.Distance(x.Pos, w.Pos)
			switch {
			case x.Kind == w.Kind && sameStation(x, w, d):
				if navaidRank(x.Source) >= navaidRank(w.Source) {
					continue next
				}
				w = fillNavaid(w, x)
				drop = append(drop, x)
			case x.Kind == NDB && w.SubType == "DME" && d < 1:
				continue next
			case x.Kind == VOR && x.SubType == "DME" && w.Kind == NDB && d < 1,
				x.Kind == Intersection && d < 1:
				drop = append(drop, x)
			}
		}
		for _, x := range drop {
			gone[x] = true
		}
		if w.Ident != ident {
			c := *w
			c.Ident, w = ident, &c
		}
		add = append(add, w)
		added[ident] = append(added[ident], w)
	}
	db.removeAll(gone)
	n := 0
	for _, w := range add {
		if !gone[w] { // an NDB of the same list took its place
			db.add(w)
			n++
		}
	}
	return n
}

// fillNavaid returns w with what it lacks taken from old, the same station
// of another source. w itself is not changed: a page may be showing it.
func fillNavaid(w, old *Waypoint) *Waypoint {
	c := *w
	if c.raw == nil {
		c.raw = w
	}
	if c.Name == "" {
		c.Name = old.Name
	}
	if c.Region == "" {
		c.Region = old.Region
	}
	if c.SubType == "" || c.SubType == "VOR-DME" && old.SubType == "VORTAC" {
		c.SubType = old.SubType
	}
	if c.ElevFt == 0 {
		c.ElevFt = old.ElevFt
	}
	if math.IsNaN(c.MagVar) {
		c.MagVar = old.MagVar
	}
	if c.FreqKHz == 0 {
		c.FreqKHz = old.FreqKHz
	}
	return &c
}

// sameFacts reports whether two waypoints of one place say the same.
func sameFacts(a, b *Waypoint) bool {
	return a.Name == b.Name && a.Region == b.Region && a.SubType == b.SubType && a.ElevFt == b.ElevFt && a.FreqKHz == b.FreqKHz &&
		(a.MagVar == b.MagVar || math.IsNaN(a.MagVar) && math.IsNaN(b.MagVar))
}

// removeAll is remove for many at once (db.mu held).
func (db *DB) removeAll(gone map[*Waypoint]bool) {
	if len(gone) == 0 {
		return
	}
	drop := func(list []*Waypoint) []*Waypoint {
		out := make([]*Waypoint, 0, len(list))
		for _, x := range list {
			if !gone[x] {
				out = append(out, x)
			}
		}
		return out
	}
	db.all = drop(db.all)
	idents, cells := map[string]bool{}, map[cell]bool{}
	for w := range gone {
		idents[w.Ident], cells[cellOf(w.Pos)] = true, true
	}
	for id := range idents {
		if l := drop(db.byIdent[id]); len(l) > 0 {
			db.byIdent[id] = l
		} else {
			delete(db.byIdent, id)
		}
	}
	for c := range cells {
		db.grid[c] = drop(db.grid[c])
	}
	db.dirty = true
}

// XPlaneNavFile returns the earth_nav.dat of the X-Plane installed on this
// computer, or "" when there is none. Like earth_fix.dat, Custom Data is
// preferred, and the file is read at run time only and never copied: it is
// licensed with X-Plane.
func XPlaneNavFile() string {
	return xplaneFile(xplaneSettingsDirs(), "earth_nav.dat")
}

// LoadXPlaneNavFile adds the navaids of an X-Plane earth_nav.dat file, and
// returns how many it added.
func LoadXPlaneNavFile(db *DB, path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("navdb: %w", err)
	}
	defer f.Close()
	n, err := LoadXPlaneNavaids(db, f)
	if err != nil {
		return n, fmt.Errorf("navdb: %s: %w", path, err)
	}
	return n, nil
}

// LoadXPlaneNavaids reads an X-Plane earth_nav.dat (format 1100 to 1200):
// header lines, then a row per station,
//
//	code lat lon elevation frequency range variation ident terminal region name... type
//
// terminated by "99". It takes the NDBs (code 2), the VORs (3) and the DMEs
// that stand alone (13). The others are parts of an ILS or a GNSS approach,
// or the DME of a VOR that has its own row. VOR and DME frequencies are in
// 10 kHz. The variation is that of a VOR's radials, east positive; the file
// has 0 for the rest.
func LoadXPlaneNavaids(db *DB, r io.Reader) (int, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var ws []*Waypoint
	ended := false
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 1 && f[0] == "99" {
			ended = true
			break
		}
		if len(f) < 11 || f[0] != "2" && f[0] != "3" && f[0] != "13" {
			continue
		}
		var v [6]float64 // lat, lon, elevation, frequency, range, variation
		ok := true
		for i := range v {
			var err error
			if v[i], err = strconv.ParseFloat(f[i+1], 64); err != nil {
				ok = false
			}
		}
		if !ok {
			continue
		}
		typ := f[len(f)-1]
		w := &Waypoint{Ident: f[7], Region: f[9], Name: strings.Join(f[10:len(f)-1], " "), Kind: VOR, SubType: strings.ReplaceAll(typ, "/", "-"),
			Pos: geo.LatLon{Lat: v[0], Lon: v[1]}, ElevFt: v[2], FreqKHz: v[3] * 10, MagVar: math.NaN(), Source: SourceXPlaneFix}
		switch f[0] {
		case "2":
			w.Kind, w.FreqKHz = NDB, v[3]
		case "3":
			w.MagVar = v[5]
		}
		ws = append(ws, w)
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	if len(ws) == 0 && !ended {
		return 0, fmt.Errorf("not an earth_nav.dat file")
	}
	return db.AddNavaids(ws), nil
}
