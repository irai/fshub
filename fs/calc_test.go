package fs

import "testing"

func Test_calculateCrosswindComponent(t *testing.T) {
	type args struct {
		windSpeed      float64
		windDegrees    float64
		headingDegrees float64
	}
	tests := []struct {
		name   string
		args   args
		wantHW float64
		wantXW float64
	}{
		{name: "Test 1", args: args{windSpeed: 10, windDegrees: 90, headingDegrees: 0}, wantHW: 0, wantXW: 10},
		{name: "Test 2", args: args{windSpeed: 10, windDegrees: 90, headingDegrees: 90}, wantHW: 10, wantXW: 0},
		{name: "Test 3", args: args{windSpeed: 10, windDegrees: 90, headingDegrees: 180}, wantHW: 0, wantXW: -10},
		{name: "Test 4", args: args{windSpeed: 10, windDegrees: 90, headingDegrees: 270}, wantHW: -10, wantXW: 0},
		{name: "Test 5", args: args{windSpeed: 10, windDegrees: 45, headingDegrees: 0}, wantHW: 7.07, wantXW: 7.07},
		{name: "Test 6", args: args{windSpeed: 10, windDegrees: 49, headingDegrees: 0}, wantHW: 6.56, wantXW: 7.55},
		{name: "Test 7", args: args{windSpeed: 10, windDegrees: 240, headingDegrees: 0}, wantHW: -5, wantXW: -8.66},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if hw, xw := CalculateCrosswindComponent(tt.args.windSpeed, tt.args.windDegrees, tt.args.headingDegrees); hw != tt.wantHW || xw != tt.wantXW {
				t.Errorf("calculateCrosswindComponent() HW = %v, wantHW %v, XW = %v, wantXW %v", hw, tt.wantHW, xw, tt.wantXW)
			}
		})
	}
}
