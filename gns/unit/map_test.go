package unit

import (
	"math"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func mapUnit(t *testing.T) (*Unit, *mapPage) {
	t.Helper()
	u := newTestUnit(t) // starts on the Map page
	u.mu.Lock()
	p := u.groups[GroupNAV][1].(*mapPage)
	u.mu.Unlock()
	if _, title := u.Page(); title != "MAP" {
		t.Fatalf("page %s", title)
	}
	return u, p
}

func TestMapPointerDirectTo(t *testing.T) {
	u, p := mapUnit(t)
	u.Press(KeyRightPush) // panning pointer at present position
	u.mu.Lock()
	on := p.pointer
	// put the pointer on YSHW
	p.ptr = u.DB.Find("YSHW", geo.LatLon{})[0].Pos
	w := p.pointed(u)
	u.mu.Unlock()
	if !on || w == nil || w.Ident != "YSHW" {
		t.Fatalf("pointer %v on %v", on, w)
	}
	u.Draw()
	u.Press(KeyDirect)
	u.Press(KeyENT)
	u.Press(KeyENT)
	if s := u.Solution(); s.ToIdent != "YSHW" {
		t.Fatalf("direct to %s, want YSHW", s.ToIdent)
	}

	// pointer in open space: Direct-To creates +MAP there
	u.Hold(KeyCLR)
	u.Turn(RightInner, 1) // Map page
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 3) // three clicks right
	u.Turn(RightInner, 2) // two clicks up
	u.mu.Lock()
	want := p.ptr
	u.mu.Unlock()
	u.Press(KeyDirect)
	u.Press(KeyENT)
	u.Press(KeyENT)
	s := u.Solution()
	if s.ToIdent != "+MAP" || geo.Distance(s.ToWaypoint.Pos, want) > 0.01 {
		t.Fatalf("direct to %s at %v, want +MAP at %v", s.ToIdent, s.ToWaypoint.Pos, want)
	}
}

func TestMapPointerMovesByScreenDirection(t *testing.T) {
	u, p := mapUnit(t)
	u.Press(KeyRightPush)
	u.mu.Lock()
	start := p.ptr
	step := mapRanges[u.mapRange] / 16
	u.mu.Unlock()
	u.Turn(RightInner, 4) // up = north on a north-up map
	u.mu.Lock()
	d, b := geo.Distance(start, p.ptr), geo.Bearing(start, p.ptr)
	u.mu.Unlock()
	if math.Abs(d-4*step) > 0.01 || math.Abs(geo.Norm180(b)) > 1 {
		t.Fatalf("moved %.2f NM on %.0f°, want %.2f NM north", d, b, 4*step)
	}
}

func TestMeasureDistance(t *testing.T) {
	u, p := mapUnit(t)
	u.Press(KeyMENU)
	u.Turn(RightOuter, 1) // Measure Dist?
	u.Press(KeyENT)
	u.mu.Lock()
	measuring := p.measure && p.pointer && u.cursor
	u.mu.Unlock()
	if !measuring {
		t.Fatal("measure mode not started")
	}
	u.Turn(RightOuter, 5)
	u.Press(KeyENT) // FROM here
	u.Turn(RightInner, 8)
	u.mu.Lock()
	d := geo.Distance(p.ref, p.ptr)
	step := mapRanges[u.mapRange] / 16
	u.mu.Unlock()
	if math.Abs(d-8*step) > 0.01 {
		t.Fatalf("measured %.2f NM, want %.2f", d, 8*step)
	}
	u.Draw()
}

func TestMapSetupRangesAndOrientation(t *testing.T) {
	u, _ := mapUnit(t)
	p0 := geo.LatLon{Lat: -33.93, Lon: 151.0}
	before := len(u.mapWaypoints(p0, 8))
	u.Press(KeyMENU)
	u.Press(KeyENT) // Setup Map?
	if _, title := u.Page(); title != "MAP SETUP" {
		t.Fatalf("page %s", title)
	}
	u.Turn(RightOuter, 1)
	u.Turn(RightInner, 1) // orientation -> Track up
	u.Turn(RightOuter, -1)
	u.Turn(RightInner, 1) // group -> Waypoint
	u.Turn(RightOuter, 5) // INT range
	u.Turn(RightInner, -20)
	u.mu.Lock()
	orient, intRange := u.mapSet.orient, u.mapSet.rng[mcInt]
	u.mu.Unlock()
	if orient != orientTrackUp || intRange != 0 {
		t.Fatalf("orient %d, INT range %v", orient, intRange)
	}
	after := u.mapWaypoints(p0, 8)
	for _, w := range after {
		if w.Kind == navdb.Intersection {
			t.Fatalf("intersection %s drawn with INT off", w.Ident)
		}
	}
	if len(after) >= before {
		t.Fatalf("%d waypoints before, %d after turning INT off", before, len(after))
	}
	u.Draw()
}

func TestMapAutoZoomAndDataFields(t *testing.T) {
	u, p := mapUnit(t)
	u.mu.Lock()
	u.mapSet.autoZoom = true
	p.dataFields = true
	u.Nav.DirectTo(u.DB.Find("YSCB", geo.LatLon{})[0])
	u.mu.Unlock()
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.93, Lon: 151.0}, GSKt: 120, TrackTrue: 225, MagVar: 12.8})
	u.Draw()
	u.mu.Lock()
	far := mapRanges[u.mapRange]
	dis := u.sol.DISNM
	u.mu.Unlock()
	if far < dis || far > 3*dis {
		t.Fatalf("auto zoom range %.0f NM for a waypoint %.0f NM away", far, dis)
	}
	// close in: the range steps down, not below 1 NM
	yscb := u.DB.Find("YSCB", geo.LatLon{})[0]
	u.Update(nav.State{Valid: true, Pos: geo.Destination(yscb.Pos, 45, 0.3), GSKt: 120, TrackTrue: 225, MagVar: 12.8})
	u.Draw()
	u.mu.Lock()
	near := mapRanges[u.mapRange]
	wpt := u.itemValue(itemWPT)
	u.mu.Unlock()
	if near != 1 {
		t.Fatalf("auto zoom near the waypoint: %.1f NM, want 1", near)
	}
	if wpt != "YSCB" {
		t.Fatalf("WPT field %q", wpt)
	}
	// a manual RNG press pauses auto zoom
	u.Press(KeyRNGUp)
	u.Draw()
	u.mu.Lock()
	paused := mapRanges[u.mapRange]
	u.mu.Unlock()
	if paused == 1 {
		t.Fatal("RNG did not override auto zoom")
	}
	if !strings.Contains(defaultMapFields[0].label(), "WPT") {
		t.Fatal("map fields should start with WPT")
	}
}
