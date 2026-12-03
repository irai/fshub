package navdb

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/geo"
)

// LoadDir builds a database from a folder holding OurAirports CSV files
// (airports.csv, navaids.csv, and optionally runways.csv,
// airport-frequencies.csv) and optionally an X-Plane earth_fix.dat.
// Missing optional files are skipped.
func LoadDir(dir string) (*DB, error) {
	db := New()
	apts := map[string]*Waypoint{}

	if err := readCSV(filepath.Join(dir, "airports.csv"), true, func(r rec) {
		typ := r.get("type")
		if typ == "closed" || typ == "balloonport" {
			return
		}
		ident := r.get("gps_code")
		if ident == "" {
			ident = r.get("ident")
		}
		if ident == "" || len(ident) > 5 || strings.ContainsRune(ident, '-') {
			return
		}
		w := &Waypoint{
			Ident:   ident,
			Name:    r.get("name"),
			City:    r.get("municipality"),
			Region:  r.get("iso_region"),
			Kind:    Airport,
			SubType: typ,
			Pos:     geo.LatLon{Lat: r.float("latitude_deg"), Lon: r.float("longitude_deg")},
			ElevFt:  r.float("elevation_ft"),
			MagVar:  math.NaN(),
			Source:  SourceOpenData,
		}
		db.Add(w)
		apts[r.get("ident")] = w
	}); err != nil {
		return nil, err
	}

	if err := readCSV(filepath.Join(dir, "navaids.csv"), true, func(r rec) {
		typ := r.get("type")
		var k Kind
		switch typ {
		case "VOR", "VOR-DME", "VORTAC", "TACAN", "DME":
			k = VOR
		case "NDB", "NDB-DME":
			k = NDB
		default:
			return
		}
		mv := math.NaN()
		if s := r.get("magnetic_variation_deg"); s != "" {
			mv = r.float("magnetic_variation_deg")
		}
		db.Add(&Waypoint{
			Ident:   r.get("ident"),
			Name:    r.get("name"),
			Region:  r.get("iso_country"),
			Kind:    k,
			SubType: typ,
			Pos:     geo.LatLon{Lat: r.float("latitude_deg"), Lon: r.float("longitude_deg")},
			ElevFt:  r.float("elevation_ft"),
			MagVar:  mv,
			FreqKHz: r.float("frequency_khz"),
			Source:  SourceOpenData,
		})
	}); err != nil {
		return nil, err
	}

	_ = readCSV(filepath.Join(dir, "runways.csv"), false, func(r rec) {
		a := apts[r.get("airport_ident")]
		if a == nil || r.get("closed") == "1" {
			return
		}
		surf := strings.ToUpper(r.get("surface"))
		hard := strings.Contains(surf, "ASP") || strings.Contains(surf, "CON") || strings.Contains(surf, "BIT") || strings.Contains(surf, "PEM")
		name := r.get("le_ident")
		if he := r.get("he_ident"); he != "" {
			name += "/" + he
		}
		a.Runways = append(a.Runways, Runway{
			Name:     name,
			LengthFt: int(r.float("length_ft")),
			WidthFt:  int(r.float("width_ft")),
			Surface:  r.get("surface"),
			Hard:     hard,
			Lighted:  r.get("lighted") == "1",
		})
	})

	_ = readCSV(filepath.Join(dir, "airport-frequencies.csv"), false, func(r rec) {
		a := apts[r.get("airport_ident")]
		if a == nil {
			return
		}
		a.Freqs = append(a.Freqs, Frequency{Type: r.get("type"), Desc: r.get("description"), MHz: r.float("frequency_mhz")})
	})

	if f, err := os.Open(filepath.Join(dir, "earth_fix.dat")); err == nil {
		defer f.Close()
		if err := LoadXPlaneFixes(db, f); err != nil {
			return nil, err
		}
	}
	return db, nil
}

// XPlaneFixFile returns the earth_fix.dat of the X-Plane installed on this
// computer, or "" when there is none. X-Plane records each install folder
// in x-plane_install_12.txt (and _11.txt) in the user's local settings
// folder. Navigation data the user bought (Custom Data) is preferred over
// the data X-Plane ships (Resources/default data). The file is read at run
// time only and never copied (AGENTS.md data licensing).
func XPlaneFixFile() string {
	return xplaneFixFile(xplaneSettingsDirs())
}

// xplaneSettingsDirs are the folders X-Plane's install list may be in.
func xplaneSettingsDirs() []string {
	var dirs []string
	if d, err := os.UserCacheDir(); err == nil {
		dirs = append(dirs, d) // Windows: %LOCALAPPDATA%; macOS: ~/Library/Caches
	}
	if h, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(h, "Library", "Preferences"), filepath.Join(h, ".x-plane"))
	}
	return dirs
}

// xplaneRoots returns the X-Plane install folders listed in
// x-plane_install_12.txt (then _11.txt) in dirs.
func xplaneRoots(dirs []string) []string {
	var roots []string
	for _, d := range dirs {
		for _, name := range []string{"x-plane_install_12.txt", "x-plane_install_11.txt"} {
			b, err := os.ReadFile(filepath.Join(d, name))
			if err != nil {
				continue
			}
			for _, line := range strings.Split(string(b), "\n") {
				if root := strings.TrimSpace(line); root != "" {
					roots = append(roots, root)
				}
			}
		}
	}
	return roots
}

func xplaneFixFile(dirs []string) string {
	return xplaneFile(dirs, "earth_fix.dat")
}

// XPlaneAirspaceFile returns the OpenAir airspace file of the X-Plane
// installed on this computer (airspaces/airspace.txt, worldwide), or ""
// when there is none. Like earth_fix.dat, Custom Data is preferred and the
// file is read at run time only, never copied: it is licensed with X-Plane.
func XPlaneAirspaceFile() string {
	return xplaneFile(xplaneSettingsDirs(), filepath.Join("airspaces", "airspace.txt"))
}

// xplaneFile returns rel under Custom Data, then under Resources/default
// data, of the first X-Plane install that has it.
func xplaneFile(dirs []string, rel string) string {
	for _, root := range xplaneRoots(dirs) {
		for _, p := range []string{filepath.Join(root, "Custom Data", rel),
			filepath.Join(root, "Resources", "default data", rel)} {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p
			}
		}
	}
	return ""
}

// LoadXPlaneFixFile adds the fixes of an X-Plane earth_fix.dat file.
func LoadXPlaneFixFile(db *DB, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("navdb: %w", err)
	}
	defer f.Close()
	if err := LoadXPlaneFixes(db, f); err != nil {
		return fmt.Errorf("navdb: %s: %w", path, err)
	}
	return nil
}

// LoadXPlaneFixes reads an X-Plane earth_fix.dat (1101/1200 format):
// header lines, then "lat lon ident ..." per fix, terminated by "99". The
// AIRAC cycle the header names ("data cycle 2406") becomes the database's
// version: the fixes are the part of fshub's data that has one.
func LoadXPlaneFixes(db *DB, r io.Reader) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for line := 0; sc.Scan(); line++ {
		if line < 3 {
			if c, ok := xplaneHeaderCycle(sc.Text()); ok {
				db.SetVersion(Version{Region: "X-Plane", Cycle: c})
				continue
			}
		}
		f := strings.Fields(sc.Text())
		if len(f) < 3 {
			continue
		}
		if f[0] == "99" {
			break
		}
		lat, err1 := strconv.ParseFloat(f[0], 64)
		lon, err2 := strconv.ParseFloat(f[1], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		region := ""
		if len(f) >= 5 {
			region = f[4]
		}
		db.Add(&Waypoint{Ident: f[2], Kind: Intersection, Region: region, Pos: geo.LatLon{Lat: lat, Lon: lon}, MagVar: math.NaN(), Source: SourceXPlaneFix})
	}
	return sc.Err()
}

type rec struct {
	cols map[string]int
	row  []string
}

func (r rec) get(name string) string {
	i, ok := r.cols[name]
	if !ok || i >= len(r.row) {
		return ""
	}
	return strings.TrimSpace(r.row[i])
}

func (r rec) float(name string) float64 {
	v, _ := strconv.ParseFloat(r.get(name), 64)
	return v
}

func readCSV(path string, required bool, fn func(rec)) error {
	f, err := os.Open(path)
	if err != nil {
		if !required && os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("navdb: %w", err)
	}
	defer f.Close()
	cr := csv.NewReader(bufio.NewReader(f))
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	hdr, err := cr.Read()
	if err != nil {
		return fmt.Errorf("navdb: %s: %w", path, err)
	}
	cols := map[string]int{}
	for i, h := range hdr {
		cols[strings.TrimSpace(strings.TrimPrefix(h, string(rune(0xFEFF))))] = i
	}
	for {
		row, err := cr.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			continue
		}
		fn(rec{cols: cols, row: row})
	}
}
