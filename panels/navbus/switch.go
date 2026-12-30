package navbus

import (
	"log/slog"
	"maps"
	"os"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/simnav"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels"
)

// The switches of the data (panels.DataOff, set in the cockpit profile).
// Every panel of an instance reads its data from the instance's Env, so the
// Env is where a kind of data, or one source of it, goes off. The panels run
// on: they find less in the database, no airspace, or no terrain.

// Off returns what is off.
func (e *Env) Off() panels.DataOff {
	e.offMu.Lock()
	defer e.offMu.Unlock()
	return e.off
}

// On reports whether a source of a kind of data is used.
func (e *Env) On(kind, source string) bool { return e.Off().On(kind, source) }

// Epoch changes each time the switches do.
func (e *Env) Epoch() uint64 { return e.epoch.Load() }

// setOff takes the switches. What asks On follows at once.
func (e *Env) setOff(off panels.DataOff) {
	e.offMu.Lock()
	e.off = maps.Clone(off)
	e.offMu.Unlock()
}

// changed makes the procedures and the simulator's lists be fetched again.
func (e *Env) changed() {
	e.epoch.Add(1)
	e.refreshMu.Lock()
	defer e.refreshMu.Unlock()
	if e.wake != nil {
		select {
		case e.wake <- struct{}{}:
		default:
		}
	}
}

// Fault returns why a source of data (panels.DataSource) can't be read, ""
// when nothing is wrong.
func (e *Env) Fault(id string) string {
	e.offMu.Lock()
	defer e.offMu.Unlock()
	return e.faults[id]
}

// fault notes, and logs, that sources can't be read. The panels run without
// them.
func (e *Env) fault(log *slog.Logger, what string, err error, ids ...string) {
	log.Error("navbus: "+what, "error", err)
	e.offMu.Lock()
	defer e.offMu.Unlock()
	if e.faults == nil {
		e.faults = map[string]string{}
	}
	for _, id := range ids {
		e.faults[id] = err.Error()
	}
}

// clear forgets the faults of sources about to be read again.
func (e *Env) clear(ids ...string) {
	e.offMu.Lock()
	defer e.offMu.Unlock()
	for _, id := range ids {
		delete(e.faults, id)
	}
}

// Apply takes new switches while the panels run. What goes off is gone when
// Apply has started; what comes on is read again, which can take seconds, so
// call it in a goroutine.
func (e *Env) Apply(off panels.DataOff, log *slog.Logger) {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	was := e.Off()
	if maps.Equal(was, off) {
		return
	}
	e.setOff(off)
	e.DB.SetAllow(allowed(off))
	// a waypoint of one source hid the same one of the others, so the
	// simulator's lists are added again even when a source only went off
	e.changed()
	if e.loaded { // an Env made by hand has no files to read again
		// the navaids are put together again on any change: one of the
		// simulator or X-Plane took the place of the same one of the files,
		// and has its name from there
		nav := []string{panels.SourceSimulator, panels.SourceXPlane, panels.SourceOurAirports, panels.SourceBuiltin}
		reload := turnedOn(off, was, panels.DataNavaids, nav...) || turnedOn(was, off, panels.DataNavaids, nav...)
		for _, k := range []string{panels.DataAirports, panels.DataFixes} {
			if turnedOn(was, off, k, panels.SourceOurAirports, panels.SourceXPlane, panels.SourceBuiltin) {
				reload = true
			}
		}
		// a VFR waypoint took the place of the same fix of another source
		if vfr := panels.SourceFile; was.On(panels.DataVFR, vfr) != off.On(panels.DataVFR, vfr) {
			reload = true
		}
		if reload {
			e.DB.Replace(e.loadDB(log))
		}
		e.loadCIFP(log)
		e.loadAirspace(log)
	}
	e.changed()
	log.Info("navbus: data switched", "off", len(off))
}

// SetDataDir reads the waypoints again, from dir, while the panels run: its
// files are new, or have changed. The panels and their flight plans stay.
func (e *Env) SetDataDir(dir string, log *slog.Logger) {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	e.opts.DataDir = dir
	e.DB.Replace(e.loadDB(log))
	e.changed()
}

// SetVFRFile reads the VFR waypoints again, from path ("" for none), while
// the panels run: the file is new, has changed or is gone.
func (e *Env) SetVFRFile(path string, log *slog.Logger) {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	e.opts.VFRFile = path
	e.DB.Replace(e.loadDB(log))
	e.changed()
}

// turnedOn reports whether one of the sources of a kind of data is on now
// and was not.
func turnedOn(was, now panels.DataOff, kind string, sources ...string) bool {
	for _, s := range sources {
		if now.On(kind, s) && !was.On(kind, s) {
			return true
		}
	}
	return false
}

// allowed is what the waypoint database takes (navdb.DB.SetAllow).
func allowed(off panels.DataOff) func(navdb.Kind, navdb.Source) bool {
	off = maps.Clone(off)
	return func(k navdb.Kind, s navdb.Source) bool {
		if s == navdb.SourceVFR { // they are intersections, with a switch of their own
			return off.On(panels.DataVFR, panels.SourceFile)
		}
		kind := ""
		switch k {
		case navdb.Airport:
			kind = panels.DataAirports
		case navdb.VOR, navdb.NDB:
			kind = panels.DataNavaids
		case navdb.Intersection:
			kind = panels.DataFixes
		default:
			return true
		}
		switch s {
		case navdb.SourceOpenData:
			return off.On(kind, panels.SourceOurAirports)
		case navdb.SourceXPlaneFix:
			return off.On(kind, panels.SourceXPlane)
		case navdb.SourceSimulator:
			return off.On(kind, panels.SourceSimulator)
		case navdb.SourceDemo:
			return off.On(kind, panels.SourceBuiltin)
		}
		return !off[kind] // made here, or an airport of a procedure file
	}
}

// loadDB reads the waypoints of the files that are on. With no data folder
// that is the built-in demo set (Sydney area).
func (e *Env) loadDB(log *slog.Logger) *navdb.DB {
	o, off := e.opts, e.Off()
	open := panels.SourceOurAirports
	aptID, navID := panels.DataSource(panels.DataAirports, open), panels.DataSource(panels.DataNavaids, open)
	fixID := panels.DataSource(panels.DataFixes, panels.SourceXPlane)
	xpNavID := panels.DataSource(panels.DataNavaids, panels.SourceXPlane)
	vfrID := panels.DataSource(panels.DataVFR, panels.SourceFile)
	e.clear(aptID, navID, fixID, xpNavID, vfrID)
	var db *navdb.DB
	switch {
	case o.DataDir == "":
		db = navdb.Demo()
	case !off.On(panels.DataAirports, open) && !off.On(panels.DataNavaids, open) && !off.On(panels.DataFixes, panels.SourceXPlane):
		db = navdb.New()
	default:
		start := time.Now()
		var err error
		if db, err = navdb.LoadDir(o.DataDir); err != nil {
			e.fault(log, "navigation data", err, aptID, navID)
			db = navdb.New()
		} else {
			log.Info("fshub: navigation data loaded", "waypoints", db.Len(), "took", time.Since(start).Round(time.Millisecond))
		}
	}
	db.SetAllow(allowed(off))
	if o.FixFile != "" && !hasFile(o.DataDir, "earth_fix.dat") && off.On(panels.DataFixes, panels.SourceXPlane) {
		start, n := time.Now(), db.Len()
		if err := navdb.LoadXPlaneFixFile(db, o.FixFile); err != nil {
			// navigators still work, with airports, navaids and demo fixes
			e.fault(log, "X-Plane fixes", err, fixID)
		} else {
			log.Info("fshub: X-Plane fixes loaded", "file", o.FixFile, "fixes", db.Len()-n,
				"took", time.Since(start).Round(time.Millisecond))
		}
	}
	if o.NavFile != "" && off.On(panels.DataNavaids, panels.SourceXPlane) {
		start := time.Now()
		if n, err := navdb.LoadXPlaneNavFile(db, o.NavFile); err != nil {
			e.fault(log, "X-Plane navaids", err, xpNavID)
		} else {
			log.Info("fshub: X-Plane navaids loaded", "file", o.NavFile, "navaids", n, "took", time.Since(start).Round(time.Millisecond))
		}
	}
	if o.VFRFile != "" && off.On(panels.DataVFR, panels.SourceFile) {
		if n, skipped, err := navdb.LoadVFRFile(db, o.VFRFile); err != nil {
			e.fault(log, "VFR waypoints", err, vfrID)
		} else {
			log.Info("fshub: VFR waypoints loaded", "file", o.VFRFile, "waypoints", n, "skipped", skipped)
		}
	}
	return db
}

// XPlaneProcsOK reports whether X-Plane's procedure files can be used. They
// name their fixes and navaids without a position, so with either off the
// procedures would come out with legs missing.
func (e *Env) XPlaneProcsOK() bool {
	off := e.Off()
	return off.On(panels.DataFixes, panels.SourceXPlane) && !off[panels.DataNavaids]
}

// setProcFiles sets up the procedures of files, for when the simulator has
// none: the CIFP file, then X-Plane's folder for the airports it lacks.
func (e *Env) setProcFiles(log *slog.Logger) {
	if e.opts.XPlaneCIFP != "" {
		e.CIFP = navdb.NewFetchProcDB(navdb.XPlaneCIFPFetcher(e.opts.XPlaneCIFP, e.DB), 3*time.Second, nil)
		e.CIFP.SetSwitch(func() bool { return e.On(panels.DataProcedures, panels.SourceXPlane) && e.XPlaneProcsOK() }, e.Epoch)
		log.Info("fshub: X-Plane procedures", "dir", e.opts.XPlaneCIFP)
	}
	if e.opts.CIFP != "" {
		f := navdb.NewFetchProcDB(e.cifpAirport, 3*time.Second, e.CIFP)
		f.SetSwitch(func() bool { return e.On(panels.DataProcedures, panels.SourceCIFP) }, e.Epoch)
		e.CIFP = f
		e.loadCIFP(log)
	}
}

// cifpAirport takes an airport from the CIFP file (navdb.ProcFetcher).
func (e *Env) cifpAirport(ident string) (func() *navdb.AirportProcs, error) {
	e.offMu.Lock()
	defer e.offMu.Unlock()
	ap := e.cifpFile.Airport(ident)
	return func() *navdb.AirportProcs { return ap }, nil
}

// loadCIFP reads the CIFP file, the first time it is on.
func (e *Env) loadCIFP(log *slog.Logger) {
	if e.opts.CIFP == "" || e.CIFPAirports() > 0 || !e.On(panels.DataProcedures, panels.SourceCIFP) {
		return
	}
	id := panels.DataSource(panels.DataProcedures, panels.SourceCIFP)
	e.clear(id)
	f, err := os.Open(e.opts.CIFP)
	if err == nil {
		defer f.Close()
		var db *navdb.ProcDB
		if db, err = navdb.LoadCIFP(f, e.DB); err == nil {
			e.offMu.Lock()
			e.cifpFile = db
			e.offMu.Unlock()
			return
		}
	}
	e.fault(log, "CIFP procedures", err, id)
}

// CIFPAirports is how many airports the CIFP file has procedures for, 0
// with no file.
func (e *Env) CIFPAirports() int {
	e.offMu.Lock()
	defer e.offMu.Unlock()
	return e.cifpFile.Len()
}

// ProcDB returns the procedures for a panel: the simulator's over the bus,
// then those of the files. With the simulator's procedures off but its
// airports on, it still completes the airports.
func (e *Env) ProcDB(port bus.Port) *navdb.ProcDB {
	fetch := simnav.Fetcher(ProcSource{port}, e.DB, 5*time.Second)
	procs := func() bool { return e.On(panels.DataProcedures, panels.SourceSimulator) }
	p := navdb.NewFetchProcDB(func(ident string) (func() *navdb.AirportProcs, error) {
		build, err := fetch(ident)
		if build == nil || procs() {
			return build, err
		}
		return func() *navdb.AirportProcs {
			ap := build()
			return navdb.NewAirportProcs(ap.Airport, ap.MagVar, ap.Runways)
		}, err
	}, 3*time.Second, e.CIFP)
	p.SetSwitch(func() bool { return procs() || e.On(panels.DataAirports, panels.SourceSimulator) }, e.Epoch)
	return p
}

// loadAirspace reads the airspace file that is on, and forgets the ones that
// are off. The file given at the start comes before X-Plane's.
func (e *Env) loadAirspace(log *slog.Logger) {
	have := false
	for _, f := range []struct{ source, path string }{{panels.SourceFile, e.opts.Airspace}, {panels.SourceXPlane, e.opts.XPlaneAirspace}} {
		if f.path == "" {
			continue
		}
		id := panels.DataSource(panels.DataAirspace, f.source)
		if have || !e.On(panels.DataAirspace, f.source) {
			e.setAirspace(id, nil)
			continue
		}
		if have = e.AirspaceOf(id) != nil; have {
			continue
		}
		e.clear(id)
		start := time.Now()
		as, err := airspace.LoadFile(f.path)
		if err != nil {
			// navigators still work, without airspace
			e.fault(log, "airspace", err, id)
			continue
		}
		have = true
		e.setAirspace(id, as)
		log.Info("fshub: airspace loaded", "file", f.path, "airspaces", as.Len(), "took", time.Since(start).Round(time.Millisecond))
	}
}

func (e *Env) setAirspace(id string, s *airspace.Set) {
	e.airMu.Lock()
	defer e.airMu.Unlock()
	if e.fileAir == nil {
		e.fileAir = map[string]*airspace.Set{}
	}
	e.fileAir[id] = s
}

// AirspaceOf returns the airspace this host read from a source
// (panels.DataSource), or nil.
func (e *Env) AirspaceOf(id string) *airspace.Set {
	e.airMu.Lock()
	defer e.airMu.Unlock()
	return e.fileAir[id]
}

// TerrainNow returns the terrain to draw and alert on, or nil when there is
// none or it is off. Ask again for each frame: the pilot can switch it.
func (e *Env) TerrainNow() *terrain.DB {
	if e.Terrain == nil || !e.On(panels.DataTerrain, TerrainSource(e.Terrain)) {
		return nil
	}
	return e.Terrain
}

// TerrainSource is the name of the source terrain comes from: SourceFile for
// a folder, else the terrain.Source it is downloaded from.
func TerrainSource(t *terrain.DB) string {
	if id := t.SourceID(); id != "" {
		return id
	}
	return panels.SourceFile
}
