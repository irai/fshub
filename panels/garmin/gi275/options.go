package gi275

import (
	"math"
	"strconv"

	"github.com/irai/fshub/gns/geo"
)

// Each page's options, reached from the menu's Page Options (GI 275 PG
// 2.1: on a standby ADI / MFD the menu is full screen and each page has
// its own options). fshub builds the options its pages use.

// toggle is a menu row that switches a setting on and off.
func toggle(label string, get func(s *settings) *bool) item {
	return item{label: label,
		value: func(st state) string { return onOff(*get(&st.settings)) },
		act:   func(p *Panel, _ state) { p.edit(func(s *settings) { b := get(s); *b = !*b }) }}
}

// cycle is a menu row that steps through choices: a touch or a push the
// next, the Small knob or the arrows either way.
func cycle(label string, choices []string, get func(s *settings) *string, show func(string) string) item {
	step := func(p *Panel, n int) {
		p.edit(func(s *settings) {
			v := get(s)
			i := max(0, indexOf(choices, *v))
			*v = choices[((i+n)%len(choices)+len(choices))%len(choices)]
		})
	}
	return item{label: label,
		value: func(st state) string { return show(*get(&st.settings)) },
		adj:   func(p *Panel, _ state, n int) { step(p, n) }}
}

func same(s string) string { return s }

// bearingSources are the bearing pointers' sources ("": off).
var bearingSources = []string{"", "NAV1", "GPS1", "GPS2"}

func bearingName(s string) string {
	if s == "" {
		return "Off"
	}
	return s
}

// optionPages adds the pages' options to the menu.
func optionPages() {
	add := func(page string, items ...item) {
		pages[optPage(page)] = items
		titles[optPage(page)] = page + " Options"
		parents[optPage(page)] = "main"
	}
	add(pageADI,
		item{label: "Misc. Field", value: func(st state) string {
			if st.misc == "" {
				return "Off"
			}
			return st.misc
		}, open: "misc"},
		item{label: "NAV Options", open: "nav"},
		item{label: "Airspeeds", open: "airspeeds"},
		item{label: "Minimums", open: "minimums"},
		item{label: "ADI ACFT Symbol", value: func(st state) string {
			if st.standard {
				return "Standard"
			}
			return "Chevron"
		}, act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.standard = !s.standard }) }},
		// the overlay is in the unit the altimeter is not (PG 1-5)
		item{label: "Overlay", value: func(st state) string {
			switch {
			case !st.overlay:
				return "Off"
			case st.metres:
				return "Feet"
			}
			return "Meters"
		}, act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.overlay = !s.overlay }) }},
	)
	bearings := []item{
		cycle("Bearing 1", bearingSources, func(s *settings) *string { return &s.brgSrc[0] }, bearingName),
		cycle("Bearing 2", bearingSources, func(s *settings) *string { return &s.brgSrc[1] }, bearingName),
	}
	add(pageHSI, bearings...)
	add(pageCDI, item{label: "CDI Source", value: func(st state) string {
		if !st.cdi.OK {
			return "----"
		}
		return st.cdi.Name
	}, act: func(p *Panel, st state) { p.cycleCDI(st) }})
	add(pageHSIMap,
		toggle("Traffic", func(s *settings) *bool { return &s.hsiTraffic }),
		toggle("Terrain", func(s *settings) *bool { return &s.hsiTerrain }),
	)
	add(pageMap,
		cycle("Orientation", []string{orientNorth, orientTrack, orientHeading}, func(s *settings) *string { return &s.mapOrient }, same),
		toggle("Traffic", func(s *settings) *bool { return &s.mapTraffic }),
		toggle("Airspaces", func(s *settings) *bool { return &s.mapAirspc }),
		toggle("Topo", func(s *settings) *bool { return &s.mapTopo }),
		toggle("Runways", func(s *settings) *bool { return &s.mapRunways }),
		item{label: "Restore Defaults", act: func(p *Panel, _ state) {
			p.edit(func(s *settings) {
				d := defaultSettings
				s.mapRange, s.mapOrient, s.mapTraffic, s.mapAirspc, s.mapTopo, s.mapRunways = d.mapRange, d.mapOrient, d.mapTraffic, d.mapAirspc, d.mapTopo, d.mapRunways
				s.panN, s.panE = 0, 0
			})
		}},
	)
	add(pageTraffic, cycle("Altitude Filter", []string{filterNormal, filterAbove, filterBelow, filterAll},
		func(s *settings) *string { return &s.trfcFilter }, same))
	add(pageTerrain,
		toggle("Inhibit", func(s *settings) *bool { return &s.terrInhibit }),
		toggle("Legend", func(s *settings) *bool { return &s.terrLegend }),
	)
	add(pageData, item{label: "Restore Defaults", act: func(p *Panel, _ state) {
		p.edit(func(s *settings) { s.dataFields = defaultDataFields })
	}})
	add(pageFuel, item{label: "Reset Fuel Used", value: func(st state) string {
		return strconv.FormatFloat(st.fuel.usedGal, 'f', 1, 64) + " GAL"
	}, act: func(p *Panel, _ state) {
		p.mu.Lock()
		p.fuel.usedGal = 0
		p.mu.Unlock()
	}})
}

// dataPage is the menu page that picks MFD Data field i.
func dataPage(i int) string { return "data" + strconv.Itoa(i) }

// dataPages add the field lists of the MFD Data page: a touch picks one
// and goes back to the page. The list is longer than a screen: the knob
// or a swipe moves the selection, and the rows scroll with it.
func dataPages() {
	for i := range defaultDataFields {
		var items []item
		for _, f := range dataChoices {
			items = append(items, item{label: f,
				value: func(st state) string {
					if st.dataFields[i] == f {
						return "On"
					}
					return ""
				},
				act: func(p *Panel, _ state) {
					p.edit(func(s *settings) { s.dataFields[i] = f })
					p.back()
				}})
		}
		pages[dataPage(i)] = items
		titles[dataPage(i)] = "Data Field " + strconv.Itoa(i+1)
		parents[dataPage(i)] = ""
	}
}

// pan moves the Map page's centre by a drag: the map follows the finger.
func (p *Panel) pan(st state, dx, dy int) {
	_, up := mapView(nil, st)
	d := math.Hypot(float64(dx), float64(dy)) / (mapPxPerRange / st.mapRange)
	if d == 0 {
		return
	}
	// the centre moves against the drag
	brg := math.Atan2(-float64(dx), float64(dy))*180/math.Pi + up
	to := geo.Destination(geo.LatLon{}, brg, d)
	p.edit(func(s *settings) {
		s.panN += to.Lat * 60
		s.panE += to.Lon * 60
	})
}
