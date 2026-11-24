package msfs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/irai/fshub/msfs/bridge"
)

func TestCalcThroughBridge(t *testing.T) {
	p := newBridgePeer()
	s := p.s

	if err := s.ExecCalc("(>H:A)"); !errors.Is(err, ErrNoBridge) {
		t.Errorf("before HELLO: %v", err)
	}
	// a watch made before the bridge connects is sent on HELLO
	var got []bridge.CalcValue
	id, err := s.WatchCalc("(L:X)", bridge.CalcNumber, 0, func(v bridge.CalcValue) { got = append(got, v) })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.WatchCalc("", bridge.CalcNumber, 0, nil); !errors.Is(err, ErrCalcCode) {
		t.Errorf("empty code: %v", err)
	}

	// an old bridge without calculator code
	p.link.Send(bridge.EncodeHello(bridge.Hello{Protocol: 1, Software: "old"}))
	p.flush()
	if err := s.ExecCalc("(>H:A)"); !errors.Is(err, ErrCalcUnsupported) {
		t.Errorf("old bridge: %v", err)
	}
	if len(p.fromClient) != 0 {
		t.Fatalf("client sent %d messages to an old bridge", len(p.fromClient))
	}

	p.link.Send(bridge.EncodeHello(bridge.Hello{Protocol: 1, Software: "new",
		Capabilities: []string{bridge.CapCalcExec, bridge.CapCalcWatch}}))
	p.flush()
	if len(p.fromClient) != 1 {
		t.Fatalf("client sent %d messages", len(p.fromClient))
	}
	m, _ := bridge.DecodeMessage(p.fromClient[0])
	if m.Type != bridge.MsgWatchSet {
		t.Fatalf("type %d", m.Type)
	}

	p.link.Send(watchValues(bridge.WatchValue{ID: id, Value: bridge.CalcValue{Number: 3}}, bridge.WatchValue{ID: 99}))
	p.flush()
	if len(got) != 1 || got[0].Number != 3 {
		t.Errorf("watch values %+v", got)
	}

	if err := s.ExecCalc("1 (>H:A)", "1 (>H:A)"); err != nil {
		t.Fatal(err)
	}
	p.flush()
	m, _ = bridge.DecodeMessage(p.fromClient[1])
	if _, ok := m.Get(bridge.TagRequestID); m.Type != bridge.MsgCalcExec || ok {
		t.Errorf("exec type %d, has id %v", m.Type, ok)
	}

	// EvalCalc waits for the CALC_RESULT with its id
	type answer struct {
		v   bridge.CalcValue
		err error
	}
	done := make(chan answer, 1)
	go func() {
		v, err := s.EvalCalc(context.Background(), "(L:Y)", bridge.CalcNumber)
		done <- answer{v, err}
	}()
	// the message is queued (and its frame written) once Pending sees it
	for deadline := time.Now().Add(2 * time.Second); s.efb.link.Pending() == 0; {
		if time.Now().After(deadline) {
			t.Fatal("EvalCalc sent nothing")
		}
		time.Sleep(time.Millisecond)
	}
	var reqID int64
	s.calc.mu.Lock()
	for k := range s.calc.waiting {
		reqID = k
	}
	s.calc.mu.Unlock()
	p.link.Send(bridge.EncodeCalcResult(bridge.CalcResult{RequestID: reqID, Value: bridge.CalcValue{Number: 8}}, bridge.CalcNumber))
	p.flush()
	if a := <-done; a.err != nil || a.v.Number != 8 {
		t.Errorf("EvalCalc %+v %v", a.v, a.err)
	}

	if err := s.UnwatchCalc(id); err != nil {
		t.Fatal(err)
	}
	p.link.Send(watchValues(bridge.WatchValue{ID: id, Value: bridge.CalcValue{Number: 4}}))
	p.flush()
	if len(got) != 1 {
		t.Errorf("value after UnwatchCalc: %+v", got)
	}
}

func watchValues(vs ...bridge.WatchValue) []byte {
	w := bridge.NewMessage(bridge.MsgWatchValues)
	for _, v := range vs {
		mark := w.Open(bridge.TagWatchValue)
		w.U32(bridge.TagWatchID, v.ID)
		w.F64(bridge.TagCalcNumber, v.Value.Number)
		w.Close(mark)
	}
	return w.Bytes()
}
