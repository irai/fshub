package cockpit

import "testing"

func TestTerrainEdit(t *testing.T) {
	var p Profile
	want := Terrain{Download: true, MaxMB: 500}
	if err := p.Apply(Edit{Op: "terrain", Terrain: &want}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Edit{{Op: "terrain"}, {Op: "terrain", Terrain: &Terrain{Download: true}}} {
		if err := p.Apply(bad); err == nil {
			t.Errorf("%+v taken", bad)
		}
	}
	got, err := Decode(p.Encode())
	if err != nil || got.Terrain == nil || *got.Terrain != want {
		t.Fatalf("after the bus: %+v %v", got.Terrain, err)
	}
}
