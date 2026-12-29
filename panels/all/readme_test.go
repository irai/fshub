package all

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/flightctl"
	"github.com/irai/fshub/panels/garmin/g1000"
	"github.com/irai/fshub/panels/garmin/gtn635"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// TestReadmeScreenshots makes the pictures in readme.md: a G1000 PFD and
// MFD and a GTN 635, in their bezels, flying one flight plan in the demo
// aircraft, and the Demo Aircraft window with a turn flown by hand. It runs only when README_SCREENSHOTS names a folder (docs/images
// in the repository, as an absolute path). The navigation data is
// navdb.Demo and the terrain is made up, so the pictures hold no licensed
// data.
func TestReadmeScreenshots(t *testing.T) {
	dir := os.Getenv("README_SCREENSHOTS")
	if dir == "" {
		t.Skip("README_SCREENSHOTS is not set")
	}
	synctest.Test(t, func(t *testing.T) { testReadmeScreenshots(t, dir) })
}

func testReadmeScreenshots(t *testing.T, dir string) {
	env := &navbus.Env{DB: navdb.Demo(), Terrain: madeUpTerrain(t)}
	// the demo aircraft as the app flies it, with magnetic variation
	plane := demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9244, Lon: 150.9883}, HeadingMag: 180, IASKt: 120, AltFt: 3500,
		MagVar: func(p geo.LatLon) float64 { return navbus.MagVarAt(env.DB, p) }})
	in, err := bus.New(bus.Config{InstanceID: 1, Transport: bus.NewMemNet().Endpoint("0"), Timing: bus.FastTiming(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sim:    sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface { return plane }}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go in.Run(ctx)

	gtn := gtn635.New(env, "gtn")
	fp := &nav.FlightPlan{}
	for _, id := range []string{"YSBK", "TWRN", "YWOL"} {
		w := env.DB.Find(id, geo.LatLon{Lat: -34, Lon: 150.9})
		if len(w) == 0 {
			t.Fatalf("demo data has no %s", id)
		}
		fp.Waypoints = append(fp.Waypoints, w[0])
	}
	pfd := g1000.New(env, "pfd", g1000.PFD)
	mfd := g1000.New(env, "mfd", g1000.MFD)
	in.AddPanel("gtn", gtn)
	in.AddPanel("pfd", pfd)
	in.AddPanel("mfd", mfd)
	flt := flightctl.NewWithEnv(env)
	in.AddPanel("flt", flt)
	waitFor(t, "the demo aircraft reaches the units", 10*time.Second, func() bool {
		return gtn.U.Solution().GSKt > 50 && pfd.U.Solution().GSKt > 50 && mfd.U.Solution().GSKt > 50
	})

	// past the GTN's power-up pages (PG 1.4)
	gtn.U.Touch(540, 211) // Continue
	gtn.U.Touch(540, 211)
	if gtn.U.Page() != "Home" {
		t.Fatalf("after the power-up pages the GTN shows %q", gtn.U.Page())
	}

	// the plan entered on the GTN is on the G1000 too (crossfill on GPS 1)
	gtn.U.Do(func(e *nav.Engine) { e.ActivatePlan(fp) })
	waitFor(t, "the G1000 has the plan", 10*time.Second, func() bool {
		return pfd.U.Solution().Active && mfd.U.Solution().Active
	})

	// the autopilot flies the plan
	pfd.Key("AP_AP", false)
	pfd.Key("AP_NAV", false)
	pressSoftkey(t, pfd.U, "PFD")
	pressSoftkey(t, pfd.U, "SYN VIS")
	pressSoftkey(t, pfd.U, "SYN TERR")
	for _, k := range []string{"PATHWAY", "HRZN HDG", "APTSIGNS"} {
		pressSoftkey(t, pfd.U, k)
	}
	pressSoftkey(t, pfd.U, "BACK")
	pressSoftkey(t, pfd.U, "BACK")
	for _, k := range []string{"XPDR", "ALT", "BACK"} {
		pressSoftkey(t, pfd.U, k)
	}
	for _, k := range []string{"MAP", "TOPO", "BACK"} {
		pressSoftkey(t, mfd.U, k)
	}
	time.Sleep(3 * time.Minute)
	pfd.Key("HDG_PUSH", false) // the heading bug to the heading flown
	time.Sleep(3 * time.Second)

	saveImage := func(name string, img image.Image) {
		t.Helper()
		out, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(out, img); err != nil {
			t.Fatal(err)
		}
	}
	save := func(name, typ string, p bus.Panel, scale int) {
		t.Helper()
		f, ok := face.For(typ)
		if !ok {
			t.Fatalf("%s has no face", typ)
		}
		saveImage(name, face.New(p, f).DrawScaled(scale))
	}
	save("g1000-pfd.png", g1000.TypePFD, pfd, 1)
	save("g1000-mfd.png", g1000.TypeMFD, mfd, 1)
	gtn.U.Touch(119, 78) // the Map tile
	if gtn.U.Page() != "Map" {
		t.Fatalf("the Map tile opened %q", gtn.U.Page())
	}
	time.Sleep(time.Second)
	save("gtn635-map.png", gtn635.Type, gtn, 2)
	gtn.Key("HOME", false)
	gtn.U.Touch(220, 190) // the Flight Plan tile
	time.Sleep(time.Second)
	save("gtn635-fpl.png", gtn635.Type, gtn, 2)

	// the autopilot off, a climbing turn by hand towards the hills
	flt.Disengage()
	waitFor(t, "the autopilot off", 5*time.Second, func() bool { return !flt.APEngaged() })
	flt.Roll(3)
	flt.Pitch(3)
	waitFor(t, "the turn to the west", 3*time.Minute, func() bool {
		return math.Abs(geo.Norm180(plane.GetCoreInstruments().HeadingIndicator-265)) < 5
	})
	saveImage("demo-aircraft.png", flt.DrawScaled(2))
}

// madeUpTerrain is four tiles of invented hills around Sydney.
func madeUpTerrain(t *testing.T) *terrain.DB {
	t.Helper()
	const n = 601
	dir := t.TempDir()
	for _, lat := range []int{-34, -35} {
		for _, lon := range []int{150, 151} {
			err := terrain.WriteHGT(filepath.Join(dir, fmt.Sprintf("S%02dE%03d.hgt", -lat, lon)), n, func(r, c int) int16 {
				y := float64(lat) + 1 - float64(r)/(n-1)
				x := float64(lon) + float64(c)/(n-1)
				h := 330 + 800*(150.95-x)
				for i, a := range []float64{170, 130, 70, 35} {
					k := 14 * math.Pow(2.1, float64(i))
					h += a * math.Sin(k*(x+0.35*y)+float64(i)) * math.Cos(k*(y-0.3*x)+2*float64(i))
				}
				return int16(max(h, 0))
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	d, err := terrain.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
