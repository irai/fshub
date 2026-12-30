package cockpit

import "testing"

func TestHomeAirport(t *testing.T) {
	var p Profile
	if h, ok := p.HomeAirport(); !ok || h != DefaultHome {
		t.Fatalf("before any change: %+v", h)
	}
	if err := p.Apply(Edit{Op: "home", Home: &Home{Ident: "XMPL", Name: "Example", Lat: -34, Lon: 151}}); err != nil {
		t.Fatal(err)
	}
	q, err := Decode(p.Encode())
	if h, ok := q.HomeAirport(); err != nil || !ok || h.Ident != "XMPL" || h.Lat != -34 {
		t.Fatalf("%+v %v", h, err)
	}
	for _, bad := range []Edit{{Op: "home"}, {Op: "home", Home: &Home{Ident: "XMPL", Lat: 91}}} {
		if p.Apply(bad) == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
	// cleared is not the same as never set
	if err := p.Apply(Edit{Op: "home", Home: &Home{}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.HomeAirport(); ok || p.Home == nil {
		t.Fatalf("cleared: %+v", p.Home)
	}
}
