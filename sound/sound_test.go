package sound

import (
	"encoding/binary"
	"testing"
)

// The tone is a well-formed 16-bit mono WAV of the right length, quiet at
// both ends (no click) and at a quarter of full scale in the middle.
func TestToneWAV(t *testing.T) {
	b := ToneWAV()
	if string(b[0:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || string(b[36:40]) != "data" {
		t.Fatal("not a WAV header")
	}
	u16 := func(o int) int { return int(binary.LittleEndian.Uint16(b[o:])) }
	u32 := func(o int) int { return int(binary.LittleEndian.Uint32(b[o:])) }
	if u16(20) != 1 || u16(22) != 1 || u32(24) != sampleRate || u16(34) != 16 {
		t.Fatalf("format: PCM %d, channels %d, rate %d, bits %d", u16(20), u16(22), u32(24), u16(34))
	}
	data := u32(40)
	if want := 2 * (int(sampleRate*toneSec) + int(sampleRate*tailSec)); data != want || len(b) != 44+data || u32(4) != 36+data {
		t.Fatalf("data %d bytes, file %d; want %d", data, len(b), want)
	}
	sample := func(i int) int { return int(int16(binary.LittleEndian.Uint16(b[44+2*i:]))) }
	peak := 0
	for i := range data / 2 {
		peak = max(peak, abs(sample(i)))
	}
	level := toneLevel
	if want := int(level * 32767); peak < want-50 || peak > want+1 {
		t.Errorf("peak %d, want about %d", peak, want)
	}
	if sample(0) != 0 || abs(sample(1)) > 200 || sample(data/2-1) != 0 {
		t.Errorf("ends: %d %d ... %d", sample(0), sample(1), sample(data/2-1))
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// A full queue drops sounds instead of blocking the caller, and a closed
// player takes none.
func TestPlayerNeverBlocks(t *testing.T) {
	p := &Player{q: make(chan item, queueLen), done: make(chan struct{})} // not running
	for range 3 * queueLen {
		p.Say("Traffic")
		p.Tone()
	}
	if len(p.q) != queueLen {
		t.Fatalf("queue %d, want %d", len(p.q), queueLen)
	}
	p.Close()
	p.Close() // twice is fine
	p.Say("after")
}
