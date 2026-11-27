package simconnect

import (
	"encoding/binary"
	"errors"
	"testing"
)

// inputEventsMsg builds a RECV_ENUMERATE_INPUT_EVENTS packet.
func inputEventsMsg(req, entry, outOf uint32, evs []InputEvent) Message {
	m := make([]byte, 28+76*len(evs))
	binary.LittleEndian.PutUint32(m[0:], uint32(len(m)))
	binary.LittleEndian.PutUint32(m[8:], uint32(RECV_ENUMERATE_INPUT_EVENTS))
	binary.LittleEndian.PutUint32(m[12:], req)
	binary.LittleEndian.PutUint32(m[16:], uint32(len(evs)))
	binary.LittleEndian.PutUint32(m[20:], entry)
	binary.LittleEndian.PutUint32(m[24:], outOf)
	for i, e := range evs {
		o := m[28+76*i:]
		copy(o[:64], e.Name)
		binary.LittleEndian.PutUint64(o[64:], e.Hash)
		binary.LittleEndian.PutUint32(o[72:], e.Type)
	}
	return m
}

func TestToRecvInputEvents(t *testing.T) {
	evs := []InputEvent{{Name: "LIGHTING_LANDING_LIGHTS", Hash: 0x1122334455667788}, {Name: "AS530_NAME", Hash: 7, Type: 1}}
	l, err := inputEventsMsg(3, 1, 2, evs).ToRecvInputEvents()
	if err != nil {
		t.Fatal(err)
	}
	if l.RequestID != 3 || l.EntryNumber != 1 || l.OutOf != 2 || len(l.Events) != 2 {
		t.Fatalf("list %+v", l)
	}
	for i := range evs {
		if l.Events[i] != evs[i] {
			t.Errorf("event %d = %+v, want %+v", i, l.Events[i], evs[i])
		}
	}

	short := inputEventsMsg(3, 0, 1, evs)[:28+76]
	if _, err := short.ToRecvInputEvents(); !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("short packet: %v", err)
	}
}

func TestToRecvInputEventParams(t *testing.T) {
	m := make(Message, 20+260)
	binary.LittleEndian.PutUint32(m[8:], uint32(RECV_ENUMERATE_INPUT_EVENT_PARAMS))
	binary.LittleEndian.PutUint64(m[12:], 42)
	copy(m[20:], ";FLOAT64")
	h, p, err := m.ToRecvInputEventParams()
	if err != nil || h != 42 || p != ";FLOAT64" {
		t.Fatalf("hash %d params %q err %v", h, p, err)
	}
}
