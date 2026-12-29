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
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/garmin/g1000"
	"github.com/irai/fshub/panels/garmin/gdu1210"
	"github.com/irai/fshub/panels/garmin/gi275"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/sim/navcache"
)

// rwyDisplays flies the demo aircraft past pos and returns the two displays
// with synthetic vision ("svt ...") and the three with a map ("map ...",
// zoomed in to a few miles), on a host that has the airports only by the gateway's
// records in store.
func rwyDisplays(t *testing.T, env *navbus.Env, store *navcache.Store, pos geo.LatLon, hdgMag, altFt float64) map[string]func() image.Image {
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
	mfd, gduMap := g1000.New(env, "mfd", g1000.MFD), gdu1210.NewWithEnv(env)
	ins[1].AddPanel("mfd", mfd)
	ins[1].AddPanel("gdumap", gduMap)
	info, ok := panels.Lookup(gi275.Type)
	if !ok {
		t.Fatal("no GI 275")
	}
	gi, err := info.New(panels.Config{Env: env, Options: map[string]string{"pages": "map"}})
	if err != nil {
		t.Fatal(err)
	}
	ins[1].AddPanel("gi", gi)
	waitFor(t, "the demo aircraft reaches the displays", 20*time.Second, func() bool {
		return pfd.U.Solution().GSKt > 50 && mfd.U.Solution().GSKt > 50
	})
	mfd.Knob("RANGE", -3)           // from 20 to 7.5 NM, top to bottom
	gduMap.Knob("MFD_OUTER", 1)     // from Home to the Map page
	gduMap.Knob("RANGE", -2)        // from 20 to 5 NM
	gi.(bus.Input).Knob("SMALL", 2) // from 10 to 2 NM
	for _, k := range []string{"PFD", "SYN VIS", "SYN TERR"} {
		pressSoftkey(t, pfd.U, k)
	}
	return map[string]func() image.Image{
		"svt g1000": func() image.Image { return pfd.U.Draw() }, "svt gdu1210": gdu.Draw,
		"map g1000": func() image.Image { return mfd.U.Draw() }, "map gdu1210": gduMap.Draw,
		"map gi275": gi.(interface{ Draw() image.Image }).Draw}
}

// Synthetic vision and the moving maps put parallel runways where the
// gateway's records have them. Both went through the airport's reference point, one on the other.
func TestParallelRunways(t *testing.T) { synctest.Test(t, testParallelRunways) }

func testParallelRunways(t *testing.T) {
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
	draw := rwyDisplays(t, env, store, geo.Destination(geo.Destination(apt, 90, 0.25), 180, 2.5), 0, 1100)

	// two is whether so many rows of the picture have two runways apart
	two := func(img image.Image, runway color.RGBA, want int) bool {
		b, rows := img.Bounds(), 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			last := -1
			for x := b.Min.X; x < b.Max.X; x++ {
				if img.At(x, y) != runway {
					continue
				}
				if last >= 0 && x-last > 30 {
					rows++
					break
				}
				last = x
			}
		}
		return rows >= want
	}
	for name, d := range draw {
		col, rows := color.RGBA{0xb4, 0xb4, 0xb8, 0xff}, 3 // in perspective, a few rows high
		if strings.HasPrefix(name, "map") {
			col, rows = efis.RunwayCol, 20
		}
		waitFor(t, name+": two runways side by side", 20*time.Second, func() bool { return two(d(), col, rows) })
	}
	if dir := os.Getenv("GTN_SCREENSHOTS"); dir != "" {
		for name, d := range draw {
			savePNGTo(t, filepath.Join(dir, "runways-"+name+".png"), d())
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
