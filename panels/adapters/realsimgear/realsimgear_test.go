package realsimgear

import (
	"bufio"
	"os"
	"testing"

	"github.com/irai/fshub/gns/unit"
)

func TestParse(t *testing.T) {
	tests := []struct {
		line string
		want Event
	}{
		{"BTN_ENT=1\n", Event{Kind: EvButton, Name: "ENT", Down: true}},
		{"BTN_NAV_COM_TOG=0", Event{Kind: EvButton, Name: "NAV_COM_TOG"}},
		{"ENC_COM_INNER_UP\n", Event{Kind: EvKnob, Name: "COM_INNER", Steps: 1}},
		{"ENC_FMS_OUTER_DN", Event{Kind: EvKnob, Name: "FMS_OUTER", Steps: -1}},
		{`\####RealSimGear#RealSimGear-GNS530#2#4.2.7-g4#123#/`, Event{Kind: EvIdent,
			Ident: Ident{Model: "RealSimGear-GNS530", Unit: 2, Firmware: "4.2.7-g4", Serial: "123"}}},
		// unknown or malformed lines are skipped
		{"", Event{}},
		{"BTN_ENT=2", Event{}},
		{"BTN_=1", Event{}},
		{"ENC_COM_INNER_LEFT", Event{}},
		{"LED_MSG=1", Event{}},
		{`\####Other#X#1#1#1#/`, Event{}},
	}
	for _, tt := range tests {
		if got := Parse(tt.line); got != tt.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.line, got, tt.want)
		}
	}
}

// Every control in the captured fixture maps to a GNS 530 key or knob that
// the unit knows, and every unit key has a control.
func TestGNS530MapsEveryControl(t *testing.T) {
	f, err := os.Open("testdata/gns530-gen4.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m := Models["RealSimGear-GNS530"]
	knobs := map[string]bool{"LeftOuter": true, "LeftInner": true, "RightOuter": true, "RightInner": true}
	usedKeys := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		e := Parse(sc.Text())
		switch e.Kind {
		case EvIdent:
			if _, ok := Models[e.Ident.Model]; !ok {
				t.Errorf("model %q not known", e.Ident.Model)
			}
		case EvButton:
			k, ok := m.Keys[e.Name]
			if !ok {
				t.Errorf("button %s not mapped", e.Name)
				continue
			}
			if _, ok := unit.ParseKey(k); !ok {
				t.Errorf("button %s maps to unknown key %s", e.Name, k)
			}
			usedKeys[k] = true
		case EvKnob:
			if !knobs[m.Knobs[e.Name]] {
				t.Errorf("knob %s maps to %q", e.Name, m.Knobs[e.Name])
			}
		default:
			t.Errorf("line %q not parsed", sc.Text())
		}
	}
	for k := unit.Key(0); k.String() != "?"; k++ {
		if !usedKeys[k.String()] {
			t.Errorf("unit key %s has no bezel button", k)
		}
	}
}
