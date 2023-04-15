package fs

import (
	"testing"
)

var testKeys = KeySequence{Name: "test keys", Seq: []byte{}} // custom Key
var counter = directional{step: 1, value: 0, direction: 0, increase: &testKeys, decrease: &testKeys}
var testKeyboard = NewKeyboard(nil)

func count(value int) error {
	counter.sendKeys(testKeyboard, value)
	return nil
}
func maxtest() error {
	counter.sendKeys(testKeyboard, MaxPotValue)
	return nil
}
func mintest() error {
	counter.sendKeys(testKeyboard, 0)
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
		{fields: fields{pot: &Potentiometer{Pin: 1, Name: "Test1", Set: count, Max: maxtest, Min: mintest, step: 10}},
			args: []args{{450, 45}, {455, 45}, {462, 46}, {3, 0}, {1020, 1023}, {303, 30}},
		},
		{fields: fields{pot: &Potentiometer{Pin: 1, Name: "Test2", Set: count, Max: maxtest, Min: mintest, step: 1}},
			args: []args{{1, 1}, {4, 4}, {5, 5}, {4, 4}, {3, 3}, {0, 0}},
		},
		{fields: fields{pot: &Potentiometer{Pin: 1, Name: "Test3", Set: count, Max: maxtest, Min: mintest, step: 8}}, // 1024 / 128
			args: []args{{1, 0}, {32, 4}, {47, 5}, {300, 37}, {1019, 1023}, {7, 0}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := tt.fields.pot
			for i := 0; i < len(tt.args); i++ {
				if err := h.Change(tt.args[i].value); (err != nil) != tt.wantErr {
					t.Errorf("Potentiometer.Change() error = %v, wantErr %v", err, tt.wantErr)
				}
				if counter.value != tt.args[i].wantCount {
					t.Errorf("Potentiometer.Change() count = %v, wantCount %v", counter.value, tt.args[i].wantCount)
				}
			}
		})
	}
}
