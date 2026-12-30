package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
)

// bandOf is a band of an app's Data page, and one of its sources.
func bandOf(a *App, kind, source string) (sysui.Band, sysui.BandSource) {
	secs, _ := (systemActions{a}).Settings(sysui.Page{Kind: sysui.PageData})
	for _, s := range secs {
		if s.Band == nil || s.Band.ID != setData+kind {
			continue
		}
		for _, src := range s.Band.Sources {
			if src.ID == setData+panels.DataSource(kind, source) {
				return *s.Band, src
			}
		}
		return *s.Band, sysui.BandSource{}
	}
	return sysui.Band{}, sysui.BandSource{}
}

// Any host switches the data of the cockpit: the navigation data of every
// host follows, and the page is the same on all.
func TestDataIsTheCockpits(t *testing.T) {
	simPC, tablet := twoHosts(t)
	env := simPC.env()
	page := sysui.Page{Kind: sysui.PageData}
	act := systemActions{tablet}
	waitFor(t, "the bands on the tablet", func() bool { b, _ := bandOf(tablet, panels.DataAirports, ""); return b.On })
	secs, _ := act.Settings(page)
	if len(secs) != 1+len(dataKinds) {
		t.Fatalf("%d sections", len(secs))
	}
	airports := func() int {
		n := 0
		for k, c := range env.DB.Counts() {
			if k.Kind == navdb.Airport {
				n += c
			}
		}
		return n
	}
	had := airports()
	if had == 0 {
		t.Fatal("no airports at the start")
	}
	if _, err := act.Set(page, setData+panels.DataAirports, "0"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the airports off on both hosts", func() bool {
		a, _ := bandOf(simPC, panels.DataAirports, "")
		b, _ := bandOf(tablet, panels.DataAirports, "")
		return !a.On && !b.On && a.State == "" && airports() == 0
	})
	// a source keeps its switch while its kind is off
	if _, src := bandOf(simPC, panels.DataAirports, panels.SourceSimulator); !src.On {
		t.Fatal("the source went off with its kind")
	}
	if _, err := act.Set(page, setData+panels.DataAirports, "1"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the airports back", func() bool { return airports() == had })

	if _, err := act.Set(page, setData+"airports/simulator", "0"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "one source off", func() bool {
		b, src := bandOf(simPC, panels.DataAirports, panels.SourceSimulator)
		return b.On && !src.On && src.State == ""
	})
	for _, id := range []string{"data:charts", "data:airports/nowhere", "service:x"} {
		if _, err := act.Set(page, id, "0"); err == nil {
			t.Errorf("%s was set", id)
		}
	}
}

// A file that can't be read shows on every host, and the panels that use a
// kind of data are listed.
func TestDataPageSays(t *testing.T) {
	simPC, tablet := twoHosts(t)
	bad := filepath.Join(t.TempDir(), "airspace.txt")
	if err := os.WriteFile(bad, []byte("not airspace"), 0o644); err != nil {
		t.Fatal(err)
	}
	simPC.Opts.Env.Airspace = bad + ".missing"
	if _, err := simPC.AddPanel("garmin.gtn625", "", nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the fault on the tablet", func() bool {
		b, src := bandOf(tablet, panels.DataAirspace, panels.SourceFile)
		return b.Bad && src.Bad && src.State == "Can't read the file"
	})
	b, _ := bandOf(tablet, panels.DataTraffic, "")
	info, _ := panels.Lookup("garmin.gtn625")
	if !slices.Contains(b.Users, info.ShortTitle()) {
		t.Fatalf("used by %v", b.Users)
	}
}

// The user adds a file of VFR waypoints while fshub runs. On a host that can't
// ask for one, the page says where to put it. The waypoints are found with no
// restart, and they go with the file.
func TestVFRFile(t *testing.T) {
	was := vfrFileCheck
	vfrFileCheck = 50 * time.Millisecond
	simPC, tablet := twoHosts(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { simPC.watchVFRFile(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; vfrFileCheck = was })
	env := simPC.env()
	found := func() bool { return len(env.DB.Find("XMPV", geo.LatLon{})) == 1 }
	waitFor(t, "the band", func() bool {
		b, src := bandOf(simPC, panels.DataVFR, panels.SourceFile)
		return b.On && src.State == "Not imported" && src.Button == "" && strings.Contains(src.Where, simPC.vfrFile())
	})
	time.Sleep(4 * vfrFileCheck) // it has looked: no file

	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(simPC.vfrFile(), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("code,name,lat,lon\nXMPV,EXAMPLE TANK,-33.9,151.0\nXMPW,EXAMPLE MAST,-33.8,151.0\n")
	waitFor(t, "the waypoint", found)
	waitFor(t, "the source on the tablet", func() bool {
		_, src := bandOf(tablet, panels.DataVFR, panels.SourceFile)
		return src.State == "In use" && strings.HasPrefix(src.Where, "2 waypoints")
	})
	write("not the right columns\n")
	waitFor(t, "the fault", func() bool {
		b, src := bandOf(tablet, panels.DataVFR, panels.SourceFile)
		return b.Bad && src.State == "Can't read the file" && !found()
	})
	write("code,name,lat,lon\nXMPV,EXAMPLE TANK,-33.9,151.0\n")
	waitFor(t, "the waypoint again", found)
	if err := os.Remove(simPC.vfrFile()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "no waypoint without the file", func() bool { return !found() })
}

// The Import button: the user chooses a file, which fshub keeps. A file that is
// no good, or none, changes nothing.
func TestVFRImport(t *testing.T) {
	was := vfrFileCheck
	vfrFileCheck = time.Hour // the import itself has it loaded
	simPC, tablet := twoHosts(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { simPC.watchVFRFile(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; vfrFileCheck = was })
	env := simPC.env()
	found := func(id string) bool { return len(env.DB.Find(id, geo.LatLon{})) == 1 }

	chosen := filepath.Join(t.TempDir(), "my points.csv")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(chosen, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	picked := chosen
	simPC.vfrGet.pick = func() (string, error) { return picked, nil }
	press := func() (string, error) {
		return (systemActions{simPC}).Set(sysui.Page{Kind: sysui.PageData}, setVFRImport, "1")
	}
	button := func(want string) {
		t.Helper()
		waitFor(t, "the button "+want, func() bool {
			_, src := bandOf(simPC, panels.DataVFR, panels.SourceFile)
			return src.Button == want && (want == "" || src.ButtonID == setVFRImport)
		})
	}
	button("Import")

	picked = ""
	if said, err := press(); said != "" || err != nil || isFile(simPC.vfrFile()) {
		t.Fatalf("cancelled: %q, %v", said, err)
	}
	picked = chosen
	write("code,name,lat,lon\nXMPV,EXAMPLE TANK,-33.9,151.0\nXMPW,EXAMPLE MAST,-33.8,151.0\nXMPX,NOWHERE,,\n")
	said, err := press()
	if err != nil || !strings.HasPrefix(said, "2 VFR waypoints imported") || !strings.HasSuffix(said, ": 1") {
		t.Fatalf("import: %q, %v", said, err)
	}
	waitFor(t, "the waypoints", func() bool { return found("XMPV") && found("XMPW") })
	if err := os.Remove(chosen); err != nil { // fshub has its own
		t.Fatal(err)
	}
	button("Replace")
	if _, src := bandOf(tablet, panels.DataVFR, panels.SourceFile); src.Button != "" {
		t.Fatalf("the tablet has no file dialog, but a button %q", src.Button)
	}

	if _, err := press(); err == nil {
		t.Fatal("a file that is gone was imported")
	}
	write("ident,latitude\nXMPA,-34\n")
	if _, err := press(); err == nil || !strings.Contains(err.Error(), "my points.csv") || !strings.Contains(err.Error(), "code, lat and lon") {
		t.Fatalf("a bad file: %v", err)
	}
	kept, err := os.ReadFile(simPC.vfrFile())
	if err != nil || !strings.Contains(string(kept), "XMPW") || isFile(simPC.vfrFile()+".new") {
		t.Fatalf("after a bad file: %q, %v", kept, err)
	}

	write("code,name,lat,lon\nXMPY,EXAMPLE DAM,-33.7,151.0\n")
	if _, err := press(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the new waypoints in place of the old", func() bool { return found("XMPY") && !found("XMPV") })
	if err := simPC.setDataSwitch(panels.DataVFR, false); err != nil {
		t.Fatal(err)
	}
	button("")
}

// Every kind has its texts, and every source a credit.
func TestDataKinds(t *testing.T) {
	for _, k := range dataKinds {
		if k.title == "" || k.note == "" || k.off == "" || len(k.sources) == 0 {
			t.Errorf("%s: not complete", k.id)
		}
		for _, s := range k.sources {
			if s.title == "" || s.credit == "" {
				t.Errorf("%s/%s: not complete", k.id, s.id)
			}
		}
	}
	if thousands(7) != "7" || thousands(41210) != "41,210" || thousands(1234567) != "1,234,567" {
		t.Error("thousands")
	}
}

// Switches that an older fshub dropped from the profile are put back by the
// gateway, from its own copy.
func TestDataSwitchPutBack(t *testing.T) {
	store := bus.NewMemStore()
	store.Set(keyData+"terrain", "0")
	a := newTestApp(t, store, true)
	cp := cockpit.New(store)
	a.Instance.AddPanel(CockpitKey, cp)
	waitFor(t, "the switch in the profile", func() bool { on, set := cp.Profile().DataSwitch("terrain"); return set && !on })
	if a.dataOff().On(panels.DataTerrain, navbus.TerrainSource(nil)) {
		t.Fatal("terrain is on")
	}
}
