package all

import (
	"context"
	"fmt"
	"image"
	"image/color"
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
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels/garmin/g1000"
	"github.com/irai/fshub/panels/garmin/gdu1210"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/sim/navcache"
)

// svtDisplays flies the demo aircraft past pos and returns the two displays
// with synthetic vision, on a host that has the airports only by the gateway's
// records in store.
func svtDisplays(t *testing.T, env *navbus.Env, store *navcache.Store, pos geo.LatLon, hdgMag, altFt float64) map[string]func() image.Image {
	t.Helper()
	plane := demo.New(demo.Options{Start: pos, HeadingMag: hdgMag, IASKt: 90, AltFt: altFt,
		MagVar: func(p geo.LatLon) float64 { return navbus.MagVarAt(env.DB, p) }})
	net := bus.NewMemNet()
	var ins []*bus.Instance
	for i := range 2 {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, NavCache: func() *navcache.Store { return store },
				DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface { return plane }}
		}
		in, err := bus.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	pfd, gdu := g1000.New(env, "pfd", g1000.PFD), gdu1210.NewWithEnv(env)
	ins[1].AddPanel("pfd", pfd)
	ins[1].AddPanel("gdu", gdu)
	waitFor(t, "the demo aircraft reaches the displays", 20*time.Second, func() bool { return pfd.U.Solution().GSKt > 50 })
	for _, k := range []string{"PFD", "SYN VIS", "SYN TERR"} {
		pressSoftkey(t, pfd.U, k)
	}
	return map[string]func() image.Image{"g1000": func() image.Image { return pfd.U.Draw() }, "gdu1210": gdu.Draw}
}

// Synthetic vision puts parallel runways where the gateway's records have
// them. Both went through the airport's reference point, one on the other.
func TestSyntheticVisionRunways(t *testing.T) { synctest.Test(t, testSyntheticVisionRunways) }

func testSyntheticVisionRunways(t *testing.T) {
	apt := geo.LatLon{Lat: -40.5, Lon: 170.5}
	east := geo.Destination(apt, 90, 0.5)
	store, err := navcache.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.PutAirport(&facility.Airport{Ident: "XMPA", Name: "EXAMPLE", Lat: apt.Lat, Lon: apt.Lon, ElevFt: 330,
		Runways: []facility.Runway{
			{Lat: apt.Lat, Lon: apt.Lon, LengthFt: 9000, Primary: "36L", Secondary: "18R"},
			{Lat: east.Lat, Lon: east.Lon, LengthFt: 9000, Primary: "36R", Secondary: "18L"}}}, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := terrain.WriteHGT(filepath.Join(dir, "S41E170.hgt"), 1201, func(r, c int) int16 { // 330 ft, with bumps
		return int16(100 + 12*math.Sin(float64(r)*1.7)*math.Cos(float64(c)*2.3))
	}); err != nil {
		t.Fatal(err)
	}
	ground, err := terrain.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	db := navdb.New()
	db.Add(&navdb.Waypoint{Ident: "XMPA", Kind: navdb.Airport, Pos: apt, ElevFt: 330, MagVar: 0,
		Runways: []navdb.Runway{{Name: "18L/36R", LengthFt: 9000}, {Name: "18R/36L", LengthFt: 9000}}})
	env := &navbus.Env{DB: db, Terrain: ground, SimProcs: true}
	draw := svtDisplays(t, env, store, geo.Destination(geo.Destination(apt, 90, 0.25), 180, 2.5), 0, 1100)

	// two is whether a row of the picture has two runways apart
	runway := color.RGBA{0xb4, 0xb4, 0xb8, 0xff}
	two := func(img image.Image) bool {
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			first, last := -1, -1
			for x := b.Min.X; x < b.Max.X; x++ {
				if img.At(x, y) != runway {
					continue
				}
				if last >= 0 && x-last > 30 {
					return true
				}
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		return false
	}
	for name, d := range draw {
		waitFor(t, name+": two runways side by side", 20*time.Second, func() bool { return two(d()) })
	}
	if dir := os.Getenv("GTN_SCREENSHOTS"); dir != "" {
		for name, d := range draw {
			savePNGTo(t, filepath.Join(dir, "svt-runways-"+name+".png"), d())
		}
	}
}

func savePNGTo(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
