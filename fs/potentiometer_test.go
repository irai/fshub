package fs

import (
	"testing"
)

var testKeys = KeySequence{Name: "test keys", Seq: []byte{}} // custom Key
var counter = directional{step: 1, value: 0, direction: 0, increase: &testKeys, decrease: &testKeys}
var testKeyboard = NewKeyboard(nil)

var testCounter int

func count(value int) error {
	testCounter = value
	return nil
}
func maxtest() error {
	testCounter = MaxPotValue
	return nil
}
func mintest() error {
	testCounter = 0
	return nil
}

func TestPotentiometer_Change(t *testing.T) {
	type fields struct {
		pot *Potentiometer
	}
	type args struct {
		value     int
		wantCount int
	}
	tests := []struct {
		name    string
		fields  fields
		args    []args
		wantErr bool
	}{
		{name: "test1", fields: fields{pot: &Potentiometer{Pin: 1, Name: "Test2", Set: count, Max: maxtest, Min: mintest, Step: 1}},
			args: []args{
				{0, 0}, {1, 0}, {2, 1}, {3, 2}, {4, 3}, {5, 4}, {6, 5}, {7, 6}, {8, 7}, {9, 8},
				{9, 9}, {8, 8}, {7, 7}, {6, 6}, {5, 5}, {4, 4}, {3, 3}, {2, 2}, {1, 0}, {0, 0},
				{1014, 507}, // set initial value to prevent big jump
				{1014, 1014}, {1015, 1014}, {1016, 1015}, {1017, 1016}, {1018, 1017}, {1019, 1018}, {1020, 1019}, {1021, 1020}, {1022, 1021}, {1023, 1023},
				{1023, 1023}, {1022, 1022}, {1021, 1021}, {1020, 1020}, {1019, 1019}, {1018, 1018}, {1017, 1017}, {1016, 1016}, {1015, 1015}, {1014, 1014}},
		},
		{name: "test2", fields: fields{pot: &Potentiometer{Pin: 1, Name: "Test2", Set: count, Max: maxtest, Min: mintest, Step: 4}},
			args: []args{
				{0, 0}, {1, 0}, {2, 0}, {3, 0}, {4, 0}, {5, 4}, {6, 4}, {7, 4}, {8, 4}, {9, 8},
				{9, 8}, {8, 8}, {7, 8}, {6, 8}, {5, 8}, {4, 0}, {3, 0}, {2, 0}, {1, 0}, {0, 0},
				{1014, 504}, // set initial value to prevent big jump
				{1014, 1012}, {1015, 1012}, {1016, 1012}, {1017, 1016}, {1018, 1016}, {1019, 1016}, {1020, 1023}, {1021, 1023}, {1022, 1023}, {1023, 1023},
				{1023, 1023}, {1022, 1023}, {1021, 1023}, {1020, 1023}, {1019, 1016}, {1018, 1016}, {1017, 1016}, {1016, 1016}, {1015, 1015}, {1014, 1014}},
		},
		/*
			{name: "test2", fields: fields{pot: &Potentiometer{Pin: 1, Name: "Test3", Set: count, Max: maxtest, Min: mintest, Step: 8}}, // 1024 / 128
				args: []args{{1, 0}, {32, 4}, {47, 5}, {300, 37}, {1019, 1023}, {7, 0}},
			},
			{name: "test3", fields: fields{pot: &Potentiometer{Pin: 1, Name: "Test1", Set: count, Max: maxtest, Min: mintest, Step: 10}},
				args: []args{{450, 45}, {455, 45}, {462, 46}, {3, 0}, {1020, 1023}, {303, 30}},
			},
		*/
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := tt.fields.pot
			testCounter = 0
			for i := 0; i < len(tt.args); i++ {
				if err := h.Change(tt.args[i].value); (err != nil) != tt.wantErr {
					t.Errorf("Potentiometer.Change() error = %v, wantErr %v", err, tt.wantErr)
				}
				if testCounter != tt.args[i].wantCount {
					t.Errorf("Potentiometer.Change() input %v counter = %v, wantCount %v", tt.args[i].value, testCounter, tt.args[i].wantCount)
				}
			}
		})
	}
}
