package xplane

import (
	"errors"
	"sync"
)

// Any dataref and command by name (fs.DatarefIO), for aircraft profiles.
// Watches use RREF with ids from the same counter as fshub's own datarefs,
// so processRREF tells them apart.

type xpWatches struct {
	mu  sync.Mutex
	fns map[int32]func(float32)
	ref map[int32]string
}

// errNotConnected: no UDP connection to X-Plane yet.
var errNotConnected = errors.New("xplane: not connected")

// WatchDataref implements fs.DatarefIO.
func (h *XPlane12) WatchDataref(name string, hz int, fn func(float32)) (int32, error) {
	if h.conn == nil {
		return 0, errNotConnected
	}
	id := newDataRefID()
	h.watches.mu.Lock()
	if h.watches.fns == nil {
		h.watches.fns, h.watches.ref = map[int32]func(float32){}, map[int32]string{}
	}
	h.watches.fns[id], h.watches.ref[id] = fn, name
	h.watches.mu.Unlock()
	if hz < 1 {
		hz = 1
	}
	return id, h.sendRREF(int32(hz), id, name)
}

// unsubscribeAll stops every RREF subscription of this connection, so
// X-Plane stops sending them once fshub has gone.
func (h *XPlane12) unsubscribeAll() {
	if h.conn == nil {
		return
	}
	h.stopControls() // give the joystick back first (controls.go)
	for _, d := range aircraftDataRefs {
		h.sendRREF(0, d.id, d.name)
	}
	h.watches.mu.Lock()
	refs := make(map[int32]string, len(h.watches.ref))
	for id, name := range h.watches.ref {
		refs[id] = name
	}
	h.watches.mu.Unlock()
	for id, name := range refs {
		h.sendRREF(0, id, name)
	}
}

// UnwatchDataref implements fs.DatarefIO: rate 0 stops it.
func (h *XPlane12) UnwatchDataref(id int32) error {
	h.watches.mu.Lock()
	name, ok := h.watches.ref[id]
	delete(h.watches.fns, id)
	delete(h.watches.ref, id)
	h.watches.mu.Unlock()
	if !ok || h.conn == nil {
		return nil
	}
	return h.sendRREF(0, id, name)
}

// WriteDataref implements fs.DatarefIO.
func (h *XPlane12) WriteDataref(name string, v float32) error {
	if h.conn == nil {
		return errNotConnected
	}
	return h.sendDREF(name, v)
}

// RunCommand implements fs.DatarefIO.
func (h *XPlane12) RunCommand(name string) error {
	if h.conn == nil {
		return errNotConnected
	}
	return h.sendCMND(name)
}

// watched delivers an RREF value to a profile watch; false if id is not one.
func (h *XPlane12) watched(id int32, v float32) bool {
	h.watches.mu.Lock()
	fn := h.watches.fns[id]
	h.watches.mu.Unlock()
	if fn == nil {
		return false
	}
	fn(v)
	return true
}

// AircraftTitle implements fs.AircraftTitler.
func (h *XPlane12) AircraftTitle() string { return h.aircraft.Title }
