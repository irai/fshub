package navdb

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/geo"
)

// VFRFileName is the name of the user's file of VFR waypoints.
const VFRFileName = "vfr-waypoints.csv"

// LoadVFRFile adds the VFR waypoints of a CSV file the user supplies: the
// reporting and tracking points of visual charts, which neither simulator
// lists in full. The first line names the columns. code, lat and lon (decimal
// degrees, south and west negative) are needed, name is used when there, and
// any other column is ignored. It returns how many waypoints it added, and
// how many lines it left out because they have no code or no valid position.
func LoadVFRFile(db *DB, path string) (added, skipped int, err error) {
	var ws []*Waypoint
	if err := readCSV(path, true, func(r rec) {
		code := strings.ToUpper(r.get("code"))
		lat, err1 := strconv.ParseFloat(r.get("lat"), 64)
		lon, err2 := strconv.ParseFloat(r.get("lon"), 64)
		// written so that NaN fails too
		if code == "" || err1 != nil || err2 != nil || !(math.Abs(lat) <= 90) || !(math.Abs(lon) <= 180) {
			skipped++
			return
		}
		ws = append(ws, &Waypoint{Ident: code, Name: r.get("name"), Kind: Intersection, Source: SourceVFR,
			Pos: geo.LatLon{Lat: lat, Lon: lon}, MagVar: math.NaN()})
	}); err != nil {
		return 0, skipped, err
	}
	if len(ws) == 0 {
		return 0, skipped, fmt.Errorf("navdb: %s: no waypoints: it needs the columns code, lat and lon", path)
	}
	return db.addVFR(ws), skipped, nil
}

// addVFR adds VFR waypoints. One takes the place of a fix of the same ident
// within 1 NM: X-Plane and MSFS list some VFR waypoints among their fixes, and
// the user's file is the one the user keeps up to date. A navaid stays.
func (db *DB) addVFR(ws []*Waypoint) int {
	db.mu.Lock()
	defer db.mu.Unlock()
	gone := map[*Waypoint]bool{}
	var add []*Waypoint
next:
	for _, w := range ws {
		if !db.permits(w) {
			continue
		}
		var drop []*Waypoint
		for _, x := range db.byIdent[w.Ident] {
			if geo.Distance(x.Pos, w.Pos) >= 1 {
				continue
			}
			switch x.Kind {
			case VOR, NDB:
				continue next
			case Intersection:
				drop = append(drop, x)
			}
		}
		for _, x := range drop {
			gone[x] = true
		}
		add = append(add, w)
	}
	db.removeAll(gone)
	for _, w := range add {
		db.add(w)
	}
	return len(add)
}
