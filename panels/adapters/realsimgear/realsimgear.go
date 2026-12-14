// Package realsimgear hosts RealSimGear hardware bezels. A bezel on USB
// becomes an adapter panel that drives a software navigator anywhere on the
// bus with KEY and KNOB commands, the way the panel's own face does.
//
// The protocol was observed on the user's own GNS530 gen4 by listening to
// its serial port (docs/realsimgear.md). It is plain text, one
// message per line: an identification line every 3 s, BTN_<name>=1/0 for a
// button press and release, and ENC_<name>_UP/_DN for one knob detent.
package realsimgear

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
)

// Type is the panel type name.
const Type = "adapter.realsimgear"

// VID is RealSimGear's USB vendor id.
const VID = "32B6"

// HoldTime is how long a key is held for its long-press action. It matches
// the GNS 530's face (panels/garmin/gns530/face.go).
const HoldTime = time.Second

// coalesce merges knob detents that arrive this close together into one
// KNOB command (docs/network-architecture.md, "Knob coalescing").
const coalesce = 30 * time.Millisecond

func init() {
	panels.Register(panels.Info{Type: Type, Title: "RealSimGear bezel", New: func(panels.Config) (bus.Panel, error) {
		return nil, errors.New("realsimgear: bezels are found on USB")
	}})
}

// ErrNotRealSimGear is returned when a port does not send a RealSimGear
// identification line.
var ErrNotRealSimGear = errors.New("realsimgear: no identification line")

// ErrUnknownModel is returned for a RealSimGear unit with no Model here.
var ErrUnknownModel = errors.New("realsimgear: unknown model")

// Ident is the identification line:
// \####RealSimGear#RealSimGear-GNS530#1#4.2.7-g4#0226140420#/
type Ident struct {
	Model    string // RealSimGear-GNS530
	Unit     int    // 1 or 2
	Firmware string
	Serial   string
}

// ParseIdent parses an identification line.
func ParseIdent(line string) (Ident, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, `\####`) || !strings.HasSuffix(line, "#/") {
		return Ident{}, false
	}
	f := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, `\####`), "#/"), "#")
	if len(f) < 5 || f[0] != "RealSimGear" {
		return Ident{}, false
	}
	unit, err := strconv.Atoi(f[2])
	if err != nil {
		unit = 1
	}
	return Ident{Model: f[1], Unit: unit, Firmware: f[3], Serial: f[4]}, true
}

// EventKind says what a line is.
type EventKind int

const (
	EvNone EventKind = iota
	EvIdent
	EvButton
	EvKnob
)

// Event is one parsed line.
type Event struct {
	Kind  EventKind
	Name  string // COM_FF, FMS_INNER
	Down  bool   // button pressed (false: released)
	Steps int    // knob: +1 clockwise, -1 anticlockwise
	Ident Ident
}

// Parse parses one line. Unknown lines give EvNone, so newer firmware with
// more messages still works.
func Parse(line string) Event {
	line = strings.TrimSpace(line)
	if id, ok := ParseIdent(line); ok {
		return Event{Kind: EvIdent, Ident: id}
	}
	if s, ok := strings.CutPrefix(line, "BTN_"); ok {
		name, v, ok := strings.Cut(s, "=")
		if !ok || name == "" || (v != "0" && v != "1") {
			return Event{}
		}
		return Event{Kind: EvButton, Name: name, Down: v == "1"}
	}
	if s, ok := strings.CutPrefix(line, "ENC_"); ok {
		if n, ok := strings.CutSuffix(s, "_UP"); ok && n != "" {
			return Event{Kind: EvKnob, Name: n, Steps: 1}
		}
		if n, ok := strings.CutSuffix(s, "_DN"); ok && n != "" {
			return Event{Kind: EvKnob, Name: n, Steps: -1}
		}
	}
	return Event{}
}

// Model maps one RealSimGear unit to the panel it drives.
type Model struct {
	// Cap is the capability the target panel must have: it says the panel
	// takes this key set.
	Cap string
	// Panel is the panel type the bezel drives. The host starts one when
	// the cockpit has no panel with Cap, so a bezel plugged in alone works.
	Panel string
	Keys  map[string]string // BTN name -> KEY name
	Knobs map[string]string // ENC name -> KNOB name
}

// Models are the units known, by the identification line's model field.
var Models = map[string]Model{
	"RealSimGear-GNS530": {
		Cap:   "keys.gns530",
		Panel: "garmin.gns530",
		Keys: map[string]string{
			"COM_FF": "COMFLIP", "NAV_FF": "VLOCFLIP",
			"NAV_COM_TOG": "LEFTPUSH", "FMS": "RIGHTPUSH",
			"ZOOM_UP": "RNGUP", "ZOOM_DN": "RNGDOWN",
			"DIRECT": "DIRECT", "MENU": "MENU", "CLR": "CLR", "ENT": "ENT",
			"CDI": "CDI", "OBS": "OBS", "MSG": "MSG", "FPL": "FPL", "VNAV": "VNAV", "PROC": "PROC",
		},
		Knobs: map[string]string{
			"COM_OUTER": "LeftOuter", "COM_INNER": "LeftInner",
			"FMS_OUTER": "RightOuter", "FMS_INNER": "RightInner",
		},
	},
}

// Bezel is a RealSimGear unit on the bus.
type Bezel struct {
	port  string
	rw    io.ReadWriteCloser
	r     *bufio.Reader
	id    Ident
	model Model
	log   *slog.Logger
	done  chan struct{}
	once  sync.Once
	out   chan command

	mu      sync.Mutex
	held    map[string]*keyHold
	pending map[string]int // knob -> detents not yet sent
	errAt   time.Time      // last command error logged
}

type keyHold struct {
	t    *time.Timer
	held bool // the hold was sent; the release sends nothing
}

type command struct {
	id  labels.Cmd
	rec []byte
}

// Open reads the identification line from an open port (the unit sends it
// every 3 s) and returns the bezel. It closes rw on error.
func Open(port string, rw io.ReadWriteCloser, wait time.Duration) (*Bezel, error) {
	r := bufio.NewReader(rw)
	ch := make(chan Ident, 1)
	go func() {
		defer close(ch)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if e := Parse(line); e.Kind == EvIdent {
				ch <- e.Ident
				return
			}
		}
	}()
	var id Ident
	select {
	case got, ok := <-ch:
		if !ok {
			rw.Close()
			return nil, ErrNotRealSimGear
		}
		id = got
	case <-time.After(wait):
		rw.Close()
		<-ch
		return nil, ErrNotRealSimGear
	}
	m, ok := Models[id.Model]
	if !ok {
		rw.Close()
		return nil, ErrUnknownModel
	}
	return &Bezel{port: port, rw: rw, r: r, id: id, model: m, log: slog.Default(),
		done: make(chan struct{}), out: make(chan command, 64),
		held: map[string]*keyHold{}, pending: map[string]int{}}, nil
}

// Ident returns the unit's identification.
func (b *Bezel) Ident() Ident { return b.id }

// Model returns the unit's model.
func (b *Bezel) Model() Model { return b.model }

// Descriptor implements bus.Panel.
func (b *Bezel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindAdapter)
	d.Impl = "RealSimGear " + b.id.Model + " " + b.id.Firmware + " SN " + b.id.Serial + " on " + b.port
	d.Roles = []string{"bezel"}
	return d
}

// Closed is closed when the unit's connection ends (unplugged).
func (b *Bezel) Closed() <-chan struct{} { return b.done }

// Run implements bus.Panel.
func (b *Bezel) Run(ctx context.Context, port bus.Port) error {
	defer b.once.Do(func() { close(b.done) })
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { <-ctx.Done(); b.rw.Close() }()
	go b.sender(ctx, port)
	for {
		line, err := b.r.ReadString('\n')
		if err != nil {
			return nil // unplugged or closed
		}
		b.handle(Parse(line))
	}
}

func (b *Bezel) handle(e Event) {
	switch e.Kind {
	case EvButton:
		key, ok := b.model.Keys[e.Name]
		if !ok {
			b.log.Debug("realsimgear: unmapped button", "button", e.Name)
			return
		}
		b.button(key, e.Down)
	case EvKnob:
		knob, ok := b.model.Knobs[e.Name]
		if !ok {
			b.log.Debug("realsimgear: unmapped knob", "knob", e.Name)
			return
		}
		b.knob(knob, e.Steps)
	}
}

// button sends KEY on release, or KEY with hold after HoldTime, so a long
// press does only its long-press action, as on the panel's face.
func (b *Bezel) button(key string, down bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.held[key]
	if down {
		if h != nil {
			return // a repeated press without a release
		}
		h = &keyHold{}
		h.t = time.AfterFunc(HoldTime, func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.held[key] == h {
				h.held = true
				b.queue(labels.CmdKey, labels.TextCmd{Text: key, Flag: true}.Append(nil))
			}
		})
		b.held[key] = h
		return
	}
	if h == nil {
		return // released before we saw the press (opened mid-press)
	}
	h.t.Stop()
	delete(b.held, key)
	if !h.held {
		b.queue(labels.CmdKey, labels.TextCmd{Text: key}.Append(nil))
	}
}

func (b *Bezel) knob(knob string, steps int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, waiting := b.pending[knob]
	b.pending[knob] = n + steps
	if waiting {
		return
	}
	time.AfterFunc(coalesce, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		n := b.pending[knob]
		delete(b.pending, knob)
		if n != 0 {
			b.queue(labels.CmdKnob, labels.PointerCmd{Name: knob, N: int16(n)}.Append(nil))
		}
	})
}

// queue adds a command; b.mu is held. Commands go out in order on one
// goroutine, so a key press is never overtaken by the next one.
func (b *Bezel) queue(id labels.Cmd, rec []byte) {
	select {
	case b.out <- command{id, rec}:
	default:
		b.log.Warn("realsimgear: command queue full, input dropped")
	}
}

func (b *Bezel) sender(ctx context.Context, port bus.Port) {
	for {
		var c command
		select {
		case <-ctx.Done():
			return
		case c = <-b.out:
		}
		to, ok := b.target(port.Directory())
		if !ok {
			b.fail("realsimgear: no navigator for this bezel", errors.New("no panel with "+b.model.Cap))
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := port.Command(cctx, bus.To(to), c.id, c.rec)
		cancel()
		if err != nil {
			b.fail("realsimgear: navigator command", err)
		}
	}
}

// fail logs a command error at most every 10 s: a bezel turned with no
// navigator running would otherwise fill the log.
func (b *Bezel) fail(msg string, err error) {
	b.mu.Lock()
	quiet := time.Since(b.errAt) < 10*time.Second
	if !quiet {
		b.errAt = time.Now()
	}
	b.mu.Unlock()
	if !quiet {
		b.log.Warn(msg, "model", b.id.Model, "port", b.port, "error", err)
	}
}

// target picks the panel the bezel drives: one with the model's capability
// that takes KEY, the one whose unit number matches the bezel's (GNS#1 for
// unit 1), else the lowest unit. It is chosen per command, so the bezel
// follows the navigator when it moves to another host.
func (b *Bezel) target(dir bus.Directory) (bus.Addr, bool) {
	var best bus.PanelInfo
	found := false
	for _, p := range dir.List() {
		if p.Desc == nil || !p.Desc.HasCap(b.model.Cap) || !p.Desc.AcceptsCmd(labels.CmdKey) {
			continue
		}
		if p.Unit == b.id.Unit {
			return p.Addr, true
		}
		if !found || p.Unit < best.Unit || p.Unit == best.Unit && p.Addr < best.Addr {
			best, found = p, true
		}
	}
	return best.Addr, found
}
