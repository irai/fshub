package main

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/unit"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/xplane"
)

// Source provides aircraft state and receives radio commands.
type Source interface {
	Name() string
	State() (nav.State, bool)
	// Radio is called for left-knob turns and flip-flop presses so the
	// simulator's radios follow the unit. com selects COM vs NAV.
	Radio(com bool, k unit.Knob, n int, flip bool)
	// Steer nudges the demo aircraft heading (ignored for real sims).
	Steer(deg float64)
}

func newSource(name string, u *unit.Unit, db *navdb.DB) (Source, error) {
	switch name {
	case "demo":
		return newDemo(u, db), nil
	case "msfs":
		h, err := msfs.NewFS2020()
		if err != nil {
			return nil, fmt.Errorf("MSFS not running: %w", err)
		}
		return newSim(h, u, db), nil
	case "xplane":
		h, err := xplane.NewXplane12Handler()
		if err != nil {
			return nil, fmt.Errorf("X-Plane not running: %w", err)
		}
		return newSim(h, u, db), nil
	case "auto":
		if h, err := msfs.NewFS2020(); err == nil {
			return newSim(h, u, db), nil
		}
		if h, err := xplane.NewXplane12Handler(); err == nil {
			return newSim(h, u, db), nil
		}
		slog.Info("gns: no simulator found, using demo flight")
		return newDemo(u, db), nil
	}
	return nil, errors.New("unknown -sim " + name)
}

// magVarAt returns local magnetic variation from the nearest navaid that has
// it in the database (open data), or 0.
func magVarAt(db *navdb.DB, p geo.LatLon) float64 {
	for _, n := range db.Nearest(p, navdb.VOR, 5, 300, nil) {
		if n.W.HasMagVar() {
			return n.W.MagVar
		}
	}
	for _, n := range db.Nearest(p, navdb.Airport, 5, 300, nil) {
		if n.W.HasMagVar() {
			return n.W.MagVar
		}
	}
	return 0
}

// ---- live simulator via fshub ----

type simSource struct {
	h  fs.FlightSimulatorInterface
	u  *unit.Unit
	db *navdb.DB

	mu      sync.Mutex
	prev    geo.LatLon
	prevT   time.Time
	gs, trk float64
	magVar  float64
	mvAt    time.Time
}

func newSim(h fs.FlightSimulatorInterface, u *unit.Unit, db *navdb.DB) *simSource {
	s := &simSource{h: h, u: u, db: db}
	go func() {
		if err := h.ListenAndServe(); err != nil {
			slog.Error("gns: simulator connection ended", "error", err)
		}
	}()
	return s
}

func (s *simSource) Name() string { return s.h.Name() }

func (s *simSource) State() (nav.State, bool) {
	ci := s.h.GetCoreInstruments()
	p := geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}
	if p.Lat == 0 && p.Lon == 0 {
		return nav.State{}, true // no fix yet
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	// ground speed and true track from successive positions
	if !s.prevT.IsZero() {
		dt := now.Sub(s.prevT).Hours()
		if dt > 0 {
			d := geo.Distance(s.prev, p)
			gs := d / dt
			if gs < 1000 {
				s.gs = 0.7*s.gs + 0.3*gs
			}
			if d > 0.002 {
				s.trk = geo.Bearing(s.prev, p)
			}
		}
	}
	s.prev, s.prevT = p, now

	if ci.MagneticVariation != 0 {
		s.magVar = ci.MagneticVariation
	} else if now.Sub(s.mvAt) > 30*time.Second {
		s.magVar = magVarAt(s.db, p)
		s.mvAt = now
	}

	// external OBS: the panel CDI/HSI course knob sets the OBS course
	if n := s.h.GetNavigation(); n.ObsCourseMag != 0 {
		s.u.SetExternalOBS(n.ObsCourseMag)
	}

	// radios: the simulator is the source of truth
	r := s.h.GetRadio()
	s.u.SetRadios(parseKHz(r.Com1ActiveFreq), parseKHz(r.Com1StandbyFreq), parseKHz(r.Nav1ActiveFreq), parseKHz(r.Nav1StandbyFreq))

	return nav.State{Valid: true, Pos: p, GSKt: s.gs, TrackTrue: s.trk, MagVar: s.magVar,
		AltFt: ci.IndicatedAltitute, Time: now.UTC()}, true
}

func parseKHz(s string) int {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return int(math.Round(v * 1000))
}

// Radio forwards a radio action to COM1/NAV1. The fshub increment actions
// move one step per call, so a multi-click turn sends one event per click.
func (s *simSource) Radio(com bool, k unit.Knob, n int, flip bool) {
	if flip {
		v := fs.NavRadioStandbySwap
		if com {
			v = fs.ComRadioStandbySwap
		}
		if err := s.h.FSSet(v, 1, 1); err != nil {
			slog.Error("gns: radio swap", "error", err)
		}
		return
	}
	v := map[[2]bool]fs.Variable{
		{true, true}:   fs.ComRadioFreqWhole,
		{true, false}:  fs.ComRadioFreqFract,
		{false, true}:  fs.NavRadioFreqWhole,
		{false, false}: fs.NavRadioFreqFract,
	}[[2]bool{com, k == unit.LeftOuter}]
	step := float32(1)
	if n < 0 {
		step, n = -1, -n
	}
	for i := 0; i < n; i++ {
		if err := s.h.FSInc(v, 1, step); err != nil {
			slog.Error("gns: radio tune", "error", err)
			return
		}
	}
}

func (s *simSource) Steer(float64) {}

// ---- demo flight ----

// demoSource flies a simple aircraft that couples to GPS steering when a
// destination is active (like an autopilot in NAV mode) and otherwise holds
// heading. It starts at the nearest airport to Sydney (or the first airport
// in the data).
type demoSource struct {
	u      *unit.Unit
	mu     sync.Mutex
	pos    geo.LatLon
	trk    float64
	gs     float64
	magVar float64
	last   time.Time
}

func newDemo(u *unit.Unit, db *navdb.DB) *demoSource {
	start := geo.LatLon{Lat: -33.9244, Lon: 150.9883}
	if n := db.Nearest(start, navdb.Airport, 1, 20000, nil); len(n) > 0 {
		start = n[0].W.Pos
	}
	return &demoSource{u: u, pos: start, trk: 110, gs: 120, magVar: magVarAt(db, start)}
}

func (d *demoSource) Name() string { return "demo flight" }

func (d *demoSource) State() (nav.State, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if !d.last.IsZero() {
		dt := now.Sub(d.last).Seconds()
		sol := d.u.Solution()
		if sol.Active && sol.ToFrom == "TO" {
			corr := math.Max(-30, math.Min(30, -sol.SteerXTKNM*30))
			want := geo.Norm360(sol.SteerMag + d.magVar + corr)
			delta := geo.Norm180(want - d.trk)
			max := 3 * dt // standard rate
			d.trk = geo.Norm360(d.trk + math.Max(-max, math.Min(max, delta)))
		}
		d.pos = geo.Destination(d.pos, d.trk, d.gs*dt/3600)
	}
	d.last = now
	return nav.State{Valid: true, Pos: d.pos, GSKt: d.gs, TrackTrue: d.trk, MagVar: d.magVar, AltFt: 3500, Time: now.UTC()}, true
}

func (d *demoSource) Radio(bool, unit.Knob, int, bool) {}

func (d *demoSource) Steer(deg float64) {
	d.mu.Lock()
	d.trk = geo.Norm360(d.trk + deg)
	d.mu.Unlock()
}
