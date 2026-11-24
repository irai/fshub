package labels

import (
	"reflect"
	"testing"
)

func TestCalcRecords(t *testing.T) {
	c := SimCalcCmd{Kind: CalcString, Codes: []string{"(L:A)", "1 (>H:B)"}}
	if got := DecodeSimCalc(c.Append(nil)); !reflect.DeepEqual(got, c) {
		t.Errorf("SIM_CALC %+v", got)
	}
	v := CalcValueRec{Number: 2.5, String: "x"}
	if got := DecodeCalcValue(v.Append(nil)); got != v {
		t.Errorf("value %+v", got)
	}
	w := SimCalcWatchCmd{Watches: []CalcWatch{{ID: 1, Kind: CalcNumber, Epsilon: 0.1, Code: "(L:A)"}, {ID: 9, Kind: CalcString, Code: "(L:B)"}}}
	if got := DecodeSimCalcWatch(w.Append(nil)); !reflect.DeepEqual(got, w) {
		t.Errorf("SIM_CALC_WATCH %+v", got)
	}
	vs := SimCalcValuesCmd{Values: []CalcValue{{ID: 1, Number: 3}, {ID: 9, String: "on"}}}
	if got := DecodeSimCalcValues(vs.Append(nil)); !reflect.DeepEqual(got, vs) {
		t.Errorf("SIM_CALC_VALUES %+v", got)
	}

	// a newer sender's longer entry: the fields this reader knows still
	// decode, and the next entry is found by its length prefix
	entry := append(CalcValue{ID: 1, Number: 3}.Append(nil), 0xAA, 0xBB)
	b := []byte{2, 0, byte(len(entry)), 0}
	b = append(b, entry...)
	next := CalcValue{ID: 2, Number: 4}.Append(nil)
	b = append(b, byte(len(next)), 0)
	b = append(b, next...)
	got := DecodeSimCalcValues(b)
	if len(got.Values) != 2 || got.Values[0].ID != 1 || got.Values[1].ID != 2 || got.Values[1].Number != 4 {
		t.Errorf("grown entries %+v", got)
	}
}

// Encoding allocates nothing when the buffer is big enough (TinyGo rule).
func TestCalcRecordsNoAlloc(t *testing.T) {
	w := SimCalcWatchCmd{Watches: []CalcWatch{{ID: 1, Kind: CalcNumber, Code: "(L:A)"}, {ID: 2, Kind: CalcNumber, Code: "(L:B)"}}}
	vs := SimCalcValuesCmd{Values: []CalcValue{{ID: 1, Number: 3}, {ID: 2, String: "on"}}}
	c := SimCalcCmd{Codes: []string{"(>H:A)"}}
	buf := make([]byte, 0, 512)
	if n := testing.AllocsPerRun(100, func() {
		buf = w.Append(buf[:0])
		buf = vs.Append(buf[:0])
		buf = c.Append(buf[:0])
	}); n != 0 {
		t.Errorf("%v allocations per encode", n)
	}
}
