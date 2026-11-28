//go:build integration

package navdb

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestLiveXPlaneCIFP reads an airport (FSHUB_XP_APT, default YSSY) from the
// X-Plane installed on this computer, with its fixes, and lists what a
// navigator would get. It only reads.
//
//	install\test.ps1 -Only gns/navdb -Tags integration -Run LiveXPlaneCIFP
func TestLiveXPlaneCIFP(t *testing.T) {
	dir, fix := XPlaneCIFPDir(), XPlaneFixFile()
	if dir == "" || fix == "" {
		t.Skip("no X-Plane install")
	}
	apt := os.Getenv("FSHUB_XP_APT")
	if apt == "" {
		apt = "YSSY"
	}
	db := Demo()
	if err := LoadXPlaneFixFile(db, fix); err != nil {
		t.Fatal(err)
	}
	build, err := XPlaneCIFPFetcher(dir, db)(apt)
	if err != nil || build == nil {
		t.Fatalf("%s: %v", apt, err)
	}
	ap := build()
	t.Logf("%s magvar %.1f runways %d approaches %d SIDs %d STARs %d", apt, ap.MagVar, len(ap.Runways),
		len(ap.Approaches), len(ap.Departures), len(ap.Arrivals))
	for _, p := range ap.Approaches {
		tr := p.TransitionNames()
		first := ""
		if len(tr) > 0 {
			first = tr[0]
		}
		var seq []string
		for _, l := range p.Legs(first, "") {
			s := l.Type + ":" + l.FixIdent
			if l.Fix == nil && l.FixIdent != "" {
				s += "(?)"
			}
			if l.VertAngle != 0 {
				s += fmt.Sprintf("/%g", l.VertAngle)
			}
			seq = append(seq, s)
		}
		t.Logf("%-12s sbas %-5v lnav/vnav %-5v loc %-5s transitions %v: %s", p.Name, p.SBAS, p.LNAVVNAV, p.LocIdent, tr, strings.Join(seq, " "))
	}
}
