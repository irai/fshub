package navdb

import (
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

func TestNearby(t *testing.T) {
	db := Demo()
	var n Nearby
	at := geo.LatLon{Lat: -33.95, Lon: 151.18}
	t0 := time.Unix(1000, 0)
	if !n.Refresh(db, at, t0, nil) || len(n.List(Airport)) == 0 {
		t.Fatal("first refresh found no airports")
	}
	if n.Refresh(db, geo.Destination(at, 90, 0.3), t0.Add(time.Second), nil) {
		t.Fatal("searched again after a second and 0.3 NM")
	}
	if !n.Refresh(db, geo.Destination(at, 90, 0.6), t0.Add(time.Second), nil) {
		t.Fatal("not searched again after 0.6 NM")
	}
	if !n.Refresh(db, geo.Destination(at, 90, 0.6), t0.Add(3*time.Second), nil) {
		t.Fatal("not searched again after two seconds")
	}
	n.Stale()
	none := func(*Waypoint) bool { return false }
	if !n.Refresh(db, geo.Destination(at, 90, 0.6), t0.Add(3*time.Second), none) || len(n.List(Airport)) != 0 {
		t.Fatal("Stale did not search again with the new airport filter")
	}
	if len(n.List(VOR)) == 0 {
		t.Fatal("the airport filter hid the VORs")
	}
	if n.First(Airport) != nil || n.First(VOR) != n.List(VOR)[0].W {
		t.Fatal("First")
	}
}
