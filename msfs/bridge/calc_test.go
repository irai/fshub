package bridge

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCalcMessages(t *testing.T) {
	m, err := DecodeMessage(EncodeCalcExec(5, CalcString, "1 (>H:A)", "(L:B)"))
	if err != nil || m.Type != MsgCalcExec {
		t.Fatalf("%v %d", err, m.Type)
	}
	var codes []string
	for _, r := range m.Records {
		if r.Tag == TagCalcCode {
			codes = append(codes, r.Str())
		}
	}
	if id, _ := m.Get(TagRequestID); id.I64() != 5 || !reflect.DeepEqual(codes, []string{"1 (>H:A)", "(L:B)"}) {
		t.Errorf("id %d codes %q", id.I64(), codes)
	}
	// an event: no id, so no reply
	m, _ = DecodeMessage(EncodeCalcExec(0, CalcNone, "(>K:X)"))
	if _, ok := m.Get(TagRequestID); ok {
		t.Error("event has a request id")
	}

	for _, tc := range []struct {
		res  CalcResult
		kind CalcKind
	}{
		{CalcResult{RequestID: 1, Value: CalcValue{Number: 2.5}}, CalcNumber},
		{CalcResult{RequestID: 2, Value: CalcValue{String: ""}}, CalcString},
		{CalcResult{RequestID: 3, Status: StatusError}, CalcNumber},
	} {
		m, _ := DecodeMessage(EncodeCalcResult(tc.res, tc.kind))
		got, err := DecodeCalcResult(m)
		if err != nil || !reflect.DeepEqual(got, tc.res) {
			t.Errorf("result %+v -> %+v %v", tc.res, got, err)
		}
	}
}

// harness messages are length-prefixed
func appendMsg(b, msg []byte) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(len(msg)))
	return append(b, msg...)
}

func splitMsgs(t *testing.T, b []byte) []Message {
	t.Helper()
	var ms []Message
	for len(b) >= 4 {
		n := binary.LittleEndian.Uint32(b)
		m, err := DecodeMessage(b[4 : 4+n])
		if err != nil {
			t.Fatal(err)
		}
		ms = append(ms, m)
		b = b[4+n:]
	}
	return ms
}

const harnessSetX MsgType = 0xFFFF

func setX(x float64) []byte {
	w := NewMessage(harnessSetX)
	w.F64(TagCalcNumber, x)
	return w.Bytes()
}

// The C calculator code (fshub_calc.c) driven by Go messages, with the
// harness's fake evaluator in place of execute_calculator_code.
func TestCInteropCalc(t *testing.T) {
	exe := buildHarness(t)
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")

	type step struct {
		msg  []byte
		want []any // per output message: []WatchValue, CalcResult or Result
	}
	steps := []step{
		{EncodeWatchSet(
			Watch{ID: 1, Code: "(L:X)", Epsilon: 0.5},
			Watch{ID: 2, Code: "hello", Kind: CalcString},
			Watch{ID: 3, Code: "fail"}, // never evaluates, never sent
		), []any{[]WatchValue{{ID: 1}, {ID: 2, Value: CalcValue{String: "hello"}}}}},
		{setX(0.3), nil}, // within epsilon
		{setX(1), []any{[]WatchValue{{ID: 1, Value: CalcValue{Number: 1}}}}},
		{EncodeCalcExec(9, CalcNumber, "42"), []any{CalcResult{RequestID: 9, Value: CalcValue{Number: 42}}}},
		{EncodeCalcExec(10, CalcString, "1", "abc"), []any{CalcResult{RequestID: 10, Value: CalcValue{String: "abc"}}}},
		{EncodeCalcExec(11, CalcNumber, "fail"), []any{CalcResult{RequestID: 11, Status: StatusError}}},
		{EncodeCalcExec(0, CalcNone, "5"), nil}, // event: no reply
		{EncodeWatchSet(Watch{ID: 2}, Watch{ID: 1, Code: "7"}), []any{[]WatchValue{{ID: 1, Value: CalcValue{Number: 7}}}}},
		{EncodeWatchSet(Watch{ID: 4, Code: strings.Repeat("1", MaxCalcCode+1)}), []any{Result{Ref: MsgWatchSet, Status: StatusError}}},
		{EncodeWatchClear(), nil},
		{setX(3), nil},
	}

	var b []byte
	for _, s := range steps {
		b = appendMsg(b, s.msg)
	}
	if err := os.WriteFile(in, b, 0o644); err != nil {
		t.Fatal(err)
	}
	runHarness(t, exe, "calc", in, out)
	ob, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var want []any
	for _, s := range steps {
		want = append(want, s.want...)
	}
	got := splitMsgs(t, ob)
	if len(got) != len(want) {
		t.Fatalf("%d messages, want %d: %+v", len(got), len(want), got)
	}
	for i, m := range got {
		var g any
		switch m.Type {
		case MsgWatchValues:
			g, err = DecodeWatchValues(m)
		case MsgCalcResult:
			g, err = DecodeCalcResult(m)
		case MsgResult:
			g = DecodeResult(m)
		default:
			t.Fatalf("message %d: type %d", i, m.Type)
		}
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g, want[i]) {
			t.Errorf("message %d:\n got %+v\nwant %+v", i, g, want[i])
		}
	}
}
