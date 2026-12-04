package airspace

import "testing"

func TestNotifier(t *testing.T) {
	a, b := &Airspace{Name: "A"}, &Airspace{Name: "B"}
	on := func(*Airspace) bool { return true }
	off := func(x *Airspace) bool { return x != b }
	var n Notifier
	names := func(als []Alert) string {
		s := ""
		for _, al := range als {
			s += al.A.Name + al.Status.String()[:1]
		}
		return s
	}
	step := func(what string, alerts []Alert, quiet bool, on func(*Airspace) bool, want string) {
		t.Helper()
		if got := names(n.Announce(alerts, quiet, on)); got != want {
			t.Errorf("%s: announced %q, want %q", what, got, want)
		}
	}
	near := Alert{A: a, Status: StatusNear}
	ahead := Alert{A: a, Status: StatusAhead}
	inside := Alert{A: a, Status: StatusInside}
	bAhead := Alert{A: b, Status: StatusAhead}

	step("new", []Alert{near}, false, on, "A"+StatusNear.String()[:1])
	step("same again", []Alert{near}, false, on, "")
	step("more urgent", []Alert{inside}, false, on, "A"+StatusInside.String()[:1])
	step("less urgent, then more urgent again", []Alert{ahead}, false, on, "")
	step("inside again", []Alert{inside}, false, on, "")
	step("alarm off for B: remembered, not announced", []Alert{inside, bAhead}, false, off, "")
	step("B's alarm on again: no repeat", []Alert{inside, bAhead}, false, on, "")
	step("A drops off the list", []Alert{bAhead}, false, on, "")
	step("A back, in the quiet zone: remembered", []Alert{near, bAhead}, true, on, "")
	step("out of the quiet zone: no repeat", []Alert{near, bAhead}, false, on, "")
	step("no condition", []Alert{{A: a, Status: StatusNone}}, false, on, "")
	n.Reset()
	step("after Reset", []Alert{bAhead}, false, on, "B"+StatusAhead.String()[:1])
}
