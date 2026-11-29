package navbus

import (
	"context"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
)

// SimQueue is a navigator's way to the simulator's radios, transponder and
// other variables: the panel's avsys.Controls. A variable of a system the
// navigator is a unit of (Functions) becomes a change to that system's
// shared state, which reaches the simulator through the system's primary.
// Any other variable goes to the sim panel as a SIM_* command, in order, on
// one goroutine, without blocking the caller.
type SimQueue struct {
	// Name prefixes log messages ("gtn635").
	Name string
	// Functions are the functions the panel is a unit of (avsys.COM,
	// avsys.XPDR). Set before the first use.
	Functions []string

	once sync.Once
	c    *avsys.Controls
}

// Controls returns the panel's controls.
func (s *SimQueue) Controls() *avsys.Controls {
	s.once.Do(func() { s.c = avsys.NewControls(s.Name, s.Functions...) })
	return s.c
}

// Describe adds the roles and labels of the panel's units to its
// descriptor.
func (s *SimQueue) Describe(d *bus.Descriptor) { s.Controls().Describe(d) }

// Start connects the queue to the bus; commands before Start are dropped.
func (s *SimQueue) Start(ctx context.Context, port bus.Port) { s.Controls().Start(ctx, port) }

// Send queues a command for the sim panel.
func (s *SimQueue) Send(id labels.Cmd, rec []byte) { s.Controls().Send(id, rec) }

// Set sets simulator variable name (index 1) to v.
func (s *SimQueue) Set(name string, v float32) { s.SetAt(name, 1, v) }

// SetAt sets simulator variable name at index (COM 2: 2) to v.
func (s *SimQueue) SetAt(name string, index int, v float32) { s.Controls().Set(name, index, v) }

// SetString sets a string simulator variable (index 1).
func (s *SimQueue) SetString(name, v string) { s.Controls().SetString(name, 1, v) }

// Inc steps simulator variable name n times (negative: down).
func (s *SimQueue) Inc(name string, n int) { s.IncAt(name, 1, n) }

// IncAt steps simulator variable name at index n times (negative: down).
func (s *SimQueue) IncAt(name string, index, n int) { s.Controls().Inc(name, index, n) }

// COM1 drives a COM radio for a navigator with one (GNC 355, GTN 635). The
// navigator is a unit of a COM system (panels/avsys): COM 1 unless the
// cockpit profile sets another, as in a single installation; a second
// navigator is often wired to COM 2. Flip-flop and standby tuning change
// the system's state, and Tick returns it, so every unit of the system
// shows the same frequencies and the system's primary sets the simulator.
//
// With a gateway from before COM systems, or a SimQueue with no COM unit,
// the changes go out as SIM_* commands and Tick reads the ComNav label.
type COM1 struct {
	Sim  *SimQueue
	tune tuner

	mu  sync.Mutex
	idx int // 1 or 2, from the profile at each Tick
}

func (c *COM1) index() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.idx == 0 {
		return 1
	}
	return c.idx
}

// Swap flip-flops the simulator's COM radio.
func (c *COM1) Swap() { c.Sim.SetAt("COM_RADIO_STANDBY_SWAP", c.index(), 1) }

// SetStandby tunes the COM standby: set directly (COM_RADIO_STANDBY_SET,
// any channel spacing). When the change goes out as a SIM_* command,
// stepping is the fallback for a gateway or simulator that does not take
// it.
func (c *COM1) SetStandby(khz int) {
	c.Sim.SetAt("COM_RADIO_STANDBY_SET", c.index(), float32(khz))
	if _, ok := c.Sim.Controls().Com(); !ok {
		c.tune.setAfter(khz, time.Now().Add(tunerGrace))
	}
}

// Tick reads the simulator's COM radio from the ComNav label, in kHz (0
// unknown), and steps the standby towards a frequency the pilot set.
func (c *COM1) Tick(port bus.Port) (active, standby int, ok bool) {
	idx := avsys.NumberOf(cockpit.Current(port), port.Descriptor().Name(), avsys.COM)
	c.mu.Lock()
	c.idx = idx
	c.mu.Unlock()
	if r, ok := c.Sim.Controls().Com(); ok {
		// the system's state: what every unit of this COM system shows
		return r.Active, r.Standby, r.Active != 0
	}
	s, ok := port.Latest(labels.ComNav, 0)
	if !ok {
		return 0, 0, false
	}
	r := labels.DecodeComNav(s.Rec)
	if idx == 2 {
		active, standby = ParseKHz(r.Com2A), ParseKHz(r.Com2S)
	} else {
		active, standby = ParseKHz(r.Com1A), ParseKHz(r.Com1S)
	}
	c.tune.tick(time.Now(), standby, func(name string, n int) { c.Sim.IncAt(name, idx, n) }, c.Sim.Name)
	return active, standby, true
}

// ParseKHz reads a simulator frequency string ("122.750") as kHz.
func ParseKHz(s string) int {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return int(math.Round(v * 1000))
}

// tuner moves the simulator's COM 1 standby to the frequency the pilot set.
// The simulators only step the frequency (whole MHz and fraction events, as
// the GNS panel uses), so it sends the steps from the standby the simulator
// reports, waits for the simulator to catch up, and corrects. Fraction steps
// are counted as 25 kHz; with 8.33 kHz spacing the correction converges in
// a few rounds.
type tuner struct {
	mu     sync.Mutex
	target int       // kHz, 0 none
	wait   time.Time // steps sent: wait for the simulator before more
	tries  int
}

// tunerWait is how long the simulator gets to apply a round of steps.
const tunerWait = 600 * time.Millisecond

// tunerTries bounds the rounds for one target.
const tunerTries = 6

// tunerGrace is how long a direct set gets before the tuner steps.
const tunerGrace = 1500 * time.Millisecond

func (t *tuner) set(khz int) { t.setAfter(khz, time.Time{}) }

// setAfter takes a target but sends no steps before at: the simulator
// gets time to take a direct set first.
func (t *tuner) setAfter(khz int, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.target, t.tries, t.wait = khz, 0, at
}

// tick sends the steps that take the simulator's standby (khz, 0 unknown)
// to the target; inc(name, n) steps a simulator variable n times.
func (t *tuner) tick(now time.Time, khz int, inc func(name string, n int), logName string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.target == 0 || khz == 0 || now.Before(t.wait) {
		return
	}
	if khz == t.target || t.tries >= tunerTries {
		if khz != t.target {
			slog.Warn(logName+": simulator COM standby did not follow", "want", t.target, "have", khz)
		}
		t.target = 0
		return
	}
	t.tries++
	whole, fract := tuneSteps(khz, t.target)
	if whole != 0 {
		inc("COM_RADIO_FREQ_WHOLE", whole)
	}
	if fract != 0 {
		inc("COM_RADIO_FREQ_FRACT", fract)
	}
	t.wait = now.Add(tunerWait)
}

// tuneSteps is how many whole MHz and 25 kHz fraction steps go from one
// frequency to another. The fraction wraps within the MHz in both
// simulators, so the two are independent; each takes the shorter way round.
func tuneSteps(from, to int) (whole, fract int) {
	whole = to/1000 - from/1000
	fract = (to%1000)/25 - (from%1000)/25
	if fract == 0 && to%1000 != from%1000 {
		// same 25 kHz block, different 8.33 kHz channel: one step past it
		fract = 1
		if to%1000 < from%1000 {
			fract = -1
		}
	}
	if fract > 20 {
		fract -= 40
	} else if fract < -20 {
		fract += 40
	}
	return whole, fract
}
