package all

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
)

// The GPS receiver's integrity travels from the gateway's GPS sensor panel
// to a navigator on another instance, and the instructor's GPS failures
// change it: with SBAS lost there is no vertical bound and no SBAS flag,
// which is what downgrades an LPV (gns/nav integrity.go); with integrity
// lost there is no bound at all.
func TestGPSIntegrityOnTheBus(t *testing.T) { synctest.Test(t, testGPSIntegrityOnTheBus) }

func testGPSIntegrityOnTheBus(t *testing.T) {
	r := newRig(t, 2)
	p := addUnits(r.ins[1], "probe")
	st := &navbus.State{DB: navdb.Demo()}
	read := func() (known, sbas bool, hpl, vpl float64) {
		s, ok := st.Read(p.port)
		if !ok || !s.Valid {
			return false, false, 0, 0
		}
		return s.Integrity.Known, s.Integrity.SBAS, s.Integrity.HPLm, s.Integrity.VPLm
	}
	waitFor(t, "a healthy SBAS position at the navigator", 10*time.Second, func() bool {
		known, sbas, hpl, vpl := read()
		return known && sbas && hpl <= 40 && vpl <= 50
	})
	var simp bus.PanelInfo
	for _, pi := range p.port.Directory().ByRole("sim") {
		simp = pi
	}
	for _, c := range []string{"sim.failure.gps_sbas", "sim.failure.gps_integrity"} {
		if simp.Desc == nil || !simp.Desc.HasCap(c) {
			t.Fatalf("the sim panel does not offer %s: %v", c, simp.Desc)
		}
	}
	fail := func(name string, failed bool) {
		num, ok := labels.SimFailureByName(name)
		if !ok {
			t.Fatalf("no failure %s in the registry", name)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		res, err := p.port.Command(ctx, bus.ToRole("sim"), labels.CmdSimFailure, labels.SimFailureCmd{Failure: num, Failed: failed}.Append(nil))
		if err != nil || res.Status != labels.StatusOK {
			t.Fatalf("%s %v: status %d, %v", name, failed, res.Status, err)
		}
	}
	active := func(name string) bool {
		num, _ := labels.SimFailureByName(name)
		s, ok := p.port.Latest(labels.SimFailures, 0)
		return ok && labels.DecodeSimFailures(s.Rec).Has(num, 0)
	}

	fail(sim.FailGPSSBAS, true)
	waitFor(t, "SBAS lost at the navigator: LNAV integrity only", 5*time.Second, func() bool {
		known, sbas, hpl, vpl := read()
		return known && !sbas && hpl > 40 && hpl <= 0.3*1852 && vpl > 50 && active(sim.FailGPSSBAS)
	})
	fail(sim.FailGPSIntegrity, true)
	waitFor(t, "integrity lost at the navigator: no bound", 5*time.Second, func() bool {
		known, _, hpl, _ := read()
		return known && hpl > 2*1852 && active(sim.FailGPSIntegrity)
	})
	fail(sim.FailGPSIntegrity, false)
	fail(sim.FailGPSSBAS, false)
	waitFor(t, "healthy again", 5*time.Second, func() bool {
		known, sbas, hpl, vpl := read()
		return known && sbas && hpl <= 40 && vpl <= 50 && !active(sim.FailGPSSBAS)
	})
}
