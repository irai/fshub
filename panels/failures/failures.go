// Package failures is what can be failed in the cockpit, and what has: the
// sensors and the aircraft systems of the gateway, and the panels. The main
// window (app/system.go) and the instructor panel both read it, so they list
// the same things under the same names and ids, and fail them the same way.
// It works through a Port only.
package failures

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Item is a sensor or aircraft system that can be failed: with SIM_FAILURE
// (sim, index), or with FAIL on the panel that publishes it.
type Item struct {
	ID    string
	Group string // one of Groups
	Name  string
	// Kind is what it is, whatever its name and number: KindAHRS, or a
	// labels.SimFailureNames name ("ENGINE").
	Kind string
	// Reason is what a panel that reads it says: "Pitot blocked".
	Reason string
	// Reads: a panel that subscribes to one of these labels reads it.
	Reads  []labels.Label
	Failed bool

	index uint8
}

// The kinds of Item that are not simulator failures.
const (
	KindADC  = "ADC"
	KindAHRS = "AHRS"
	KindGPS  = "GPS"
	KindNAV  = "NAV"
)

// Groups is the order of the groups.
var Groups = []string{"Air data", "Attitude and heading", "GPS receiver", "Radios", "Aircraft"}

// simItems are the simulator failures offered, when the simulator has them.
var simItems = []Item{
	{Group: "Air data", Name: "Pitot tube", Reason: "Pitot blocked", Kind: "PITOT", Reads: []labels.Label{labels.AirData}},
	{Group: "Air data", Name: "Static port", Reason: "Static blocked", Kind: "STATIC", Reads: []labels.Label{labels.AirData}},
	{Group: "GPS receiver", Name: "Integrity", Reason: "GPS integrity", Kind: "GPS_INTEGRITY", Reads: []labels.Label{labels.GPSPosition}},
	{Group: "GPS receiver", Name: "SBAS", Reason: "No SBAS", Kind: "GPS_SBAS", Reads: []labels.Label{labels.GPSPosition}},
	{Group: "Aircraft", Name: "Engine", Reason: "Engine failed", Kind: "ENGINE", index: 1, Reads: []labels.Label{labels.Engines}},
	{Group: "Aircraft", Name: "Vacuum pump", Kind: "VACUUM"},
	{Group: "Aircraft", Name: "Electrical", Kind: "ELECTRICAL"},
}

// sensorItems are the gateway's sensor panels, failed as a whole.
var sensorItems = []struct {
	role string
	Item
}{
	{sensor.RoleADC, Item{Group: "Air data", Name: "Computer", Kind: KindADC, Reason: "No air data", Reads: []labels.Label{labels.AirData}}},
	{sensor.RoleAHRS, Item{Group: "Attitude and heading", Name: "AHRS", Kind: KindAHRS, Reason: "No attitude", Reads: []labels.Label{labels.Attitude}}},
	{sensor.RoleGPS, Item{Group: "GPS receiver", Name: "Receiver", Kind: KindGPS, Reason: "No GPS", Reads: []labels.Label{labels.GPSPosition}}},
}

func simID(name string, index uint8) string    { return fmt.Sprintf("sim:%s:%d", name, index) }
func failID(a bus.Addr, l labels.Label) string { return Target{a, l}.ID() }

// Target is what a FAIL command was sent to: a label of a panel, or the
// whole panel (Label 0).
type Target struct {
	Addr  bus.Addr
	Label labels.Label
}

// ID is the target as Fail takes it, and as an Item's ID.
func (t Target) ID() string { return fmt.Sprintf("fail:%d:%d", t.Addr, t.Label) }

// ParseTarget is the target of an ID, or false for one that is not a
// FAIL's.
func ParseTarget(id string) (Target, bool) {
	f := strings.Split(id, ":")
	if len(f) != 3 || f[0] != "fail" {
		return Target{}, false
	}
	a, err := strconv.Atoi(f[1])
	l, err2 := strconv.Atoi(f[2])
	return Target{bus.Addr(a), labels.Label(l)}, err == nil && err2 == nil
}

// Sim reports whether the simulator itself fails it (SIM_FAILURE), and not
// a panel's output.
func (it Item) Sim() bool { return strings.HasPrefix(it.ID, "sim:") }

// Set is the failures set with FAIL, as the hosts report them, with the
// status each forces.
type Set map[Target]bus.Status

// Has reports whether t is failed.
func (s Set) Has(t Target) bool { _, ok := s[t]; return ok }

// Hosts is what each instance says it can run, and the failures set on
// their panels. own are states the caller knows without the bus, or nil.
func Hosts(port bus.Port, dir []bus.PanelInfo, own map[uint64]cockpit.HostState) (map[uint64]cockpit.HostState, Set) {
	states := map[uint64]cockpit.HostState{}
	for _, p := range dir {
		if !p.HasRole(cockpit.Role) {
			continue
		}
		if s, ok := cockpit.HostOf(port, p); ok {
			states[p.Instance] = s
		}
	}
	for id, s := range own {
		states[id] = s
	}
	set := Set{}
	for _, s := range states {
		for _, f := range s.Failed {
			st := bus.Status(f.Status)
			if st == bus.Normal { // a host that does not say which
				st = bus.FailureWarning
			}
			set[Target{bus.Addr(f.Addr), labels.Label(f.Label)}] = st
		}
	}
	return states, set
}

// SimPanel is the sim panel, the gateway's when its id is known (0: not),
// or false while no simulator is connected.
func SimPanel(dir []bus.PanelInfo, gateway uint64) (bus.PanelInfo, bool) {
	var sp bus.PanelInfo
	ok := false
	for _, p := range dir {
		if p.Desc != nil && p.HasRole("sim") && (!ok || p.Instance == gateway) {
			sp, ok = p, true
		}
	}
	return sp, ok
}

// Items lists what can be failed on the gateway now, and what is. engines is
// how many the aircraft has, when known.
func Items(port bus.Port, dir []bus.PanelInfo, sp bus.PanelInfo, set Set, engines int) []Item {
	var active labels.SimFailuresRec
	if s, ok := port.Latest(labels.SimFailures, sp.Addr); ok {
		active = labels.DecodeSimFailures(s.Rec)
	}
	var out []Item
	for _, s := range sensorItems {
		for _, p := range dir {
			if p.HasRole(s.role) && p.Instance == sp.Instance {
				it := s.Item
				it.ID = failID(p.Addr, 0)
				it.Failed = set.Has(Target{p.Addr, 0}) || set.Has(Target{p.Addr, it.Reads[0]})
				if p.Unit > 1 {
					it.Name += " " + strconv.Itoa(p.Unit)
				}
				out = append(out, it)
			}
		}
	}
	for _, it := range simItems {
		num, ok := labels.SimFailureByName(it.Kind)
		if !ok || !sp.Desc.HasCap(navbus.CapSimFailurePrefix+strings.ToLower(it.Kind)) {
			continue
		}
		n := uint8(1)
		if it.index > 0 { // an engine each
			n = uint8(max(1, min(4, engines)))
		}
		for i := uint8(0); i < n; i++ {
			e := it
			if it.index > 0 {
				e.index = i + 1
				if n > 1 {
					e.Name = fmt.Sprintf("%s %d", it.Name, i+1)
				}
			}
			e.ID = simID(e.Kind, e.index)
			e.Failed = active.Has(num, e.index)
			out = append(out, e)
		}
	}
	for _, l := range sp.Desc.Publishes {
		if l.Label == labels.NavReceiver {
			out = append(out, Item{ID: failID(sp.Addr, labels.NavReceiver), Group: "Radios", Name: "NAV receivers", Kind: KindNAV, Reason: "No NAV signal",
				Reads: []labels.Label{labels.NavReceiver}, Failed: set.Has(Target{sp.Addr, labels.NavReceiver})})
		}
	}
	return out
}

// Unit is a panel people look at.
type Unit struct {
	Addr   bus.Addr
	Type   string
	Name   string
	Uses   string   // "GPS 1, COM 1"
	Items  []string // what it reads, by Item.ID
	Failed bool     // the unit itself has failed
	Reason string   // what is wrong with what it reads
	// Hardware is a physical panel on USB.
	Hardware bool
}

// UnitOf is a panel as people see it, or false for one nobody looks at: the
// sensors, the cockpit profile, services.
func UnitOf(p bus.PanelInfo, st cockpit.HostState, prof cockpit.Profile, items []Item, set Set) (Unit, bool) {
	if p.Desc == nil || !p.Confirmed {
		return Unit{}, false
	}
	u := Unit{Addr: p.Addr, Type: p.Desc.Type, Failed: set.Has(Target{p.Addr, 0})}
	known := false
	for _, t := range st.Panels {
		if t.Type == p.Desc.Type {
			u.Name, known = t.Title, true
		}
	}
	info, have := panels.Lookup(p.Desc.Type)
	switch {
	case p.Desc.Kind == bus.KindHardwareNative || p.Desc.Kind == bus.KindHardwareCSV || p.Desc.Type == "adapter.realsimgear" || p.Desc.Type == "adapter.usbcontrol":
		u.Hardware = true
		if have {
			u.Name = info.ShortTitle()
		}
	case known:
	case have && info.User && info.Screen: // an older fshub, which does not list its panels
		u.Name = info.ShortTitle()
	default:
		return Unit{}, false
	}
	if u.Name == "" {
		u.Name = p.Short
	}
	var uses []string
	for _, fn := range avsys.Functions {
		if fn != avsys.APC && p.HasRole(avsys.Role(fn)) {
			uses = append(uses, avsys.Name(fn, avsys.Number(prof, p, fn)))
		}
	}
	u.Uses = strings.Join(uses, ", ")
	for _, it := range items {
		if !slices.ContainsFunc(it.Reads, func(l labels.Label) bool { return slices.Contains(p.Desc.Subscribes, l) }) {
			continue
		}
		u.Items = append(u.Items, it.ID)
		if it.Failed && u.Reason == "" {
			u.Reason = it.Reason
		}
	}
	return u, true
}

// Fail fails or restores an Item by its ID.
func Fail(ctx context.Context, port bus.Port, id string, failed bool) error {
	f := strings.Split(id, ":")
	if len(f) != 3 {
		return errors.New("unknown sensor " + id)
	}
	n, err := strconv.Atoi(f[2])
	if err != nil {
		return err
	}
	if f[0] == "sim" {
		num, ok := labels.SimFailureByName(f[1])
		if !ok {
			return errors.New("unknown failure " + f[1])
		}
		return failSim(ctx, port, labels.SimFailureCmd{Failure: num, Index: uint8(n), Failed: failed})
	}
	addr, err := strconv.Atoi(f[1])
	if err != nil {
		return err
	}
	st := bus.Normal
	if failed {
		st = bus.FailureWarning
	}
	return Force(ctx, port, Target{bus.Addr(addr), labels.Label(n)}, st)
}

// Force sets the status of a label a panel publishes, or of the whole panel.
// bus.Normal restores it.
func Force(ctx context.Context, port bus.Port, t Target, st bus.Status) error {
	return send(ctx, port, bus.To(t.Addr), labels.CmdFail, labels.FailCmd{Label: uint16(t.Label), Status: uint8(st)}.Append(nil))
}

func failSim(ctx context.Context, port bus.Port, f labels.SimFailureCmd) error {
	return send(ctx, port, bus.ToRole("sim"), labels.CmdSimFailure, f.Append(nil))
}

// RestoreAll restores every failure in set and every one the simulator
// reports, also those no screen has a button for.
func RestoreAll(ctx context.Context, port bus.Port, set Set) error {
	var errs []error
	for t := range set {
		errs = append(errs, Force(ctx, port, t, bus.Normal))
	}
	if sig, ok := port.Latest(labels.SimFailures, 0); ok {
		for _, f := range labels.DecodeSimFailures(sig.Rec).Active {
			f.Failed = false
			errs = append(errs, failSim(ctx, port, f))
		}
	}
	return errors.Join(errs...)
}

// send sends a command and turns a refusal into an error.
func send(ctx context.Context, port bus.Port, to bus.Selector, id labels.Cmd, rec []byte) error {
	r, err := port.Command(ctx, to, id, rec)
	if err == nil && r.Status != labels.StatusOK {
		err = errors.New(labels.CmdName(id) + " was refused")
		if len(r.Rec) > 0 {
			err = errors.New(string(r.Rec))
		}
	}
	return err
}
