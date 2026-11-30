package sim

import (
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
)

// movesTo records the moves it is asked for.
type movesTo struct{ got []fs.Position }

func (m *movesTo) SetPosition(p fs.Position) error {
	m.got = append(m.got, p)
	return nil
}

// A move never leaves the aircraft in the air too slow to fly: an airspeed
// asked for must be flyable, and keeping the airspeed (0) needs the
// aircraft to be flying now.
func TestSimPositionAirspeedGuard(t *testing.T) {
	for _, tc := range []struct {
		name         string
		ias, iasNow  float64
		moved        bool
		errorMention string
	}{
		{"airspeed given", 110, 0, true, ""},
		{"keep, flying", 0, 120, true, ""},
		{"keep, held at 0 kt", 0, 0, false, "too slow to keep"},
		{"keep, slow", 0, 30, false, "too slow to keep"},
		{"too slow given", 20, 120, false, "too slow to fly"},
		{"lowest allowed", minMoveIASKt, 0, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &movesTo{}
			rec := labels.SimPositionCmd{Lat: -33.9, Lon: 151.1, AltFt: 3000, HeadingTrue: 90, IASKt: float32(tc.ias)}.Append(nil)
			r := simPosition(m, bus.Cmd{Rec: rec}, tc.iasNow)
			if moved := len(m.got) == 1; moved != tc.moved {
				t.Fatalf("moved %v, want %v (status %d %q)", moved, tc.moved, r.Status, r.Rec)
			}
			if tc.moved && r.Status != labels.StatusOK {
				t.Errorf("status %d", r.Status)
			}
			if !tc.moved && (r.Status != labels.StatusError || !strings.Contains(string(r.Rec), tc.errorMention)) {
				t.Errorf("status %d %q, want an error saying %q", r.Status, r.Rec, tc.errorMention)
			}
		})
	}
}
