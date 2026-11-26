package navdb

import (
	"math"

	"github.com/irai/fshub/gns/geo"
)

// Demo returns a tiny hand-made database around Sydney, Australia, so the
// unit can run and be tested without downloading data. Positions are
// approximate and NOT for real-world navigation.
func Demo() *DB {
	db := New()
	apt := func(id, name, city string, lat, lon, elev float64, rwys []Runway, freqs []Frequency) {
		db.Add(&Waypoint{Source: SourceDemo, Ident: id, Name: name, City: city, Region: "AU-NSW", Kind: Airport, SubType: "medium_airport",
			Pos: geo.LatLon{Lat: lat, Lon: lon}, ElevFt: elev, MagVar: 12.8, Runways: rwys, Freqs: freqs})
	}
	apt("YSSY", "SYDNEY KINGSFORD SMITH", "SYDNEY", -33.9461, 151.1772, 21,
		[]Runway{{Name: "16R/34L", LengthFt: 12999, WidthFt: 148, Surface: "ASP", Hard: true, Lighted: true},
			{Name: "07/25", LengthFt: 8300, WidthFt: 148, Surface: "ASP", Hard: true, Lighted: true},
			{Name: "16L/34R", LengthFt: 7999, WidthFt: 148, Surface: "ASP", Hard: true, Lighted: true}},
		[]Frequency{{Type: "ATIS", MHz: 126.25}, {Type: "TWR", MHz: 120.5}, {Type: "GND", MHz: 121.7}, {Type: "APP", MHz: 124.4}})
	apt("YSBK", "BANKSTOWN", "SYDNEY", -33.9244, 150.9883, 29,
		[]Runway{{Name: "11C/29C", LengthFt: 4669, WidthFt: 98, Surface: "ASP", Hard: true, Lighted: true}},
		[]Frequency{{Type: "ATIS", MHz: 120.9}, {Type: "TWR", MHz: 132.8}, {Type: "GND", MHz: 119.9}})
	apt("YSCN", "CAMDEN", "CAMDEN", -34.0403, 150.6872, 230,
		[]Runway{{Name: "06/24", LengthFt: 4370, WidthFt: 98, Surface: "ASP", Hard: true}},
		[]Frequency{{Type: "TWR", MHz: 120.1}, {Type: "GND", MHz: 121.9}})
	apt("YSHW", "HOLSWORTHY", "HOLSWORTHY", -33.995, 150.952, 230, nil, nil)
	apt("YWOL", "ILLAWARRA REGIONAL", "WOLLONGONG", -34.5611, 150.7889, 31,
		[]Runway{{Name: "16/34", LengthFt: 5974, WidthFt: 98, Surface: "ASP", Hard: true, Lighted: true}},
		[]Frequency{{Type: "CTAF", MHz: 118.2}})
	apt("YSCB", "CANBERRA", "CANBERRA", -35.3069, 149.1950, 1886,
		[]Runway{{Name: "17/35", LengthFt: 10801, WidthFt: 148, Surface: "ASP", Hard: true, Lighted: true}},
		[]Frequency{{Type: "ATIS", MHz: 127.45}, {Type: "TWR", MHz: 118.7}})
	apt("YGLB", "GOULBURN", "GOULBURN", -34.8103, 149.7261, 2141,
		[]Runway{{Name: "04/22", LengthFt: 4199, WidthFt: 98, Surface: "ASP", Hard: true}}, nil)

	nav := func(id, name, sub string, k Kind, lat, lon, khz float64) {
		db.Add(&Waypoint{Source: SourceDemo, Ident: id, Name: name, Kind: k, SubType: sub, Region: "AU",
			Pos: geo.LatLon{Lat: lat, Lon: lon}, FreqKHz: khz, MagVar: 12.8})
	}
	nav("SY", "SYDNEY", "VOR-DME", VOR, -33.9411, 151.1736, 112100)
	nav("BK", "BANKSTOWN", "NDB", NDB, -33.9178, 150.9842, 293)
	nav("CB", "CANBERRA", "VOR-DME", VOR, -35.3072, 149.1925, 116700)
	nav("WOL", "WOLLONGONG", "NDB", NDB, -34.5583, 150.7908, 398)
	nav("GLB", "GOULBURN", "NDB", NDB, -34.8100, 149.7300, 365)

	fix := func(id string, lat, lon float64) {
		db.Add(&Waypoint{Source: SourceDemo, Ident: id, Kind: Intersection, Region: "YM", Pos: geo.LatLon{Lat: lat, Lon: lon}, MagVar: math.NaN()})
	}
	fix("PROSP", -33.83, 150.93)
	fix("TWRN", -34.1, 150.95)
	fix("WAKKA", -34.4, 150.2)
	return db
}
