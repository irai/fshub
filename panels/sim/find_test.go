package sim

import (
	"encoding/json"
	"testing"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/panels/navbus"
)

func TestWaypointIndex(t *testing.T) {
	var x waypointIndex
	if _, ok := x.find(navbus.WaypointQuery{Ident: "XMPA"}); ok {
		t.Fatal("an answer with no lists: the navigator would remember it")
	}
	x.setAirports([]facility.ListAirport{{Ident: "XMPB", Lat: -34, Lon: 150}, {Ident: "XMPA", Lat: -33, Lon: 150, ElevFt: 100.4}})
	fixes := []facility.ListWaypoint{{Ident: "XMPC"}, {Ident: "XMPAB", Lat: 1}}
	for i := 0; i < 40; i++ { // more than fit in an answer
		fixes = append(fixes, facility.ListWaypoint{Ident: "XMDUP", Region: "YM", Lat: -40 + float64(i)/3, Lon: 150.123456789})
	}
	x.setWaypoints(fixes)
	for _, c := range []struct {
		ask   string
		want  string
		n     int
		isApt bool
	}{
		{"xmpa ", "XMPA", 1, true}, // exact, although XMPAB starts with it
		{"XMP", "XMPA", 1, true},   // the first in order
		{"XMPAB", "XMPAB", 1, false},
		{"XMPC", "XMPC", 1, false},
		{"XMDUP", "XMDUP", navbus.MaxFound, false},
		{"ZZ", "", 0, false},
		{"", "", 0, false},
	} {
		l, ok := x.find(navbus.WaypointQuery{Ident: c.ask, Lat: -33.9, Lon: 151})
		if !ok || len(l) != c.n || c.n > 0 && (l[0].Ident != c.want || l[0].Airport != c.isApt) {
			t.Errorf("%q: %+v %v", c.ask, l, ok)
		}
	}
	l, _ := x.find(navbus.WaypointQuery{Ident: "XMDUP", Lat: -33.9, Lon: 151})
	if d := l[0].Lat + 33.9; d < -0.2 || d > 0.2 {
		t.Errorf("not the nearest first: %+v", l[0])
	}
	if b, _ := json.Marshal(l); len(b) > codec.MaxDatagram-100 {
		t.Errorf("the longest answer is %d bytes: too long for a datagram", len(b))
	}
}
