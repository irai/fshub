package cockpit

import (
	"testing"

	"github.com/irai/fshub/panels"
)

// The data switches are on until set, stay in the profile once set, and
// survive the wire.
func TestDataSwitches(t *testing.T) {
	var p Profile
	if on, set := p.DataSwitch("airports"); !on || set || len(p.DataOff()) != 0 {
		t.Fatal("not on by default")
	}
	p.Apply(Edit{Op: "data", Data: "airports/simulator"})
	p.Apply(Edit{Op: "data", Data: "terrain"})
	p.Apply(Edit{Op: "data", Data: "terrain", On: true})
	q, err := Decode(p.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if !q.DataOn(panels.DataAirports, panels.SourceOurAirports) || q.DataOn(panels.DataAirports, panels.SourceSimulator) {
		t.Errorf("one source: %+v", q.Data)
	}
	if on, set := q.DataSwitch("terrain"); !on || !set {
		t.Errorf("on again: %+v", q.Data)
	}
	if off := q.DataOff(); len(off) != 1 || !off["airports/simulator"] {
		t.Errorf("off: %v", off)
	}
}
