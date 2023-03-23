package fs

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
