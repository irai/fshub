package flightctl

import (
	"math"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Smooth motion. The position arrives 10 times a second and the attitude
// 20 times, and the window draws 30 frames a second. Drawn as they arrive
// the ground would move in steps, so the window shows the aircraft a little
// in the past, between two samples it already has. The samples carry the
// time the aircraft was there (SampleMs), so a late one does no harm.
const (
	// moveDelay is how far in the past the window shows the aircraft: more
	// than the time between two positions.
	moveDelay = 150 * time.Millisecond
	// maxAhead is how far past the newest sample the motion is carried on
	// when the next one is late.
	maxAhead = 250 * time.Millisecond
	// maxGap is the longest time between two samples that belong to one
	// motion.
	maxGap = time.Second
	// keepFor is how long samples are kept.
	keepFor = 2 * time.Second
	// jumpNM between two samples is a move by the instructor, not flight.
	jumpNM = 0.3
)

// timed is a value at a time, in milliseconds on the sender's clock. lag is
// how much later it arrived, on this host's clock.
type timed[T any] struct {
	ms, lag float64
	v       T
}

// history is the last samples of a value.
type history[T any] struct{ s []timed[T] }

func millis(t time.Time) float64       { return float64(t.UnixMicro()) / 1000 }
func inMillis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

// add adds a sample. One that is not newer than the last is ignored; one
// after a gap starts again.
func (h *history[T]) add(ms, lag float64, v T) {
	if n := len(h.s); n > 0 {
		switch d := ms - h.s[n-1].ms; {
		case d > inMillis(maxGap), d < -inMillis(maxGap): // another gateway's clock
			h.s = h.s[:0]
		case d <= 0:
			return
		}
	}
	h.s = append(h.s, timed[T]{ms, lag, v})
	i := 0
	for ms-h.s[i].ms > inMillis(keepFor) {
		i++
	}
	h.s = append(h.s[:0], h.s[i:]...)
}

// at is the value moveDelay before now. mix is the value a fraction f of
// the way from a to b; f is over 1 when the motion is carried on.
func (h *history[T]) at(now time.Time, mix func(a, b T, f float64) T) (v T, ok bool) {
	n := len(h.s)
	if n == 0 {
		return v, false
	}
	lag := math.Inf(1) // the quickest arrival tells the clocks apart best
	for _, s := range h.s {
		lag = math.Min(lag, s.lag)
	}
	t := millis(now) - lag - inMillis(moveDelay)
	if n == 1 || t <= h.s[0].ms {
		return h.s[0].v, true
	}
	i := 1
	for i < n-1 && t > h.s[i].ms {
		i++
	}
	a, b := h.s[i-1], h.s[i]
	t = math.Min(t, b.ms+inMillis(maxAhead))
	return mix(a.v, b.v, (t-a.ms)/(b.ms-a.ms)), true
}

// place is where the aircraft is; angles is how it points, true heading.
type place struct {
	pos   geo.LatLon
	altFt float64
}

type angles struct{ hdg, pitch, roll float64 }

func mixPlace(a, b place, f float64) place {
	return place{
		pos: geo.LatLon{Lat: a.pos.Lat + (b.pos.Lat-a.pos.Lat)*f,
			Lon: geo.Norm180(a.pos.Lon + geo.Norm180(b.pos.Lon-a.pos.Lon)*f)},
		altFt: a.altFt + (b.altFt-a.altFt)*f,
	}
}

func mixAngles(a, b angles, f float64) angles {
	return angles{hdg: geo.Norm360(a.hdg + geo.Norm180(b.hdg-a.hdg)*f),
		pitch: a.pitch + (b.pitch-a.pitch)*f, roll: a.roll + (b.roll-a.roll)*f}
}

// signal returns a label's newest signal when it is usable: present, recent
// and not flagged failed.
func (p *Panel) signal(l labels.Label) (bus.Signal, bool) {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return bus.Signal{}, false
	}
	s, ok := port.Latest(l, sensor.Source(port, l)) // the sensor this panel reads
	if !ok || s.Status == bus.FailureWarning || s.Status == bus.NoComputedData || time.Since(s.At) > navbus.MaxAge {
		return bus.Signal{}, false
	}
	return s, true
}

// sample takes the newest position and attitude into the motion. Drawing
// calls it for each frame, and Run a few times a second, so a move by the
// instructor is seen while nothing is drawn.
func (p *Panel) sample() {
	gps, gpsOK := p.signal(labels.GPSPosition)
	att, attOK := p.signal(labels.Attitude)
	p.mmu.Lock()
	jumped := false
	if gpsOK {
		r := labels.DecodeGPSPosition(gps.Rec)
		v := place{geo.LatLon{Lat: r.Lat, Lon: r.Lon}, float64(r.AltFt)}
		if n := len(p.places.s); n > 0 && geo.Distance(p.places.s[n-1].v.pos, v.pos) > jumpNM {
			p.places.s, p.points.s, jumped = nil, nil, true
			p.moves++
		}
		ms := sampleTime(r.SampleMs, gps.At)
		p.places.add(ms, millis(gps.At)-ms, v)
	} else {
		p.places.s = nil
	}
	if attOK {
		r := labels.DecodeAttitude(att.Rec)
		ms := sampleTime(r.SampleMs, att.At)
		p.points.add(ms, millis(att.At)-ms, angles{float64(r.HeadingTrue), float64(r.Pitch), float64(r.Roll)})
	} else {
		p.points.s = nil
	}
	p.mmu.Unlock()
	if jumped {
		// the instructor may have given it another speed
		p.mu.Lock()
		p.speed = pending{}
		p.mu.Unlock()
	}
}

// sampleTime is when a sample was taken; a sender that does not say is
// taken to send at once.
func sampleTime(ms uint64, at time.Time) float64 {
	if ms == 0 {
		return millis(at)
	}
	return float64(ms)
}

// flight is where the aircraft is shown now. moves counts the times it was
// put somewhere else. ok is false without a position and an attitude.
func (p *Panel) flight(now time.Time) (pl place, an angles, moves int, ok bool) {
	p.mmu.Lock()
	defer p.mmu.Unlock()
	pl, ok1 := p.places.at(now, mixPlace)
	an, ok2 := p.points.at(now, mixAngles)
	return pl, an, p.moves, ok1 && ok2
}
