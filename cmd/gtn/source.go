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
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/simnav"
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/msfs/bridge"
	"github.com/irai/fshub/xplane"
)

// Source provides aircraft state and takes the navigator's output. It is
// the GNS command's source (cmd/gns/source.go) without radios: the GTN 625
// is a GPS-only navigator.
type Source interface {
	Name() string
	State() (nav.State, bool)
	// Steer nudges the demo aircraft heading (ignored for real sims).
	Steer(deg float64)
	// Couple sends the unit's output to the simulator after each update.
	Couple()
	// Release hands overridden simulator state back (on exit).
	Release()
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
		slog.Info("gtn: no simulator found, using demo flight")
		return newDemo(u, db), nil
	}
	return nil, errors.New("unknown -sim " + name)
}

// magVarAt returns local magnetic variation from the nearest navaid that has
// it in the database (open data), or 0.
func magVarAt(db *navdb.DB, p geo.LatLon) float64 {
	for _, k := range []navdb.Kind{navdb.VOR, navdb.Airport} {
		for _, n := range db.Nearest(p, k, 5, 300, nil) {
			if n.W.HasMagVar() {
				return n.W.MagVar
			}
		}
	}
	return 0
}

// xpdrModes maps fshub transponder states to the XPDR window's mode.
var xpdrModes = map[string]string{
	fs.TransponderStateOff: "OFF", fs.TransponderStateStby: "STBY", fs.TransponderStateTst: "TEST",
	fs.TransponderStateOn: "ON", fs.TransponderStateAlt: "ALT",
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

	coupler    *link.Coupler
	lastErr    time.Time
	lastStatus string

	procs      *navdb.ProcDB // on-demand simulator procedures, or nil
	prefetchAt time.Time
}

// simProcs: take airport procedures from the simulator's navigation
// database when connected to MSFS (set from the -simprocs flag).
var simProcs = true

func newSim(h fs.FlightSimulatorInterface, u *unit.Unit, db *navdb.DB) *simSource {
	s := &simSource{h: h, u: u, db: db, coupler: link.New(h)}
	// the XPDR page sets the simulator's transponder; the window then shows
	// what the simulator reports
	u.SetXPDRControl(unit.XPDRControl{
		Code: func(code string) {
			if v, err := strconv.Atoi(code); err == nil {
				if err := h.FSSet(fs.Transponder, 1, float32(v)); err != nil {
					slog.Error("gtn: transponder code", "error", err)
				}
			}
		},
		Mode: func(mode string) {
			st := map[string]string{"STBY": fs.TransponderStateStby, "ON": fs.TransponderStateOn, "ALT": fs.TransponderStateAlt}[mode]
			if err := h.FSSetString(fs.TransponderState, 1, st); err != nil {
				slog.Error("gtn: transponder mode", "error", err)
			}
		},
		Ident: func() {
			if err := h.FSSet(fs.TransponderIdent, 1, 1); err != nil {
				slog.Error("gtn: transponder ident", "error", err)
			}
		},
	})
	if f, ok := h.(*msfs.FS2020); ok && simProcs {
		// procedures from the simulator's own (AIRAC) database, fetched per
		// airport; a CIFP file, if loaded, covers airports the sim lacks
		s.procs = navdb.NewFetchProcDB(simnav.Fetcher(f, db, 5*time.Second), 3*time.Second, u.Procs)
		u.Procs = s.procs
		slog.Info("gtn: airport procedures from the simulator's navigation database")
	}
	if f, ok := h.(*msfs.FS2020); ok {
		s.efbSync(f)
	}
	go func() {
		if err := h.ListenAndServe(); err != nil {
			slog.Error("gtn: simulator connection ended", "error", err)
		}
	}()
	return s
}

// efbSync connects the unit's flight plan to the MSFS 2024 EFB through the
// fshub-bridge package (msfs/bridge/wasm), as cmd/gns does. Handlers run on
// the SimConnect dispatch goroutine, so the work goes to goroutines.
func (s *simSource) efbSync(f *msfs.FS2020) {
	f.SetEFBRouteHandlers(msfs.EFBRouteHandlers{
		Hello: func(bridge.Hello) { s.u.SetEFBConnected(true) },
		Route: func(src bridge.RouteSource, r bridge.Route) {
			if s.procs != nil {
				s.procs.Prefetch(r.DepartureAirport.Ident)
				s.procs.Prefetch(r.DestinationAirport.Ident)
			}
			go s.u.OfferEFBRoute(r, src == bridge.SourceEFBQuery)
		},
		Request: func(id int64) {
			go s.u.EFBRouteRequest(func(r bridge.Route) {
				if err := f.RespondEFBRouteRequest(id, r); err != nil {
					slog.Error("gtn: sending the flight plan to the EFB", "error", err)
				}
			})
		},
		Result: func(res bridge.Result) {
			if res.Ref == bridge.MsgRouteResponse && res.Status == bridge.StatusOK {
				s.u.AddMessage("Flight plan sent to EFB")
			} else if res.Ref == bridge.MsgRouteResponse {
				s.u.AddMessage("EFB did not take flight plan")
			}
		},
	})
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
		if dt := now.Sub(s.prevT).Hours(); dt > 0 {
			d := geo.Distance(s.prev, p)
			if gs := d / dt; gs < 1000 {
				s.gs = 0.7*s.gs + 0.3*gs
			}
			if d > 0.002 {
				s.trk = geo.Bearing(s.prev, p)
			}
		}
	}
	s.prev, s.prevT = p, now

	// fetch the nearest airports' procedures ahead of the PROC page
	if s.procs != nil && now.Sub(s.prefetchAt) > 30*time.Second {
		s.prefetchAt = now
		for _, n := range s.db.Nearest(p, navdb.Airport, 3, 30, nil) {
			s.procs.Prefetch(n.W.Ident)
		}
		if d := s.u.Solution().ToWaypoint; d != nil && d.Kind == navdb.Airport {
			s.procs.Prefetch(d.Ident)
		}
	}

	if ci.MagneticVariation != 0 {
		s.magVar = ci.MagneticVariation
	} else if now.Sub(s.mvAt) > 30*time.Second {
		s.magVar = magVarAt(s.db, p)
		s.mvAt = now
	}

	r := s.h.GetRadio()
	s.u.SetXPDR(r.Transponder, xpdrModes[r.TransponderState])

	return nav.State{Valid: true, Pos: p, GSKt: s.gs, TrackTrue: s.trk, MagVar: s.magVar,
		AltFt: ci.IndicatedAltitute, Time: now.UTC()}, true
}

// Couple runs the simulator output for the latest unit state.
func (s *simSource) Couple() {
	in := s.u.LinkInput(s.h.GetCoreInstruments().HeadingIndicator)
	err := s.coupler.Update(in)
	if st := s.coupler.Status(); st != s.lastStatus {
		s.lastStatus = st
		s.u.SetLinkStatus(st)
		if st != "" {
			slog.Info("gtn: simulator output", "auto", st)
		}
	}
	if err != nil && time.Since(s.lastErr) > 10*time.Second {
		s.lastErr = time.Now()
		slog.Error("gtn: simulator output", "mode", in.Mode, "error", err)
	}
}

func (s *simSource) Release() {
	if err := s.coupler.Release(); err != nil {
		slog.Error("gtn: releasing simulator GPS", "error", err)
	}
}

func (s *simSource) Steer(float64) {}

// ---- demo flight ----

// demoSource flies a simple aircraft that follows GPS steering when a
// destination is active and otherwise holds heading, starting at the
// nearest airport to Sydney (Bankstown in the demo data, as on the trainer).
type demoSource struct {
	u      *unit.Unit
	mu     sync.Mutex
	pos    geo.LatLon
	hdg    float64 // true heading
	trk    float64 // true track (heading + wind drift)
	tas    float64
	gs     float64
	magVar float64
	last   time.Time

	ap      *demoAP
	coupler *link.Coupler
}

// demo wind: 10 kt from 300° true, so drift correction shows
const demoWindFrom, demoWindKt = 300.0, 10.0

// demoAP is the demo aircraft's autopilot as seen by the coupler.
type demoAP struct {
	mu  sync.Mutex
	bug float64 // magnetic
	set bool
}

func (a *demoAP) FSSet(v fs.Variable, index uint32, value float32) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if v == fs.InstrumentHeadingBug {
		a.bug, a.set = float64(value), true
	}
	return nil
}

func newDemo(u *unit.Unit, db *navdb.DB) *demoSource {
	start := geo.LatLon{Lat: -33.9244, Lon: 150.9883}
	if n := db.Nearest(start, navdb.Airport, 1, 20000, nil); len(n) > 0 {
		start = n[0].W.Pos
	}
	u.SetXPDR("1200", "STBY")
	ap := &demoAP{}
	return &demoSource{u: u, pos: start, hdg: 110, trk: 110, tas: 120, gs: 120, magVar: magVarAt(db, start), ap: ap, coupler: link.New(ap)}
}

func (d *demoSource) Couple() {
	d.mu.Lock()
	hdgMag := geo.Norm360(d.hdg - d.magVar)
	d.mu.Unlock()
	d.coupler.Update(d.u.LinkInput(hdgMag))
	d.u.SetLinkStatus(d.coupler.Status())
}

func (d *demoSource) Release()     {}
func (d *demoSource) Name() string { return "demo flight" }

func (d *demoSource) State() (nav.State, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if !d.last.IsZero() {
		dt := now.Sub(d.last).Seconds()
		sol := d.u.Solution()
		in := d.u.LinkInput(0)
		want, steer := d.hdg, false
		d.ap.mu.Lock()
		bug, bugSet := d.ap.bug, d.ap.set
		d.ap.mu.Unlock()
		switch {
		case (in.Mode == link.GPSS || in.Mode == link.Auto) && bugSet:
			want, steer = geo.Norm360(bug+d.magVar), true
		case in.Mode != link.GPSS && in.Mode != link.Auto && sol.Active && sol.ToFrom == "TO":
			corr := math.Max(-30, math.Min(30, -sol.SteerXTKNM*30))
			want, steer = geo.Norm360(sol.SteerMag+d.magVar+corr+geo.Norm180(d.hdg-d.trk)), true
		}
		if steer {
			delta := geo.Norm180(want - d.hdg)
			max := 3 * dt // standard rate
			d.hdg = geo.Norm360(d.hdg + math.Max(-max, math.Min(max, delta)))
		}
		ax, ay := d.tas*math.Sin(d.hdg*math.Pi/180), d.tas*math.Cos(d.hdg*math.Pi/180)
		wto := (demoWindFrom + 180) * math.Pi / 180
		gx, gy := ax+demoWindKt*math.Sin(wto), ay+demoWindKt*math.Cos(wto)
		d.trk = geo.Norm360(math.Atan2(gx, gy) * 180 / math.Pi)
		d.gs = math.Hypot(gx, gy)
		d.pos = geo.Destination(d.pos, d.trk, d.gs*dt/3600)
	}
	d.last = now
	return nav.State{Valid: true, Pos: d.pos, GSKt: d.gs, TrackTrue: d.trk, MagVar: d.magVar, AltFt: 3500, Time: now.UTC()}, true
}

func (d *demoSource) Steer(deg float64) {
	d.mu.Lock()
	d.hdg = geo.Norm360(d.hdg + deg)
	d.mu.Unlock()
}
