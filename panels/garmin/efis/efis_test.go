package efis

import (
	"image"
	"math"
	"testing"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/gfx"
)

// TestAirspaceNotMagenta: no airspace boundary may look like the magenta
// active leg or course line.
func TestAirspaceNotMagenta(t *testing.T) {
	for c := airspace.Class(0); c < 64; c++ {
		col, _, ok := airspaceStyle(c)
		if !ok {
			continue
		}
		r, g, b, _ := col.RGBA()
		if r > 0x8000 && b > 0x8000 && g < 0x6000 {
			t.Errorf("class %v is magenta: %v", c, col)
		}
	}
}

func TestProfileFor(t *testing.T) {
	tests := []struct{ title, want string }{
		{"Cessna Skyhawk G1000 Asobo", "C172"},
		{"Cirrus SR22T", "SR22"},
		{"Piper PA-28-181 Archer III", "PA-28"},
		{"Diamond DA40NG", "DA40"},
		{"Beechcraft Bonanza G36", "G36"},
		{"Some Unknown Jet", "default"},
	}
	for _, tt := range tests {
		p := ProfileFor(tt.title)
		if p.Name != tt.want {
			t.Errorf("%q: profile %s, want %s", tt.title, p.Name, tt.want)
		}
		if p.VSO <= 0 || p.VSO >= p.VS1 || p.VS1 >= p.VNO || p.VNO >= p.VNE || p.VSIRange <= 0 {
			t.Errorf("%s: inconsistent profile %+v", p.Name, p)
		}
	}
}

func TestVLOCFrom(t *testing.T) {
	v := VLOCFrom(labels.NavReceiverRec{CdiNeedle: -127, CdiValid: true, ObsCourseMag: 90, ToFrom: "FROM", StationIdent: "SY", DistanceNM: 4})
	if v.Dev != -1 || !v.Valid || v.Crs != 90 || v.ToFrom != labels.ToFromFrom || v.LOC || !v.DisOK {
		t.Errorf("VOR: %+v", v)
	}
	v = VLOCFrom(labels.NavReceiverRec{CdiValid: true, GlideslopeValid: true, GlideslopeDev: 119})
	if !v.LOC || !v.GSOK || v.GSDev != 1 {
		t.Errorf("localizer: %+v", v)
	}
}

func TestRotate(t *testing.T) {
	x, y := Rotate(10, 10, 10, 0, 90) // straight up, a quarter turn clockwise: right
	if math.Abs(x-20) > 1e-9 || math.Abs(y-10) > 1e-9 {
		t.Errorf("got %v, %v, want 20, 10", x, y)
	}
	if x, y := Rotate(3, 4, 7, 9, 0); x != 7 || y != 9 {
		t.Errorf("no turn moved the point: %v, %v", x, y)
	}
}

// In a right bank the horizon's right side rises, and nose up moves it
// down (TXi PG 3-17).
func TestADIPoint(t *testing.T) {
	a := ADI{CX: 100, CY: 100, PxPerDeg: 10, RollR: 80, K: 1, Font: Body}
	if _, y := a.Point(5, 0, 0, 0); y != 150 {
		t.Errorf("nose up 5°: horizon at %v, want 150", y)
	}
	_, yl := a.Point(0, 30, -50, 0)
	_, yr := a.Point(0, 30, 50, 0)
	if yr >= yl {
		t.Errorf("right bank: right side %v not above left %v", yr, yl)
	}
	c := gfx.New(200, 200)
	a.SkyGround(c, 0, 0)
	if r, _, b, _ := c.Img.At(100, 50).RGBA(); b <= r {
		t.Error("no sky above the horizon")
	}
	if r, _, b, _ := c.Img.At(100, 150).RGBA(); r <= b {
		t.Error("no ground below the horizon")
	}
	// the sky pointer turns with the bank, the fixed one stays up
	c = gfx.New(200, 200)
	a.RollPointer(c, 30, 0, true, White)
	if c.Img.RGBAAt(100, 25) == White {
		t.Error("sky pointer still at the top in a bank")
	}
	c = gfx.New(200, 200)
	a.RollPointer(c, 30, 0, false, White)
	if !image.Pt(100, 30).In(c.Bounds()) || c.Img.RGBAAt(100, 32) != White {
		t.Error("fixed pointer not at the top")
	}
}
