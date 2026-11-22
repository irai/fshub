package bridge

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
	"time"
)

// sampleRoute uses every field a route can carry over the wire.
func sampleRoute() Route {
	return Route{
		DepartureAirport:    ICAO{Type: 'A', Region: "YS", Ident: "YSSY"},
		DepartureRunway:     "34L",
		Departure:           "RIC4",
		DepartureTransition: "RICHMOND",
		DeparturePattern:    VisualPattern{Pattern: 3, LeftTraffic: true, Distance: 1.5, Altitude: 1000},
		DestinationAirport:  ICAO{Type: 'A', Region: "YM", Ident: "YMML"},
		DestinationRunway:   "16",
		Arrival:             "BOAN3A",
		ArrivalTransition:   "LIZZI",
		Approach:            Approach{Type: ApproachRNAV, Runway: "16", Suffix: "Z"},
		ApproachTransition:  "ESDOR",
		ApproachPattern:     VisualPattern{Pattern: 6, Distance: 2, Altitude: 1500.5},
		Cruise:              Altitude{Kind: AltFlightLevel, Value: 350},
		VFR:                 false,
		Legs: []Leg{
			{Kind: LegFix, Fix: ICAO{Type: 'V', Region: "YS", Ident: "RIC"}},
			{Kind: LegFix, Fix: ICAO{Type: 'W', Region: "YM", Ident: "LIZZI"}, Via: "H65", Altitude: Altitude{Kind: AltFeet, Value: 9000}},
			{Kind: LegLatLon, Lat: -35.123456789, Lon: 147.987654321, Name: "MY POI"},
			{Kind: LegPointBearingDistance, Ref: ICAO{Type: 'V', Region: "YM", Ident: "ML"}, BearingTrue: 345.5, DistanceNM: 12.25},
			{Kind: LegFix, Fix: ICAO{Type: 'R', Region: "YM", Airport: "YMML", Ident: "RW16"}},
		},
	}
}

func TestRouteRoundTrip(t *testing.T) {
	want := sampleRoute()
	m, err := DecodeMessage(EncodeRoute(SourceEFBBroadcast, want))
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != MsgRoute {
		t.Fatalf("type %d", m.Type)
	}
	src, got, err := DecodeRouteMsg(m)
	if err != nil {
		t.Fatal(err)
	}
	if src != SourceEFBBroadcast {
		t.Errorf("source %d", src)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("route mismatch\n got %+v\nwant %+v", got, want)
	}
}

func TestEmptyRoute(t *testing.T) {
	m, _ := DecodeMessage(EncodeRoute(SourceEFBQuery, Route{}))
	_, got, err := DecodeRouteMsg(m)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, Route{}) {
		t.Errorf("got %+v", got)
	}
}

// Unknown records (future tags) are skipped by readers and kept in Ext so a
// client can pass them through.
func TestUnknownRecordsKept(t *testing.T) {
	w := NewMessage(MsgRoute)
	w.U8(TagSource, 1)
	rm := w.Open(TagRoute)
	w.Str(TagDepRunway, "04")
	w.Raw(0x1234, []byte{9, 9})
	lm := w.Open(TagLeg)
	w.U8(TagLegKind, 0)
	w.Raw(0x8001, []byte("x"))
	w.Close(lm)
	w.Close(rm)
	w.Raw(0x7777, []byte{1}) // unknown top-level record
	m, err := DecodeMessage(w.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	_, r, err := DecodeRouteMsg(m)
	if err != nil {
		t.Fatal(err)
	}
	if r.DepartureRunway != "04" || len(r.Ext) != 1 || r.Ext[0].Tag != 0x1234 {
		t.Errorf("route %+v", r)
	}
	if len(r.Legs) != 1 || len(r.Legs[0].Ext) != 1 || r.Legs[0].Ext[0].Tag != 0x8001 {
		t.Errorf("legs %+v", r.Legs)
	}
}

// A record longer than this package expects is read from its start.
func TestLongerValue(t *testing.T) {
	w := NewMessage(MsgRoute)
	rm := w.Open(TagRoute)
	w.Raw(TagCruiseAlt, []byte{1, 0x10, 0x27, 0, 0, 0xAA, 0xBB}) // 10000 ft + 2 future bytes
	w.Close(rm)
	m, _ := DecodeMessage(w.Bytes())
	_, r, err := DecodeRouteMsg(m)
	if err != nil {
		t.Fatal(err)
	}
	if r.Cruise != (Altitude{Kind: AltFeet, Value: 10000}) {
		t.Errorf("cruise %+v", r.Cruise)
	}
}

func TestMalformed(t *testing.T) {
	for _, b := range [][]byte{
		{1},
		{2, 0, 0, 0, 9, 1, 255, 0, 0, 0}, // record longer than the buffer
		{2, 0, 0, 0, 9, 1},               // truncated header
	} {
		if _, err := DecodeMessage(b); err == nil {
			t.Errorf("% x: no error", b)
		}
	}
}

func TestHelloResult(t *testing.T) {
	h := Hello{Protocol: 1, Software: "x 1", Capabilities: []string{CapRouteEFBGet, CapRouteEFBRequest}}
	m, _ := DecodeMessage(EncodeHello(h))
	if got := DecodeHello(m); !reflect.DeepEqual(got, h) || !got.Has(CapRouteEFBRequest) || got.Has(CapRouteEFBBroadcast) {
		t.Errorf("hello %+v", got)
	}

	w := NewMessage(MsgResult)
	w.U16(TagRefMsgType, uint16(MsgRouteResponse))
	w.U8(TagStatus, uint8(StatusUnknownRequest))
	w.Str(TagText, "nope")
	w.I64(TagRequestID, -42)
	m, _ = DecodeMessage(w.Bytes())
	want := Result{Ref: MsgRouteResponse, Status: StatusUnknownRequest, Text: "nope", RequestID: -42, HasID: true}
	if got := DecodeResult(m); got != want {
		t.Errorf("result %+v", got)
	}
}

// ---- link ----

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

// pipe connects two links. drop decides whether the n-th frame is lost.
type pipe struct {
	a, b       *Link
	toA, toB   [][]byte
	n          int
	drop       func(n int) bool
	gotA, gotB [][]byte
	clock      fakeClock
}

func newPipe(drop func(int) bool) *pipe {
	p := &pipe{drop: drop, clock: fakeClock{t: time.Unix(0, 0)}}
	p.a = NewLink(func(f []byte) error { p.queue(&p.toB, f); return nil }, func(m []byte) { p.gotA = append(p.gotA, m) })
	p.b = NewLink(func(f []byte) error { p.queue(&p.toA, f); return nil }, func(m []byte) { p.gotB = append(p.gotB, m) })
	p.a.now, p.b.now = p.clock.now, p.clock.now
	return p
}

func (p *pipe) queue(q *[][]byte, f []byte) {
	p.n++
	if p.drop != nil && p.drop(p.n) {
		return
	}
	*q = append(*q, bytes.Clone(f))
}

// run delivers frames and advances the clock until both sides are idle.
func (p *pipe) run(t *testing.T) {
	t.Helper()
	for i := 0; i < 2000; i++ {
		if len(p.toA) == 0 && len(p.toB) == 0 && p.a.Pending() == 0 && p.b.Pending() == 0 {
			return
		}
		toA, toB := p.toA, p.toB
		p.toA, p.toB = nil, nil
		for _, f := range toB {
			p.b.Receive(f)
		}
		for _, f := range toA {
			p.a.Receive(f)
		}
		p.clock.t = p.clock.t.Add(100 * time.Millisecond)
		p.a.Tick()
		p.b.Tick()
	}
	t.Fatal("pipe did not settle")
}

func bigMessage(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i * 7)
	}
	return b
}

func TestLinkFragmentsLossy(t *testing.T) {
	for _, drop := range []func(int) bool{
		nil,
		func(n int) bool { return n%3 == 0 },
		func(n int) bool { return n%2 == 0 && n < 20 }, // lose every ACK/data early on
	} {
		p := newPipe(drop)
		msgs := [][]byte{bigMessage(FramePayload*2 + 100), bigMessage(10), bigMessage(FramePayload)}
		for _, m := range msgs {
			if err := p.a.Send(m); err != nil {
				t.Fatal(err)
			}
		}
		p.b.Send([]byte("reply"))
		p.run(t)
		if len(p.gotB) != len(msgs) {
			t.Fatalf("delivered %d messages, want %d", len(p.gotB), len(msgs))
		}
		for i := range msgs {
			if !bytes.Equal(p.gotB[i], msgs[i]) {
				t.Errorf("message %d differs (len %d vs %d)", i, len(p.gotB[i]), len(msgs[i]))
			}
		}
		if len(p.gotA) != 1 || string(p.gotA[0]) != "reply" {
			t.Errorf("reply %q", p.gotA)
		}
	}
}

// With nobody answering, a message is dropped after maxTries and the next
// one is sent.
func TestLinkGivesUp(t *testing.T) {
	var frames [][]byte
	clock := fakeClock{t: time.Unix(0, 0)}
	l := NewLink(func(f []byte) error { frames = append(frames, bytes.Clone(f)); return nil }, nil)
	l.now = clock.now
	l.Send([]byte("a"))
	l.Send([]byte("b"))
	for i := 0; i < 100; i++ {
		clock.t = clock.t.Add(100 * time.Millisecond)
		l.Tick()
	}
	if l.Pending() != 0 {
		t.Errorf("pending %d", l.Pending())
	}
	if len(frames) != 2*maxTries {
		t.Errorf("sent %d frames, want %d", len(frames), 2*maxTries)
	}
}

// A peer that restarts (new session) is accepted even if its seq repeats.
func TestLinkPeerRestart(t *testing.T) {
	var got [][]byte
	rx := NewLink(func([]byte) error { return nil }, func(m []byte) { got = append(got, m) })
	for _, session := range []uint32{7, 8} {
		var frame []byte
		tx := NewLink(func(f []byte) error { frame = bytes.Clone(f); return nil }, nil)
		tx.session = session
		tx.Send([]byte{byte(session)})
		rx.Receive(frame)
		rx.Receive(frame) // duplicate: ignored
	}
	if len(got) != 2 || got[0][0] != 7 || got[1][0] != 8 {
		t.Errorf("got %v", got)
	}
}

func TestLinkFrameHeader(t *testing.T) {
	var frame []byte
	l := NewLink(func(f []byte) error { frame = bytes.Clone(f); return nil }, nil)
	l.session = 0xAABBCCDD
	l.Send([]byte("hi"))
	want := []byte{'F', 'S', 'H', 'B', 1, 0, 0, 0, 1, 0, 2, 0}
	if len(frame) != AreaSize || !bytes.Equal(frame[:12], want) {
		t.Fatalf("header % x", frame[:12])
	}
	if binary.LittleEndian.Uint32(frame[12:]) != 0xAABBCCDD || binary.LittleEndian.Uint32(frame[16:]) != 1 ||
		binary.LittleEndian.Uint32(frame[24:]) != 1 || string(frame[28:30]) != "hi" {
		t.Errorf("frame % x", frame[:32])
	}
}
