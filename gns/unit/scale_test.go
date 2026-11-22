package unit

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// TestDrawScaled renders the same screen at several scales: the image grows
// by the scale and the layout is identical (a scaled-down render matches
// the native one on the left-column frame lines).
func TestDrawScaled(t *testing.T) {
	u := New(navdb.Demo())
	ysbk := u.DB.Find("YSBK", geo.LatLon{})[0]
	u.Update(nav.State{Valid: true, Pos: ysbk.Pos, GSKt: 120, TrackTrue: 240, MagVar: 12.8, Time: time.Unix(0, 0).UTC()})
	u.mu.Lock()
	u.Nav.DirectTo(u.DB.Find("YSCN", geo.LatLon{})[0])
	u.mu.Unlock()
	u.Update(nav.State{Valid: true, Pos: ysbk.Pos, GSKt: 120, TrackTrue: 240, MagVar: 12.8, Time: time.Unix(0, 0).UTC()})
	u.Turn(RightInner, -1) // Default NAV

	native := u.DrawScaled(1)
	dir := os.Getenv("GNS_SCREENSHOTS")
	for _, s := range []int{1, 2, 3, 4} {
		img := u.DrawScaled(s)
		if img.Bounds().Dx() != ScreenW*s || img.Bounds().Dy() != ScreenH*s {
			t.Fatalf("scale %d: size %v", s, img.Bounds())
		}
		// frame geometry is identical: the cyan line at the top of the
		// bottom bar and the left column border land on the same logical pixels
		for _, p := range [][2]int{{10, barY}, {leftW + 40, barY}, {0, 30}} {
			want := native.RGBAAt(p[0], p[1])
			got := img.RGBAAt(p[0]*s+s/2, p[1]*s+s/2)
			if got != want {
				t.Errorf("scale %d: logical pixel %v is %v, native %v", s, p, got, want)
			}
		}
		if dir != "" {
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("scaled_%dx.png", s)))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, img)
			f.Close()
		}
	}
}
