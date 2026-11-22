package navdb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

func TestDemoLookup(t *testing.T) {
	db := Demo()
	sy := geo.LatLon{Lat: -33.9461, Lon: 151.1772}
	if got := db.Find("yssy", sy); len(got) != 1 || got[0].Kind != Airport {
		t.Fatalf("Find YSSY = %v", got)
	}
	if w := db.SpellNFind("YS"); w == nil || w.Ident != "YSBK" {
		t.Fatalf("SpellNFind YS = %v", w)
	}
	if w := db.SpellNFind("YSC"); w == nil || w.Ident != "YSCB" {
		t.Fatalf("SpellNFind YSC = %v", w)
	}
	if w := db.SpellNFind("ZZ"); w != nil {
		t.Fatalf("SpellNFind ZZ = %v", w)
	}
	bk := db.SpellNFind("YSBK")
	if next := db.Step(bk, 1, Airport); next == nil || next.Ident != "YSCB" {
		t.Fatalf("Step = %v", next)
	}
	if got := db.FindByName("BANK", 5); len(got) != 2 {
		t.Fatalf("FindByName BANK = %d results", len(got))
	}
}

func TestNearest(t *testing.T) {
	db := Demo()
	p := geo.LatLon{Lat: -33.93, Lon: 151.0} // near Bankstown
	n := db.Nearest(p, Airport, 3, 200, nil)
	if len(n) != 3 || n[0].W.Ident != "YSBK" {
		t.Fatalf("nearest = %+v", n)
	}
	for i := 1; i < len(n); i++ {
		if n[i].DistNM < n[i-1].DistNM {
			t.Fatal("not sorted")
		}
	}
	if n := db.Nearest(p, Airport, 10, 2, nil); len(n) != 1 {
		t.Fatalf("within 2NM = %d", len(n))
	}
}

func TestLoadDir(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("airports.csv", strings.Join([]string{
		`"id","ident","type","name","latitude_deg","longitude_deg","elevation_ft","iso_region","municipality","gps_code"`,
		`1,"YSSY","large_airport","Sydney","-33.9461","151.1772","21","AU-NSW","Sydney","YSSY"`,
		`2,"AU-0001","small_airport","Strip","-33","151","10","AU-NSW","X",""`,
		`3,"YXXX","closed","Gone","-33","151","10","AU-NSW","X","YXXX"`,
	}, "\n"))
	write("navaids.csv", strings.Join([]string{
		`"id","filename","ident","name","type","frequency_khz","latitude_deg","longitude_deg","elevation_ft","iso_country","magnetic_variation_deg"`,
		`1,"f","SY","Sydney","VOR-DME","112100","-33.94","151.17","20","AU","12.5"`,
		`2,"f","BK","Bankstown","NDB","293","-33.91","150.98","20","AU",""`,
	}, "\n"))
	write("runways.csv", strings.Join([]string{
		`"id","airport_ref","airport_ident","length_ft","width_ft","surface","lighted","closed","le_ident","he_ident"`,
		`1,1,"YSSY","12999","148","ASP","1","0","16R","34L"`,
	}, "\n"))
	write("airport-frequencies.csv", strings.Join([]string{
		`"id","airport_ref","airport_ident","type","description","frequency_mhz"`,
		`1,1,"YSSY","TWR","Tower","120.5"`,
	}, "\n"))
	write("earth_fix.dat", "I\n1101 Version\n\n -33.83 150.93 PROSP ENRT YM 2\n99\n")

	db, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if db.Len() != 4 {
		t.Fatalf("Len = %d, want 4", db.Len())
	}
	a := db.Find("YSSY", geo.LatLon{})[0]
	if len(a.Runways) != 1 || a.Runways[0].Name != "16R/34L" || !a.Runways[0].Hard {
		t.Fatalf("runways = %+v", a.Runways)
	}
	if len(a.Freqs) != 1 || a.Freqs[0].MHz != 120.5 {
		t.Fatalf("freqs = %+v", a.Freqs)
	}
	sy := db.Find("SY", geo.LatLon{})[0]
	if sy.Kind != VOR || sy.MagVar != 12.5 || sy.FreqKHz != 112100 {
		t.Fatalf("SY = %+v", sy)
	}
	if bk := db.Find("BK", geo.LatLon{})[0]; bk.HasMagVar() {
		t.Fatal("BK should have unknown magvar")
	}
	if f := db.Find("PROSP", geo.LatLon{}); len(f) != 1 || f[0].Kind != Intersection {
		t.Fatalf("PROSP = %v", f)
	}
}
