package fs2020

import (
	"testing"
)

func TestKeyboard_Simple(t *testing.T) {
	k := NewKeyboard(nil)
	k.Push(&masterOffKeys)
	k.Push(&masterOnKeys)
	if seq := k.Pop(); seq != &masterOffKeys {
		t.Errorf("Keyboard.Push() seq 1 differs")
	}
	if seq := k.Pop(); seq != &masterOnKeys {
		t.Errorf("Keyboard.Push() seq 1 differs")
	}

	if k.list.Len() != 0 {
		t.Errorf("Keyboard.Push() invalid len")
	}

}

func Test_directional_sendKeys(t *testing.T) {
	type args struct {
		value     int
		wantValue int
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{name: "test1", args: args{value: 510, wantValue: 500}},
	}
	k := NewKeyboard(nil)
	k.throttle = directional{step: 10, increase: &KeySequence{}, decrease: &KeySequence{}, max: &KeySequence{}, min: &KeySequence{}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := k.throttle.sendKeys(k, tt.args.value); (err != nil) != tt.wantErr {
				t.Errorf("directional.sendKeys() error = %v, wantErr %v", err, tt.wantErr)
			}
			if k.throttle.value != tt.args.wantValue {
				t.Errorf("directional.sendKeys() value = %v, wantValue %v", k.throttle.value, tt.args.wantValue)
			}
		})
	}
}
