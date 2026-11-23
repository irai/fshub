package codec

import (
	"bytes"
	"math/rand"
	"testing"
)

func decodeAll(t *testing.T, stream []byte) [][]byte {
	t.Helper()
	d := NewSerialDecoder(4096)
	var out [][]byte
	for _, c := range stream {
		f, ok, err := d.Feed(c)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if ok {
			out = append(out, append([]byte(nil), f...))
		}
	}
	return out
}

func TestSerialRoundTrip(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	cases := [][]byte{{}, {0}, {0, 0, 0}, {1, 2, 3}, bytes.Repeat([]byte{7}, 254), bytes.Repeat([]byte{7}, 255),
		bytes.Repeat([]byte{7}, 600), bytes.Repeat([]byte{0}, 300)}
	for i := 0; i < 200; i++ {
		b := make([]byte, rnd.Intn(1200))
		rnd.Read(b)
		cases = append(cases, b)
	}
	var stream []byte
	for _, c := range cases {
		enc := AppendSerial(nil, c)
		if bytes.IndexByte(enc[:len(enc)-1], 0) >= 0 {
			t.Fatalf("COBS output has a zero before the delimiter (len %d)", len(c))
		}
		stream = append(stream, enc...)
	}
	got := decodeAll(t, stream)
	if len(got) != len(cases) {
		t.Fatalf("decoded %d packets, want %d", len(got), len(cases))
	}
	for i := range cases {
		if !bytes.Equal(got[i], cases[i]) {
			t.Fatalf("packet %d (len %d) differs", i, len(cases[i]))
		}
	}
}

func TestSerialResyncAndCRC(t *testing.T) {
	good := AppendSerial(nil, []byte("hello"))
	bad := AppendSerial(nil, []byte("world"))
	bad[2] ^= 0x40 // corrupt
	d := NewSerialDecoder(4096)
	stream := append([]byte("panel\n"), 0) // text before the link switched
	stream = append(stream, bad...)
	stream = append(stream, good...)
	var got []string
	errs := 0
	for _, c := range stream {
		f, ok, err := d.Feed(c)
		if err != nil {
			errs++
		}
		if ok {
			got = append(got, string(f))
		}
	}
	if len(got) != 1 || got[0] != "hello" || errs != 2 {
		t.Fatalf("got %q with %d errors", got, errs)
	}
}
