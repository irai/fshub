package gi275

import (
	"encoding/json"
	"log/slog"
	"slices"

	"github.com/irai/fshub/bus"
)

// The crew profile (GI 275 PG p. 20): the active profile keeps every
// setting the crew changes, with no crew action, and the unit starts with
// it. fshub has the 'Default' profile only: naming, copying, importing
// and exporting profiles are not built.
//
// The Vspeed values and the minimum altitude are not kept: they return
// to their defaults at a restart (PG pp. 42, 61). Nor are the page, the
// knob's function, STD BARO and the map's pan, which the flight sets.

// profile is what the crew profile keeps, as saved.
type profile struct {
	Misc       string         `json:"misc"`
	CrsDevs    bool           `json:"crsDevs"`
	CrsSelect  bool           `json:"crsSelect"`
	BackCrs    bool           `json:"backCrs"`
	Backlight  int            `json:"backlight"`
	HPa        bool           `json:"hPa"`
	Metres     bool           `json:"metres"`
	Overlay    bool           `json:"overlay"`
	Standard   bool           `json:"standard"`
	BrgSrc     [2]string      `json:"brgSrc"`
	HSIRange   float64        `json:"hsiRange"`
	HSITraffic bool           `json:"hsiTraffic"`
	HSITerrain bool           `json:"hsiTerrain"`
	MapRange   float64        `json:"mapRange"`
	MapOrient  string         `json:"mapOrient"`
	MapTraffic bool           `json:"mapTraffic"`
	MapAirspc  bool           `json:"mapAirspace"`
	MapTopo    bool           `json:"mapTopo"`
	MapRunways bool           `json:"mapRunways"`
	TrfcRange  float64        `json:"trafficRange"`
	TrfcFilter string         `json:"trafficFilter"`
	TerrRange  float64        `json:"terrainRange"`
	TerrInh    bool           `json:"terrainInhibit"`
	TerrLegend bool           `json:"terrainLegend"`
	DataFields [6]string      `json:"dataFields"`
	VsOn       [nVspeeds]bool `json:"vspeedsOn"`
	Sync       syncChoice     `json:"standbySync"`
	ADICDI     string         `json:"adiCDI"`
}

// syncChoice is Standby SYNC: whether a standby unit shares the BARO
// setting and the CDI source with the rest of the system (PG p. 55).
type syncChoice struct {
	Baro bool `json:"baro"`
	CDI  bool `json:"cdi"`
}

func profileOf(s settings) profile {
	return profile{Misc: s.misc, CrsDevs: s.crsDevs, CrsSelect: s.crsSelect, BackCrs: s.backCrs,
		Backlight: s.backlight, HPa: s.hPa, Metres: s.metres, Overlay: s.overlay, Standard: s.standard,
		BrgSrc: s.brgSrc, HSIRange: s.hsiRange, HSITraffic: s.hsiTraffic, HSITerrain: s.hsiTerrain,
		MapRange: s.mapRange, MapOrient: s.mapOrient, MapTraffic: s.mapTraffic, MapAirspc: s.mapAirspc,
		MapTopo: s.mapTopo, MapRunways: s.mapRunways, TrfcRange: s.trfcRange, TrfcFilter: s.trfcFilter,
		TerrRange: s.terrRange, TerrInh: s.terrInhibit, TerrLegend: s.terrLegend, DataFields: s.dataFields,
		VsOn: s.vsOn, Sync: s.sync, ADICDI: s.adiCDI}
}

// apply sets the profile's settings on s.
func (pr profile) apply(s *settings) {
	s.misc, s.crsDevs, s.crsSelect, s.backCrs = pr.Misc, pr.CrsDevs, pr.CrsSelect, pr.BackCrs
	s.backlight, s.hPa, s.metres, s.overlay, s.standard = max(-5, min(5, pr.Backlight)), pr.HPa, pr.Metres, pr.Overlay, pr.Standard
	s.brgSrc, s.hsiTraffic, s.hsiTerrain = pr.BrgSrc, pr.HSITraffic, pr.HSITerrain
	s.mapOrient, s.mapTraffic, s.mapAirspc, s.mapTopo, s.mapRunways = pr.MapOrient, pr.MapTraffic, pr.MapAirspc, pr.MapTopo, pr.MapRunways
	s.trfcFilter, s.terrInhibit, s.terrLegend = pr.TrfcFilter, pr.TerrInh, pr.TerrLegend
	s.dataFields, s.vsOn, s.sync = pr.DataFields, pr.VsOn, pr.Sync
	s.adiCDI = ""
	if slices.Contains(adiSources, pr.ADICDI) {
		s.adiCDI = pr.ADICDI
	}
	// ranges only when saved: a profile from an older fshub keeps the
	// defaults
	for _, r := range []struct {
		to   *float64
		from float64
	}{{&s.hsiRange, pr.HSIRange}, {&s.mapRange, pr.MapRange}, {&s.trfcRange, pr.TrfcRange}, {&s.terrRange, pr.TerrRange}} {
		if r.from > 0 {
			*r.to = r.from
		}
	}
}

// profileKey is where a panel's 'Default' crew profile is kept in the
// instance's store.
func profileKey(key string) string { return "gi275/" + key + "/profile/Default" }

// loadProfile starts the unit with its saved profile, if it has one.
func (p *Panel) loadProfile(store bus.Store, key string) {
	p.store, p.key = store, key
	if store == nil {
		return
	}
	v, ok := store.Get(profileKey(key))
	if !ok {
		return
	}
	pr := profileOf(defaultSettings) // fields a saved profile lacks keep the defaults
	if err := json.Unmarshal([]byte(v), &pr); err != nil {
		slog.Warn("gi275: crew profile", "panel", key, "error", err)
		return
	}
	pr.apply(&p.set)
	p.saved = v
}

// saveLocked saves the profile if a kept setting changed. p.mu is held.
func (p *Panel) saveLocked() {
	if p.store == nil {
		return
	}
	b, err := json.Marshal(profileOf(p.set))
	if err != nil || string(b) == p.saved {
		return
	}
	p.saved = string(b)
	p.store.Set(profileKey(p.key), p.saved)
}
