package mobiflight

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestEncoderCalc(t *testing.T) {
	var m Mapping
	err := json.Unmarshal([]byte(`{"encoders": {"Enc CRS": {"calc_inc": "(>H:INC)", "calc_dec": "(>H:DEC)", "fast_repeat": 3}}}`), &m)
	if err != nil {
		t.Fatal(err)
	}
	e := m.Encoders["Enc CRS"]
	for _, tc := range []struct {
		ev   int
		want string
	}{
		{EncRight, "[(>H:INC)]"},
		{EncLeft, "[(>H:DEC)]"},
		{EncRightF, "[(>H:INC) (>H:INC) (>H:INC)]"},
		{EncLeftF, "[(>H:DEC) (>H:DEC) (>H:DEC)]"},
	} {
		if got := fmt.Sprint(encoderCalc(e, tc.ev)); got != tc.want {
			t.Errorf("event %d: %s, want %s", tc.ev, got, tc.want)
		}
	}
	// fast turns repeat 5 times by default; a missing direction sends nothing
	if n := len(encoderCalc(EncoderMap{CalcInc: "1"}, EncRightF)); n != 5 {
		t.Errorf("default fast repeat %d", n)
	}
	if c := encoderCalc(EncoderMap{CalcInc: "1"}, EncLeft); c != nil {
		t.Errorf("left with no calc_dec: %v", c)
	}
}
