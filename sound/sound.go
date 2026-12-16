// Package sound plays a panel's alerts on this computer's speakers: an
// alert tone, and short spoken messages ("Traffic", "Minimums, minimums").
// It is for panels fshub shows itself (a desktop window); a browser page
// plays them with the browser's own audio and voice.
//
// It needs nothing installed beyond the operating system and adds no
// module. On Windows the tone goes through winmm (PlaySound) and the voice
// through SAPI, the speech engine every Windows has. On Linux it uses the
// players found on the PATH: paplay, pw-play or aplay for the tone, and
// spd-say, espeak-ng or espeak for the voice. What is missing stays
// silent, and is logged once.
package sound

import (
	"bytes"
	"encoding/binary"
	"log/slog"
	"math"
	"sync"
)

// queueLen bounds the sounds waiting to play. Alerts come seconds apart;
// a full queue drops the newest rather than falling behind.
const queueLen = 8

// item is one sound to play: a tone, or text to say.
type item struct {
	tone bool
	text string
}

// backend plays sounds on one platform. Its methods run on the player's
// own goroutine, locked to one OS thread, in order.
type backend interface {
	tone(wav []byte) error
	say(text string) error
	close()
}

// Player plays sounds one after another, so a tone and the words after it
// never overlap. The zero value is not usable; call New. It is safe for
// concurrent use.
type Player struct {
	q    chan item
	log  *slog.Logger
	once sync.Once
	done chan struct{}
}

// New starts a player.
func New(log *slog.Logger) *Player {
	if log == nil {
		log = slog.Default()
	}
	p := &Player{q: make(chan item, queueLen), log: log, done: make(chan struct{})}
	go p.run()
	return p
}

// Tone plays the alert tone: 1 kHz for 0.6 s, as the browser page plays it.
func (p *Player) Tone() { p.put(item{tone: true}) }

// Say speaks text.
func (p *Player) Say(text string) {
	if text != "" {
		p.put(item{text: text})
	}
}

func (p *Player) put(it item) {
	select {
	case <-p.done:
	case p.q <- it:
	default: // full: drop it
	}
}

// Close stops the player. Sounds still waiting are dropped.
func (p *Player) Close() { p.once.Do(func() { close(p.done) }) }

func (p *Player) run() {
	b := newBackend() // on this goroutine's thread (SAPI needs it)
	defer b.close()
	wav := ToneWAV()
	var toneErr, sayErr bool // each logged once
	for {
		select {
		case <-p.done:
			return
		case it := <-p.q:
			if it.tone {
				if err := b.tone(wav); err != nil && !toneErr {
					toneErr = true
					p.log.Warn("sound: alert tone", "error", err)
				}
				continue
			}
			if err := b.say(it.text); err != nil && !sayErr {
				sayErr = true
				p.log.Warn("sound: voice", "error", err)
			}
		}
	}
}

// Tone's sound: 1000 Hz at a quarter of full scale for 0.6 s, then 0.1 s
// of silence, the same as the browser page's oscillator.
const (
	sampleRate = 22050
	toneHz     = 1000
	toneSec    = 0.6
	tailSec    = 0.1
	toneLevel  = 0.25
	fadeLen    = sampleRate / 200 // 5 ms ramp each end, so the tone does not click
)

// ToneWAV returns the alert tone as a 16-bit mono WAV file.
func ToneWAV() []byte {
	n := int(sampleRate * toneSec)
	total := n + int(sampleRate*tailSec)
	fade := fadeLen
	pcm := make([]int16, total)
	for i := range n {
		g := toneLevel
		if i < fade {
			g *= float64(i) / float64(fade)
		} else if n-i < fade {
			g *= float64(n-i) / float64(fade)
		}
		pcm[i] = int16(math.Round(g * 32767 * math.Sin(2*math.Pi*toneHz*float64(i)/sampleRate)))
	}
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	data := uint32(2 * total)
	b.WriteString("RIFF")
	le(36 + data)
	b.WriteString("WAVEfmt ")
	le(uint32(16))         // fmt chunk size
	le(uint16(1))          // PCM
	le(uint16(1))          // mono
	le(uint32(sampleRate)) // samples per second
	le(uint32(2 * sampleRate))
	le(uint16(2))  // block align
	le(uint16(16)) // bits per sample
	b.WriteString("data")
	le(data)
	le(pcm)
	return b.Bytes()
}
