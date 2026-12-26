package airspace

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
)

func TestEncodeDecode(t *testing.T) {
	s, err := LoadFile("testdata/sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Encode(s.All)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(b, nil)
	if err != nil || got.Len() != s.Len() {
		t.Fatalf("%d of %d airspaces, %v", got.Len(), s.Len(), err)
	}
	for i, a := range s.All {
		g := got.All[i]
		if g.Name != a.Name || g.Class != a.Class || g.Floor != a.Floor || g.Ceiling != a.Ceiling || g.Freq != a.Freq || g.Station != a.Station ||
			len(g.Points) != len(a.Points) || geo.Distance(g.Points[1], a.Points[1]) > 0.01 {
			t.Errorf("%s: %+v, want %+v", a.Name, g, a)
		}
		if !g.nearBox(a.Points[0], 1) {
			t.Errorf("%s: no bounds", a.Name)
		}
	}
	// the next update keeps the airspaces it still has
	b, _ = Encode(s.All[1:])
	next, err := Decode(b, got)
	if err != nil || next.Len() != s.Len()-1 || next.All[0] != got.All[1] {
		t.Fatalf("airspaces not kept: %v", err)
	}
	if _, err := Decode([]byte("x"), nil); err == nil {
		t.Error("bad data decoded")
	}
}
