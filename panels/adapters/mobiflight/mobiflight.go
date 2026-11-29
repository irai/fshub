// Package mobiflight hosts MobiFlight-flashed boards (Arduino, Pico) on an
// fshub host, in place of the Windows-only MobiFlight Connector: it reads
// the board's devices and turns button and encoder events into SIM_*
// commands, as listed in a mapping file. Mapping needs a file, so this is
// the one adapter that is not zero-config; boards are named explicitly
// (fshub -mobiflight COM5) so the CSV panel scanner leaves their port
// alone.
//
// Protocol facts come from the MobiFlight firmware source
// (MobiFlight/MobiFlight-FirmwareSource: commandmessenger.h, Button.cpp,
// Encoder.cpp, Config.cpp). The separators are the CmdMessenger library
// defaults (',' between fields, ';' after a command, '/' escape), which
// the firmware does not override. Not yet tested against a real board.
package mobiflight

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/simcalc"
)

// Type is the panel type name.
const Type = "adapter.mobiflight"

// MobiFlight command numbers (firmware commandmessenger.h).
const (
	CmdEncoderChange = 6
	CmdButtonChange  = 7
	CmdGetInfo       = 9
	CmdInfo          = 10
	CmdGetConfig     = 12
)

// Button events (MFButton.h) and encoder events (MFEncoder.h).
const (
	BtnPress   = 0
	BtnRelease = 1
	EncLeft    = 0
	EncLeftF   = 1
	EncRight   = 2
	EncRightF  = 3
)

// Device types in the board config (config.h).
const (
	DevButton        = 1
	DevEncoderSingle = 2
	DevOutput        = 3
	DevEncoder       = 8
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "MobiFlight board", New: func(panels.Config) (bus.Panel, error) {
		return nil, errors.New("mobiflight: boards are added with -mobiflight <port>")
	}})
}

// ---- CmdMessenger framing ----

const (
	fieldSep = ','
	cmdSep   = ';'
	escape   = '/'
)

// Encode builds one command: id, then args, escaped.
func Encode(id int, args ...string) []byte {
	b := []byte(strconv.Itoa(id))
	for _, a := range args {
		b = append(b, fieldSep)
		for i := 0; i < len(a); i++ {
			if c := a[i]; c == fieldSep || c == cmdSep || c == escape {
				b = append(b, escape)
			}
			b = append(b, a[i])
		}
	}
	return append(b, cmdSep)
}

// Reader splits a stream into commands.
type Reader struct{ r *bufio.Reader }

// NewReader reads commands from r.
func NewReader(r io.Reader) *Reader { return &Reader{bufio.NewReader(r)} }

// Next returns the next command's id and arguments.
func (r *Reader) Next() (int, []string, error) {
	var fields []string
	var cur []byte
	for {
		c, err := r.r.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		switch c {
		case escape:
			n, err := r.r.ReadByte()
			if err != nil {
				return 0, nil, err
			}
			cur = append(cur, n)
		case fieldSep:
			fields = append(fields, string(cur))
			cur = cur[:0]
		case cmdSep:
			fields = append(fields, string(cur))
			id, err := strconv.Atoi(strings.TrimSpace(fields[0]))
			if err != nil {
				fields, cur = nil, cur[:0]
				continue // noise (e.g. a reset banner): resync on the next ';'
			}
			return id, fields[1:], nil
		case '\r', '\n':
		default:
			cur = append(cur, c)
		}
	}
}

// Device is one input or output in the board config.
type Device struct {
	Type int
	Pins []int
	Name string
}

// ParseConfig parses the board config ("1.5.Btn AP:8.2.3.0.HDG:").
func ParseConfig(s string) []Device {
	var out []Device
	for _, e := range strings.Split(s, ":") {
		if e == "" {
			continue
		}
		parts := strings.Split(e, ".")
		t, err := strconv.Atoi(parts[0])
		if err != nil || t == 0 {
			break
		}
		d := Device{Type: t, Name: parts[len(parts)-1]}
		for _, p := range parts[1 : len(parts)-1] {
			n, _ := strconv.Atoi(p)
			d.Pins = append(d.Pins, n)
		}
		out = append(out, d)
	}
	return out
}

// ---- mapping ----

// Action is a sim command: {"set": "AP_MASTER", "value": 1},
// {"inc": "HEADING_BUG", "value": -1}, or gauge calculator code for
// controls SIM_SET can't reach, such as {"calc": "(>H:AS530_ENT_Push)"}
// (MSFS with the fshub bridge only).
type Action struct {
	Set   string  `json:"set,omitempty"`
	Inc   string  `json:"inc,omitempty"`
	Index uint8   `json:"index,omitempty"`
	Value float32 `json:"value"`
	Calc  string  `json:"calc,omitempty"`
}

// ButtonMap maps a button's press and release.
type ButtonMap struct {
	Press   *Action `json:"press,omitempty"`
	Release *Action `json:"release,omitempty"`
}

// EncoderMap maps an encoder to steps of a sim variable; fast turns send
// Fast steps (default 5). Or it maps each direction to calculator code,
// {"calc_inc": "(>H:AS530_RightLargeKnob_Right)", "calc_dec": ...}, which a
// fast turn runs FastRepeat times (default 5).
type EncoderMap struct {
	Inc        string  `json:"inc,omitempty"`
	Index      uint8   `json:"index,omitempty"`
	Step       float32 `json:"step,omitempty"`
	Fast       float32 `json:"fast,omitempty"`
	CalcInc    string  `json:"calc_inc,omitempty"`
	CalcDec    string  `json:"calc_dec,omitempty"`
	FastRepeat int     `json:"fast_repeat,omitempty"`
}

// Mapping is the mobiflight.json file: devices by name ("Btn AP"), or by
// board serial and name ("SN-ABC/Btn AP") when two boards share names.
type Mapping struct {
	Buttons  map[string]ButtonMap  `json:"buttons"`
	Encoders map[string]EncoderMap `json:"encoders"`
}

// LoadMapping reads a mapping file.
func LoadMapping(path string) (Mapping, error) {
	var m Mapping
	b, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(b, &m)
	return m, err
}

// ---- the board as a panel ----

// Board is a MobiFlight board on the bus.
type Board struct {
	port    string
	rw      io.ReadWriteCloser
	mapping Mapping
	log     *slog.Logger
	// ctl makes the board a unit of the systems its mapping writes to
	// (panels/avsys)
	ctl *avsys.Controls

	done    chan struct{}
	once    sync.Once
	mu      sync.Mutex
	serial  string
	name    string
	devices []Device
}

// NewBoard wraps an open serial connection to a board.
func NewBoard(port string, rw io.ReadWriteCloser, m Mapping) *Board {
	var vars []string
	for _, b := range m.Buttons {
		for _, a := range []*Action{b.Press, b.Release} {
			if a != nil {
				vars = append(vars, a.Set, a.Inc)
			}
		}
	}
	for _, e := range m.Encoders {
		vars = append(vars, e.Inc)
	}
	return &Board{port: port, rw: rw, mapping: m, log: slog.Default(), done: make(chan struct{}),
		ctl: avsys.NewControls("mobiflight", avsys.FunctionsOf(vars...)...)}
}

// Descriptor implements bus.Panel.
func (b *Board) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindAdapter)
	b.mu.Lock()
	d.Impl = "MobiFlight " + b.name + " " + b.serial + " on " + b.port
	b.mu.Unlock()
	d.Roles = []string{"mobiflight"}
	b.ctl.Describe(&d)
	return d
}

// Devices returns the board's devices (after Run read the config).
func (b *Board) Devices() []Device {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Device(nil), b.devices...)
}

// Run implements bus.Panel.
func (b *Board) Run(ctx context.Context, port bus.Port) error {
	defer b.once.Do(func() { close(b.done) })
	go func() { <-ctx.Done(); b.rw.Close() }()
	b.ctl.Start(ctx, port)
	b.rw.Write(append(Encode(CmdGetInfo), Encode(CmdGetConfig)...))
	r := NewReader(b.rw)
	gotInfo := false
	for {
		id, args, err := r.Next()
		if err != nil {
			return nil
		}
		switch id {
		case CmdInfo:
			b.mu.Lock()
			if !gotInfo && len(args) >= 3 {
				// reply to GetInfo: type, name, serial, version, core version
				b.name, b.serial = args[1], args[2]
				gotInfo = true
			} else if len(args) >= 1 {
				// reply to GetConfig: the config string (may have been split)
				b.devices = ParseConfig(strings.Join(args, ","))
			}
			b.mu.Unlock()
		case CmdButtonChange:
			if len(args) >= 2 {
				ev, _ := strconv.Atoi(args[1])
				b.button(ctx, port, args[0], ev)
			}
		case CmdEncoderChange:
			if len(args) >= 2 {
				ev, _ := strconv.Atoi(args[1])
				b.encoder(ctx, port, args[0], ev)
			}
		}
	}
}

func (b *Board) key(name string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return []string{b.serial + "/" + name, name}
}

func (b *Board) button(ctx context.Context, port bus.Port, name string, ev int) {
	for _, k := range b.key(name) {
		if m, ok := b.mapping.Buttons[k]; ok {
			a := m.Press
			if ev == BtnRelease {
				a = m.Release
			}
			if a != nil {
				b.send(ctx, port, *a)
			}
			return
		}
	}
}

func (b *Board) encoder(ctx context.Context, port bus.Port, name string, ev int) {
	for _, k := range b.key(name) {
		m, ok := b.mapping.Encoders[k]
		if !ok {
			continue
		}
		if m.CalcInc != "" || m.CalcDec != "" {
			b.calc(ctx, port, encoderCalc(m, ev))
			return
		}
		step := m.Step
		if step == 0 {
			step = 1
		}
		fast := m.Fast
		if fast == 0 {
			fast = 5 * step
		}
		v := map[int]float32{EncLeft: -step, EncLeftF: -fast, EncRight: step, EncRightF: fast}[ev]
		b.send(ctx, port, Action{Inc: m.Inc, Index: m.Index, Value: v})
		return
	}
}

// encoderCalc is the calculator code for one encoder event: the direction's
// code, repeated for a fast turn.
func encoderCalc(m EncoderMap, ev int) []string {
	code := m.CalcInc
	if ev == EncLeft || ev == EncLeftF {
		code = m.CalcDec
	}
	if code == "" {
		return nil
	}
	n := 1
	if ev == EncLeftF || ev == EncRightF {
		n = m.FastRepeat
		if n <= 0 {
			n = 5
		}
	}
	codes := make([]string, n)
	for i := range codes {
		codes[i] = code
	}
	return codes
}

// calc runs calculator code through the sim panel (panels/simcalc).
func (b *Board) calc(ctx context.Context, port bus.Port, codes []string) {
	if len(codes) == 0 {
		return
	}
	go func() {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := simcalc.Exec(cctx, port, codes...); err != nil {
			b.log.Error("mobiflight: calculator code", "code", codes[0], "error", err)
		}
	}()
}

func (b *Board) send(ctx context.Context, port bus.Port, a Action) {
	if a.Calc != "" {
		b.calc(ctx, port, []string{a.Calc})
		return
	}
	name, id := a.Set, labels.CmdSimSet
	if a.Inc != "" {
		name, id = a.Inc, labels.CmdSimInc
	}
	num, ok := labels.SimVarByName(strings.ToUpper(name))
	if !ok {
		b.log.Error("mobiflight: unknown sim variable in mapping", "var", name)
		return
	}
	rec := labels.SimSetCmd{Var: num, Index: a.Index, Value: a.Value}.Append(nil)
	if b.ctl.Take(id, rec) {
		return // a change to one of the board's systems
	}
	go func() {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if _, err := port.Command(cctx, bus.ToRole("sim"), id, rec); err != nil {
			b.log.Error("mobiflight: simulator command", "var", name, "error", err)
		}
	}()
}

// Controls returns the board's units of the systems its mapping writes to.
func (b *Board) Controls() *avsys.Controls { return b.ctl }

// Closed is closed when the board's connection ends (unplugged).
func (b *Board) Closed() <-chan struct{} { return b.done }
