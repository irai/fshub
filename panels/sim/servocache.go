package sim

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	fsim "github.com/irai/fshub/fs"
)

// What the servos learn about an aircraft is kept on the gateway's disk,
// by the aircraft's title, so the next flight in that aircraft starts with
// the right roll and trim gains instead of learning them again in its first
// turns. It is a cache of the servos' own measurements: nothing from the
// simulator's data, nothing another host needs. A gateway without it, or
// after a failover to another host, starts from the defaults and learns.

// servoLearned is what the servos learned about one aircraft.
type servoLearned struct {
	// RollPower is the roll rate full aileron gives at RefIAS, deg/s, and
	// Rolls how many commanded rolls it was measured in.
	RollPower float64 `json:"rollPower"`
	Rolls     int     `json:"rolls"`
	// TrimPower is the strength of the trim next to the elevator.
	TrimPower float64 `json:"trimPower"`
}

// servoStore is the file of learned figures, one entry per aircraft title.
type servoStore struct {
	path     string
	readFile func(string) ([]byte, error) // os.ReadFile; tests replace it
	mu       sync.Mutex
}

// newServoStore returns the store in dir, or nil for no dir.
func newServoStore(dir string) *servoStore {
	if dir == "" {
		return nil
	}
	return &servoStore{path: filepath.Join(dir, "servo.json"), readFile: os.ReadFile}
}

func (st *servoStore) read() (map[string]servoLearned, error) {
	m := map[string]servoLearned{}
	b, err := st.readFile(st.path)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, fmt.Errorf("sim: servo cache: %w", err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		// a damaged file is no cache: start again
		return map[string]servoLearned{}, fmt.Errorf("sim: servo cache %s: %w: %w", st.path, errServoDamaged, err)
	}
	return m, nil
}

// errServoDamaged marks a cache file that is there but can't be parsed.
// Saving over it is right; saving over a file that only failed to read
// (a sharing violation on Windows) would lose every other aircraft.
var errServoDamaged = errors.New("damaged")

// load returns what was learned about an aircraft, if anything.
func (st *servoStore) load(title string) (servoLearned, bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	m, err := st.read()
	v, ok := m[title]
	return v, ok, err
}

// save stores what was learned about an aircraft.
func (st *servoStore) save(title string, v servoLearned) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	m, err := st.read()
	if err != nil && !errors.Is(err, errServoDamaged) {
		return err
	}
	m[title] = v
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("sim: servo cache: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
		return fmt.Errorf("sim: servo cache: %w", err)
	}
	// write beside it and rename, so a crash leaves the old file
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return fmt.Errorf("sim: servo cache: %w", err)
	}
	if err := os.Rename(tmp, st.path); err != nil {
		return fmt.Errorf("sim: servo cache: %w", err)
	}
	return nil
}

// learned is what the servos have learned so far.
func (s *servoLoop) learned() servoLearned {
	s.mu.Lock()
	defer s.mu.Unlock()
	return servoLearned{RollPower: s.rollPower, Rolls: s.lrn.n, TrimPower: s.trimPower}
}

// setLearned starts the servos from what was learned about an aircraft
// before, or, with ok false, from the defaults: a new aircraft.
func (s *servoLoop) setLearned(v servoLearned, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lrn.on = false
	s.rollPower, s.lrn.n, s.trimPower = math.Max(s.g.RollPower, rollPowerMin), 0, 1
	if !ok {
		return
	}
	// figures outside what the servos could have learned are not believed
	if v.RollPower >= rollPowerMin && v.RollPower <= rollPowerMax {
		s.rollPower, s.lrn.n = v.RollPower, max(v.Rolls, 0)
	}
	if v.TrimPower >= 1 && v.TrimPower <= trimPowerMax {
		s.trimPower = v.TrimPower
	}
}

// servoKeeper keeps what the servos learn in step with the store: it loads
// the figures when the aircraft changes and saves them when they change.
type servoKeeper struct {
	store  *servoStore
	titler fsim.AircraftTitler
	loop   *servoLoop

	title   string
	saved   servoLearned
	checked time.Time
	wg      sync.WaitGroup
}

// servoKeepCheck is how often the aircraft's title and the servos'
// engagement are looked at. The figures are saved when the servos
// disengage, when the aircraft changes and when the gateway stops; never
// while the servos fly.
const servoKeepCheck = 2 * time.Second

// newServoKeeper returns a keeper, or nil with no store or a simulator
// that does not name its aircraft (the demo aircraft).
func newServoKeeper(store *servoStore, sim any, loop *servoLoop) *servoKeeper {
	t, ok := sim.(fsim.AircraftTitler)
	if store == nil || !ok {
		return nil
	}
	return &servoKeeper{store: store, titler: t, loop: loop}
}

// check runs from the servo loop.
func (k *servoKeeper) check(now time.Time) {
	if k == nil || now.Sub(k.checked) < servoKeepCheck {
		return
	}
	k.checked = now
	if t := k.titler.AircraftTitle(); t != k.title {
		// another aircraft: keep what was learned about the last one, and
		// start from what is known about this one
		k.save()
		k.title = t
		if t == "" {
			return
		}
		v, ok, err := k.store.load(t)
		if err != nil {
			slog.Warn("sim: servos", "error", err)
		}
		k.loop.setLearned(v, ok)
		k.saved = k.loop.learned()
		slog.Info("sim: servos", "aircraft", t, "known", ok, "rollPower", math.Round(k.saved.RollPower), "trimPower", k.saved.TrimPower)
		return
	}
	// it is a cache: nothing is written while the servos fly
	if k.loop.status().Engaged == 0 {
		k.save()
	}
}

// save writes the figures if they changed, off the servo loop.
func (k *servoKeeper) save() {
	v := k.loop.learned()
	if k.title == "" || v == k.saved {
		return
	}
	k.saved = v
	title := k.title
	k.wg.Add(1)
	go func() {
		defer k.wg.Done()
		if err := k.store.save(title, v); err != nil {
			slog.Warn("sim: servos", "error", err)
		}
	}()
}

// flush saves what is not saved yet and waits for it.
func (k *servoKeeper) flush() {
	if k == nil {
		return
	}
	k.save()
	k.wg.Wait()
}
