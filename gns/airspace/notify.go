package airspace

// ApproachQuietNM: airspace messages "are automatically disabled within 30
// nautical miles of an arrival airport, when an approach is loaded" (GNS
// PG, message list). The Nearest Airspace page still lists them.
const ApproachQuietNM = 30

// Notifier decides which airspace alerts a navigator announces with a
// message. It remembers the most urgent condition announced for each
// airspace, and announces a condition only when it is new or more urgent
// than that, so an aircraft weaving along a boundary is not told again each
// time. An airspace that drops off the alert list is forgotten and can
// alert again later. The zero value is ready to use.
type Notifier struct {
	last map[*Airspace]Status
}

// Reset forgets every airspace, as for new airspace data.
func (n *Notifier) Reset() { n.last = nil }

// Announce takes the current alerts (Set.Assess) and returns those to
// announce. quiet (inside the approach quiet zone) and on (the pilot's
// alarm setting for the airspace's class) silence an alert, but it is
// still remembered, so it does not alert when they no longer apply.
func (n *Notifier) Announce(alerts []Alert, quiet bool, on func(*Airspace) bool) []Alert {
	if n.last == nil {
		n.last = map[*Airspace]Status{}
	}
	var out []Alert
	seen := map[*Airspace]bool{}
	for _, al := range alerts {
		if al.Status == StatusNone {
			continue
		}
		seen[al.A] = true
		if last, ok := n.last[al.A]; ok && al.Status >= last {
			continue
		}
		n.last[al.A] = al.Status
		if !quiet && on(al.A) {
			out = append(out, al)
		}
	}
	for a := range n.last {
		if !seen[a] {
			delete(n.last, a)
		}
	}
	return out
}
