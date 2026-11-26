package sim

import (
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/sim/simtest"
)

func TestLinkRates(t *testing.T) {
	fake := simtest.New()
	p := &Panel{Sim: fake}
	if _, ok := p.LinkRates(); ok {
		t.Fatal("rates before any sample")
	}
	t0 := time.Now()
	fake.Update(func(f *simtest.FakeSim) {
		f.Stats = fs.LinkStats{RxMsgs: 100, TxMsgs: 10, RxBytes: 10240, Groups: map[string]uint64{"core": 50}}
	})
	p.updateRates(t0)
	fake.Update(func(f *simtest.FakeSim) {
		f.Stats = fs.LinkStats{RxMsgs: 300, TxMsgs: 14, RxBytes: 30720, Groups: map[string]uint64{"core": 90, "radio": 2}}
	})
	p.updateRates(t0.Add(2 * time.Second))
	lr, ok := p.LinkRates()
	if !ok {
		t.Fatal("no rates")
	}
	if lr.RxHz != 100 || lr.TxHz != 2 || lr.RxKBps != 10 || lr.Groups["core"] != 20 || lr.Groups["radio"] != 1 {
		t.Errorf("rates = %+v", lr)
	}
}
