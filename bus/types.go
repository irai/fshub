// Package bus is the host side of fsbus: an instance that joins the
// cockpit network, hosts panels, and carries their signals, commands and
// objects. See docs/network-architecture.md.
//
// Every panel, whatever it is (software, Pico, adapter, the sim
// connection), implements Panel and reaches everything else only through
// its Port.
package bus

import (
	"context"
	"errors"
	"hash/fnv"
	"image"
	"slices"
	"strconv"
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Addr is a panel address on the bus (1-254).
type Addr uint8

// Status is the validity of a signal (ARINC 429 SSM style).
type Status = codec.Status

// Re-exported statuses.
const (
	Normal         = codec.Normal
	NoComputedData = codec.NoComputedData
	FunctionalTest = codec.FunctionalTest
	FailureWarning = codec.FailureWarning
)

// Errors.
var (
	ErrNoTarget    = errors.New("bus: no panel for command target")
	ErrUnsupported = errors.New("bus: target does not accept this command")
	ErrTimeout     = errors.New("bus: command not acknowledged")
	ErrNotReady    = errors.New("bus: panel has no address yet")
	ErrClosed      = errors.New("bus: instance closed")
	// ErrTooLarge is a command record over codec.MaxRecord bytes: put data
	// that large in an object instead.
	ErrTooLarge = errors.New("bus: command record too large")
)

// Panel is any device on the bus.
type Panel interface {
	Descriptor() Descriptor
	// Run connects the panel to the bus through port and returns when ctx
	// ends. It is started once the panel has an address.
	Run(ctx context.Context, port Port) error
}

// Optional panel interfaces, found by type assertion.
type (
	// Screen is a panel with a display.
	Screen interface {
		Draw() image.Image
	}
	// Input is a panel that takes pilot input from a front end.
	Input interface {
		Key(name string, hold bool)
		Knob(name string, n int)
		Touch(x, y int)
		Drag(x, y, dx, dy int)
	}
	// Holder is an Input whose screen tells a touch held in place from a
	// tap (a touch and hold). TouchHold comes after the Touch at the same
	// point, while the finger is still down and has not moved.
	Holder interface {
		TouchHold(x, y int)
	}
	// Speaker is a panel with sounds (the GDU 1210's aural alerts) for
	// whatever shows it to play: its window and its browser page. Sounds
	// returns those after seq and the last one's number.
	Speaker interface {
		Sounds(after int) (seq int, msgs []Sound)
	}
)

// Sound is one voice message or tone a panel asks to be played. Seq numbers
// a panel's sounds from 1 up.
type Sound struct {
	Seq  int    `json:"seq"`
	Text string `json:"text,omitempty"` // spoken
	Tone bool   `json:"tone,omitempty"` // an alert tone
}

// TouchHoldTime is how long a touch stays in place to be a touch and hold.
const TouchHoldTime = 700 * time.Millisecond

// Kind says how a panel is implemented.
type Kind uint8

const (
	KindSoftware Kind = iota + 1
	KindHardwareNative
	KindHardwareCSV
	KindAdapter
	KindSim
)

func (k Kind) String() string {
	switch k {
	case KindSoftware:
		return "software"
	case KindHardwareNative:
		return "hardware"
	case KindHardwareCSV:
		return "hardware-csv"
	case KindAdapter:
		return "adapter"
	case KindSim:
		return "sim"
	}
	return "unknown"
}

// LabelRate is a label a panel publishes and its maximum rate.
type LabelRate struct {
	Label labels.Label
	MaxHz float32
}

// ObjectSchema is an object type a panel owns and the schema versions it
// can serve.
type ObjectSchema struct {
	Name     string
	Min, Max uint16
}

// Descriptor is a panel's self-description, published to every instance.
type Descriptor struct {
	Type       string // stable dotted name, e.g. garmin.gtn625
	TypeCode   labels.TypeCode
	Short      string // GTN
	Unit       int    // set by the instance
	Kind       Kind
	Impl       string // implementation and version
	ProtoMajor uint8
	ProtoMinor uint16
	Roles      []string
	Publishes  []LabelRate
	Subscribes []labels.Label
	Accepts    []labels.Cmd
	Owns       []ObjectSchema
	Caps       []string
}

// NewDescriptor fills the type fields from the registry.
func NewDescriptor(typeName string, kind Kind) Descriptor {
	d := Descriptor{Type: typeName, Kind: kind, ProtoMajor: codec.ProtoMajor, ProtoMinor: codec.ProtoMinor}
	if t, ok := labels.TypeByName(typeName); ok {
		d.TypeCode, d.Short = t.Code, t.Short
	}
	return d
}

// Name is the panel name shown to people: GTN#1.
func (d Descriptor) Name() string { return d.Short + "#" + strconv.Itoa(d.Unit) }

// HasRole reports whether the panel has role r.
func (d *Descriptor) HasRole(r string) bool { return slices.Contains(d.Roles, r) }

// HasCap reports whether the panel has capability c.
func (d *Descriptor) HasCap(c string) bool { return slices.Contains(d.Caps, c) }

// AcceptsCmd reports whether the panel serves command c.
// FAIL and PANEL_SETUP are served by the instance for every panel.
func (d *Descriptor) AcceptsCmd(c labels.Cmd) bool {
	if c == labels.CmdFail || c == labels.CmdPanelSetup {
		return true
	}
	for _, a := range d.Accepts {
		if a == c {
			return true
		}
	}
	return false
}

const (
	dTagFixed     = 1
	dTagType      = 2
	dTagShort     = 3
	dTagImpl      = 4
	dTagRole      = 5
	dTagPublishes = 6
	dTagSubscribe = 7
	dTagAccepts   = 8
	dTagOwns      = 9
	dTagCap       = 10
)

// Encode returns the descriptor's wire form (a record list).
func (d *Descriptor) Encode() []byte {
	var b []byte
	w := codec.Writer{}
	w.U16(uint16(d.TypeCode))
	w.U8(uint8(d.Unit))
	w.U8(uint8(d.Kind))
	w.U8(d.ProtoMajor)
	w.U16(d.ProtoMinor)
	b = codec.AppendRecord(b, dTagFixed, w.B)
	b = codec.AppendRecord(b, dTagType, []byte(d.Type))
	b = codec.AppendRecord(b, dTagShort, []byte(d.Short))
	b = codec.AppendRecord(b, dTagImpl, []byte(d.Impl))
	for _, r := range d.Roles {
		b = codec.AppendRecord(b, dTagRole, []byte(r))
	}
	for _, p := range d.Publishes {
		w := codec.Writer{}
		w.U16(uint16(p.Label))
		w.F32(p.MaxHz)
		b = codec.AppendRecord(b, dTagPublishes, w.B)
	}
	for _, l := range d.Subscribes {
		w := codec.Writer{}
		w.U16(uint16(l))
		b = codec.AppendRecord(b, dTagSubscribe, w.B)
	}
	for _, c := range d.Accepts {
		w := codec.Writer{}
		w.U16(uint16(c))
		b = codec.AppendRecord(b, dTagAccepts, w.B)
	}
	for _, o := range d.Owns {
		w := codec.Writer{}
		w.Str(o.Name)
		w.U16(o.Min)
		w.U16(o.Max)
		b = codec.AppendRecord(b, dTagOwns, w.B)
	}
	for _, c := range d.Caps {
		b = codec.AppendRecord(b, dTagCap, []byte(c))
	}
	return b
}

// DecodeDescriptor decodes a descriptor, skipping unknown records.
func DecodeDescriptor(b []byte) (d Descriptor, err error) {
	for len(b) > 0 {
		tag, v, rest, err := codec.NextRecord(b)
		if err != nil {
			return d, err
		}
		b = rest
		r := codec.NewReader(v)
		switch tag {
		case dTagFixed:
			d.TypeCode = labels.TypeCode(r.U16())
			d.Unit = int(r.U8())
			d.Kind = Kind(r.U8())
			d.ProtoMajor = r.U8()
			d.ProtoMinor = r.U16()
		case dTagType:
			d.Type = string(v)
		case dTagShort:
			d.Short = string(v)
		case dTagImpl:
			d.Impl = string(v)
		case dTagRole:
			d.Roles = append(d.Roles, string(v))
		case dTagPublishes:
			d.Publishes = append(d.Publishes, LabelRate{labels.Label(r.U16()), r.F32()})
		case dTagSubscribe:
			d.Subscribes = append(d.Subscribes, labels.Label(r.U16()))
		case dTagAccepts:
			d.Accepts = append(d.Accepts, labels.Cmd(r.U16()))
		case dTagOwns:
			d.Owns = append(d.Owns, ObjectSchema{r.Str(), r.U16(), r.U16()})
		case dTagCap:
			d.Caps = append(d.Caps, string(v))
		}
	}
	return d, nil
}

// Hash is the descriptor's content hash, carried in heartbeats.
func (d *Descriptor) Hash() uint64 {
	h := fnv.New64a()
	h.Write(d.Encode())
	return h.Sum64()
}

// PanelInfo is a directory entry: a panel somewhere in the cockpit.
type PanelInfo struct {
	Addr      Addr
	Instance  uint64
	Host      string
	TypeCode  labels.TypeCode
	Short     string
	Unit      int
	Confirmed bool
	Local     bool
	Desc      *Descriptor // nil until fetched
	DescHash  uint64
}

// Name is the panel name: GTN#1.
func (p PanelInfo) Name() string { return p.Short + "#" + strconv.Itoa(p.Unit) }

// HasRole reports whether the panel's descriptor lists role r.
func (p PanelInfo) HasRole(r string) bool { return p.Desc != nil && p.Desc.HasRole(r) }

// Signal is a received label value.
type Signal struct {
	Label  labels.Label
	Src    Addr
	Status Status
	Rec    []byte // the label's TagValue record
	Body   []byte // all records of the frame
	At     time.Time
	Seq    uint16
}

// Items returns the frame's repeated TagItem records.
func (s Signal) Items() [][]byte {
	var out [][]byte
	b := s.Body
	for len(b) > 0 {
		tag, v, rest, err := codec.NextRecord(b)
		if err != nil {
			break
		}
		if tag == labels.TagItem {
			out = append(out, v)
		}
		b = rest
	}
	return out
}

// Cmd is a received command.
type Cmd struct {
	ID       labels.Cmd
	From     Addr
	To       Addr
	Rec      []byte
	Instance uint64 // sender's instance
}

// Result is a command's outcome.
type Result struct {
	Status uint8 // labels.Status*
	Rec    []byte
}

// OK is a successful result with no data.
var OK = Result{Status: labels.StatusOK}

// Selector picks a command target: an address, or the first panel with a
// role (ordered by unit, then address).
type Selector struct {
	Addr Addr
	Role string
}

// To selects a panel by address.
func To(a Addr) Selector { return Selector{Addr: a} }

// ToRole selects a panel by role.
func ToRole(r string) Selector { return Selector{Role: r} }

// Version orders object versions: Lamport counter, then owner instance.
type Version struct {
	Lamport  uint64
	Instance uint64
}

// Newer reports whether v is newer than o.
func (v Version) Newer(o Version) bool {
	if v.Lamport != o.Lamport {
		return v.Lamport > o.Lamport
	}
	return v.Instance > o.Instance
}

// Object is a fetched or owned object.
type Object struct {
	Owner   Addr
	Name    string
	Version Version
	Schema  uint16
	Lossy   bool // served downgraded: the owner's version holds more
	Data    []byte
}

// Downgrader converts data to an older schema. ok=false if it can't.
type Downgrader func(data []byte, from, to uint16) (out []byte, lossy, ok bool)

// Port is a panel's only connection to the rest of the cockpit.
type Port interface {
	// Addr is the panel's current bus address.
	Addr() Addr
	// Descriptor is the panel's descriptor with its unit filled in.
	Descriptor() Descriptor
	// Publish sets the latest value of a label. The bus sends it by the
	// label's rules (on change, max/min rate, demand).
	Publish(l labels.Label, st Status, rec []byte, items ...[]byte)
	// Subscribe declares interest in labels (published in heartbeats so
	// producers send them) and returns a channel of updates. The channel
	// drops the oldest value when full.
	Subscribe(ls ...labels.Label) <-chan Signal
	// Latest returns the newest value of l from src (0 = any source).
	Latest(l labels.Label, src Addr) (Signal, bool)
	// Command sends a command and waits for its result.
	Command(ctx context.Context, to Selector, id labels.Cmd, rec []byte) (Result, error)
	// Serve registers a command handler. Handlers run on their own
	// goroutine.
	Serve(id labels.Cmd, fn func(Cmd) Result)
	// Objects is the panel's object store.
	Objects() Objects
	// Directory lists every panel in the cockpit.
	Directory() Directory
}

// DemandPort is implemented by the Ports of package bus, found by type
// assertion. Wanted reports whether any other panel, on this instance or
// another, subscribes to a label. A producer that pays to make a label
// (the sim panel asks the simulator for it) uses it to make only what is
// used.
type DemandPort interface {
	Wanted(l labels.Label) bool
}

// Objects is a panel's view of versioned objects.
type Objects interface {
	// Put stores a new version of an object this panel owns and announces it.
	Put(name string, schema uint16, data []byte)
	// Own returns this panel's own copy.
	Own(name string) (Object, bool)
	// Get returns the newest known copy owned by owner. The copies of a
	// panel that left the bus are forgotten.
	Get(owner Addr, name string) (Object, bool)
	// Watch calls fn with every newer version of name from other panels on
	// the bus, fetched in a schema this panel understands (<= maxSchema). fn
	// can get a version it has had: after the owner's host was away.
	Watch(name string, maxSchema uint16, fn func(Object))
	// SetDowngrader lets the owner serve older readers.
	SetDowngrader(name string, fn Downgrader)
	// Fetch fetches an object from its owner now (bypassing announces).
	Fetch(ctx context.Context, owner Addr, name string, maxSchema uint16) (Object, error)
}

// Directory is the cockpit's panel list.
type Directory interface {
	List() []PanelInfo
	Get(a Addr) (PanelInfo, bool)
	ByRole(role string) []PanelInfo
	// Watch calls fn after any change (a panel added, removed or described).
	Watch(fn func())
}
