package app

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
)

// soundPanel is a panel whose sounds the test adds.
type soundPanel struct {
	fakePanel
	mu  sync.Mutex
	all []bus.Sound
}

func (s *soundPanel) add(text string, tone bool) {
	s.mu.Lock()
	s.all = append(s.all, bus.Sound{Seq: len(s.all) + 1, Text: text, Tone: tone})
	s.mu.Unlock()
}

func (s *soundPanel) Sounds(after int) (int, []bus.Sound) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []bus.Sound
	for _, m := range s.all {
		if m.Seq > after {
			out = append(out, m)
		}
	}
	return len(s.all), out
}

// heard records what a window would play.
type heard struct {
	mu  sync.Mutex
	got []string
}

func (h *heard) Tone()           { h.mu.Lock(); h.got = append(h.got, "tone"); h.mu.Unlock() }
func (h *heard) Say(text string) { h.mu.Lock(); h.got = append(h.got, text); h.mu.Unlock() }
func (h *heard) take() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.got
	h.got = nil
	return g
}

// A window plays the sounds its panel makes while it is open, in order and
// once each; not those from before it opened, and none with Sound off.
func TestWindowSounds(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	rec := &heard{}
	a.sound = rec
	a.soundOnce.Do(func() {}) // keep the recorder
	p := &soundPanel{}
	p.add("Before", false) // made before the window opened
	a.Instance.AddPanel("snd", p)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.windowSounds(ctx, fakeType)
	wait := func() { time.Sleep(3 * soundPoll) }
	wait()
	p.add("", true)
	p.add("Traffic", false)
	wait()
	if got, want := rec.take(), []string{"tone", "Traffic"}; !slices.Equal(got, want) {
		t.Fatalf("played %q, want %q", got, want)
	}

	if !a.SoundOn(fakeType) {
		t.Fatal("sound is off by default")
	}
	a.SetSound(fakeType, false)
	p.add("Minimums, minimums", false)
	wait()
	a.SetSound(fakeType, true)
	p.add("Caution, Terrain, Terrain", false)
	wait()
	if got, want := rec.take(), []string{"Caution, Terrain, Terrain"}; !slices.Equal(got, want) {
		t.Fatalf("with sound turned off and on: %q, want %q", got, want)
	}

	cancel()
	wait()
	p.add("Traffic", false)
	wait()
	if got := rec.take(); len(got) != 0 {
		t.Fatalf("played after the window closed: %q", got)
	}
}
