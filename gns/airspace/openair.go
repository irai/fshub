package airspace

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/geo"
)

// OpenAir records handled (the public OpenAir format, as used by gliding
// and paragliding airspace files):
//
//	AC class        AN name        AL floor       AH ceiling
//	AF frequency    AG station     * comment
//	DP coord        polygon point
//	V X=coord       arc / circle centre
//	V D=+|-         arc direction (clockwise / anticlockwise), reset to + per airspace
//	DA r,a1,a2      arc of radius r NM from bearing a1 to a2 around X
//	DB c1,c2        arc around X from c1 to c2
//	DC r            circle of radius r NM around X
//
// Labels (AT), styling (SP, SB) and airways (DY) are ignored.

// arcStepDeg is the angular spacing of points generated for arcs and circles.
const arcStepDeg = 3.0

var coordRE = regexp.MustCompile(`([0-9][0-9.:]*)\s*([NSns])[\s,]*([0-9][0-9.:]*)\s*([EWew])`)

// parseDMS parses "DD:MM:SS.s", "DD:MM.mm" or "DD.dddd".
func parseDMS(s string) (float64, error) {
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, fmt.Errorf("bad angle %q", s)
	}
	v, div := 0.0, 1.0
	for _, p := range parts {
		f, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return 0, fmt.Errorf("bad angle %q", s)
		}
		v += f / div
		div *= 60
	}
	return v, nil
}

// parseCoords returns all coordinates found in s.
func parseCoords(s string) ([]geo.LatLon, error) {
	m := coordRE.FindAllStringSubmatch(s, -1)
	if m == nil {
		return nil, fmt.Errorf("no coordinate in %q", s)
	}
	var out []geo.LatLon
	for _, g := range m {
		lat, err := parseDMS(g[1])
		if err != nil {
			return nil, err
		}
		lon, err := parseDMS(g[3])
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(g[2], "S") {
			lat = -lat
		}
		if strings.EqualFold(g[4], "W") {
			lon = -lon
		}
		if lat > 90 || lon > 180 {
			return nil, fmt.Errorf("coordinate out of range in %q", s)
		}
		out = append(out, geo.LatLon{Lat: lat, Lon: lon})
	}
	return out, nil
}

var numRE = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*(FT|F|M)?`)

// parseLimit parses an AL/AH value such as "SFC", "GND", "UNL", "FL95",
// "3500ft", "3500 MSL", "3500ft AMSL", "1500ft AGL", "1000m" or "MSL".
func parseLimit(s string) (Limit, error) {
	u := strings.ToUpper(strings.TrimSpace(s))
	switch u {
	case "SFC", "GND", "SURFACE", "0", "0FT", "GROUND":
		return Limit{Ref: RefSurface}, nil
	case "UNL", "UNLIM", "UNLIMITED", "UNLTD":
		return Limit{Ref: RefUnlimited}, nil
	case "MSL":
		return Limit{Ref: RefMSL}, nil
	}
	if strings.HasPrefix(u, "FL") {
		f, err := strconv.ParseFloat(strings.TrimSpace(u[2:]), 64)
		if err != nil {
			return Limit{Ref: RefUnknown}, fmt.Errorf("bad flight level %q", s)
		}
		return Limit{Ref: RefFL, Ft: f * 100}, nil
	}
	m := numRE.FindStringSubmatch(strings.ReplaceAll(u, "MSL", " "))
	if m == nil {
		return Limit{Ref: RefUnknown}, fmt.Errorf("bad altitude %q", s)
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	if m[2] == "M" {
		v = math.Round(v * 3.28084)
	}
	ref := RefMSL
	if strings.Contains(u, "AGL") || strings.Contains(u, "AGND") || strings.Contains(u, "ASFC") ||
		strings.Contains(u, "GND") || strings.Contains(u, "SFC") {
		ref = RefAGL
		if v == 0 {
			ref = RefSurface
		}
	}
	return Limit{Ref: ref, Ft: v}, nil
}

// arc appends points around centre from bearing a1 to a2 (true degrees) at
// radiusNM, clockwise when cw. Equal bearings give a full circle.
func arc(pts []geo.LatLon, centre geo.LatLon, radiusNM, a1, a2 float64, cw bool) []geo.LatLon {
	sweep := geo.Norm360(a2 - a1)
	if !cw {
		sweep = geo.Norm360(a1 - a2)
	}
	if sweep == 0 {
		sweep = 360
	}
	n := int(math.Ceil(sweep / arcStepDeg))
	dir := 1.0
	if !cw {
		dir = -1
	}
	for i := 0; i <= n; i++ {
		pts = append(pts, geo.Destination(centre, a1+dir*sweep*float64(i)/float64(n), radiusNM))
	}
	return pts
}

// Parse reads an OpenAir file. Lines that cannot be understood are skipped
// and listed in Set.Warnings; airspaces with fewer than three boundary points
// are dropped.
func Parse(r io.Reader) (*Set, error) {
	s := &Set{}
	var cur *Airspace
	var centre geo.LatLon
	haveCentre, cw := false, true
	finish := func() {
		if cur == nil {
			return
		}
		// drop a closing point equal to the first
		if n := len(cur.Points); n > 1 && geo.Distance(cur.Points[0], cur.Points[n-1]) < 1e-4 {
			cur.Points = cur.Points[:n-1]
		}
		if len(cur.Points) >= 3 {
			cur.bounds()
			s.All = append(s.All, cur)
		} else {
			s.Warnings = append(s.Warnings, fmt.Sprintf("airspace %q has no usable boundary; dropped", cur.Name))
		}
		cur = nil
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\xef\xbb\xbf")) // UTF-8 BOM
		if text == "" || strings.HasPrefix(text, "*") {
			continue
		}
		rec, arg := text, ""
		if i := strings.IndexAny(text, " \t"); i > 0 {
			rec, arg = text[:i], strings.TrimSpace(text[i+1:])
		}
		rec = strings.ToUpper(rec)
		warn := func(err error) {
			s.Warnings = append(s.Warnings, fmt.Sprintf("line %d: %v", line, err))
		}
		if rec == "AC" {
			finish()
			cur = &Airspace{AC: strings.ToUpper(arg), Class: parseClass(strings.ToUpper(arg)),
				Floor: Limit{Ref: RefSurface}, Ceiling: Limit{Ref: RefUnknown}}
			haveCentre, cw = false, true
			continue
		}
		if cur == nil {
			if rec != "SP" && rec != "SB" && rec != "AT" {
				warn(fmt.Errorf("%s before any AC record", rec))
			}
			continue
		}
		var err error
		switch rec {
		case "AN":
			cur.Name = arg
		case "AL":
			cur.Floor, err = parseLimit(arg)
		case "AH":
			cur.Ceiling, err = parseLimit(arg)
		case "AF":
			cur.Freq = arg
		case "AG":
			cur.Station = arg
		case "AT", "SP", "SB", "AY", "AI":
		case "DP":
			var c []geo.LatLon
			if c, err = parseCoords(arg); err == nil {
				cur.Points = append(cur.Points, c[0])
			}
		case "V":
			kv := strings.SplitN(arg, "=", 2)
			if len(kv) != 2 {
				err = fmt.Errorf("bad V record %q", arg)
				break
			}
			switch strings.ToUpper(strings.TrimSpace(kv[0])) {
			case "X":
				var c []geo.LatLon
				if c, err = parseCoords(kv[1]); err == nil {
					centre, haveCentre = c[0], true
				}
			case "D":
				cw = strings.TrimSpace(kv[1]) != "-"
			}
		case "DA":
			f := strings.Split(arg, ",")
			if len(f) != 3 || !haveCentre {
				err = fmt.Errorf("bad DA record %q (needs radius,start,end and a V X= centre)", arg)
				break
			}
			var v [3]float64
			for i := range f {
				if v[i], err = strconv.ParseFloat(strings.TrimSpace(f[i]), 64); err != nil {
					break
				}
			}
			if err == nil {
				cur.Points = arc(cur.Points, centre, v[0], v[1], v[2], cw)
			}
		case "DB":
			var c []geo.LatLon
			if c, err = parseCoords(arg); err == nil && (len(c) != 2 || !haveCentre) {
				err = fmt.Errorf("bad DB record %q (needs two coordinates and a V X= centre)", arg)
			}
			if err == nil {
				r := geo.Distance(centre, c[0])
				a1, a2 := geo.Bearing(centre, c[0]), geo.Bearing(centre, c[1])
				pts := arc(nil, centre, r, a1, a2, cw)
				pts[0], pts[len(pts)-1] = c[0], c[1] // keep the published end points exactly
				cur.Points = append(cur.Points, pts...)
			}
		case "DC":
			var r float64
			if r, err = strconv.ParseFloat(strings.TrimSpace(arg), 64); err == nil && !haveCentre {
				err = fmt.Errorf("DC without a V X= centre")
			}
			if err == nil {
				pts := arc(nil, centre, r, 0, 0, true)
				cur.Points = append(cur.Points, pts[:len(pts)-1]...)
			}
		default:
			err = fmt.Errorf("unsupported record %s", rec)
		}
		if err != nil {
			warn(err)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	finish()
	return s, nil
}

// LoadFile parses the OpenAir file at path.
func LoadFile(path string) (*Set, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}
