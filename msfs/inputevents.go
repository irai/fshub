package msfs

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/irai/fshub/simconnect"
)

// InputEvent is one input event of the user aircraft: a B: event of its
// MSFS 2024 behaviours, for example LIGHTING_LANDING_LIGHTS, which
// calculator code drives with "(>B:LIGHTING_LANDING_LIGHTS_Toggle)" or
// "1 (>B:LIGHTING_LANDING_LIGHTS_Set)". Params is what the simulator says
// the event takes.
type InputEvent struct {
	Name   string
	String bool // its value is a string, not a number
	Params string
}

// InputEvents lists the user aircraft's input events, sorted by name, so
// people writing an aircraft profile (panels/sim/aircraft) can find the
// names. Each aircraft names them its own way. Like AllAirports it opens
// its own short connection with MSFS 2024's protocol; MSFS 2020 has no
// input events and answers with an error.
func (h *FS2020) InputEvents(timeout time.Duration) ([]InputEvent, error) {
	return inputEvents(timeout)
}

func inputEvents(timeout time.Duration) ([]InputEvent, error) {
	sc, err := simconnect.OpenWith("fshub input events", simconnect.DefaultAddr, simconnect.SunRise)
	if err != nil {
		return nil, err
	}
	defer sc.Close()
	sc.SetReadDeadline(time.Now().Add(timeout))
	b := make([]byte, 1<<20)
	msg, err := sc.GetNextDispatch(b)
	if err != nil {
		return nil, fmt.Errorf("msfs: input events: open: %w", err)
	}
	if msg.Type() != simconnect.RECV_OPEN {
		return nil, errors.New("msfs: input events: no open answer")
	}
	const reqID = 1
	if err := sc.EnumerateInputEvents(reqID); err != nil {
		return nil, err
	}
	byHash := map[uint64]*InputEvent{}
	var out []*InputEvent
	seen := map[uint32]bool{}
	for done := false; !done; {
		msg, err := sc.GetNextDispatch(b)
		if err != nil {
			return nil, fmt.Errorf("msfs: input events: %d of the parts: %w", len(seen), err)
		}
		switch msg.Type() {
		case simconnect.RECV_EXCEPTION:
			return nil, fmt.Errorf("msfs: input events: simulator exception %d", msg.ToRecvException().Exception)
		case simconnect.RECV_ENUMERATE_INPUT_EVENTS:
			l, err := msg.ToRecvInputEvents()
			if err != nil {
				return nil, err
			}
			if l.RequestID != reqID || seen[l.EntryNumber] {
				continue
			}
			seen[l.EntryNumber] = true
			for _, e := range l.Events {
				if e.Name == "" || byHash[e.Hash] != nil {
					continue
				}
				ie := &InputEvent{Name: e.Name, String: e.Type == 1}
				byHash[e.Hash] = ie
				out = append(out, ie)
			}
			done = uint32(len(seen)) >= l.OutOf
		}
	}

	// the parameters, one answer per event; a missing answer leaves Params
	// empty rather than failing the list
	for h := range byHash {
		if err := sc.EnumerateInputEventParams(h); err != nil {
			return nil, err
		}
	}
	sc.SetReadDeadline(time.Now().Add(timeout))
	for left := len(byHash); left > 0; {
		msg, err := sc.GetNextDispatch(b)
		if err != nil {
			break
		}
		if msg.Type() != simconnect.RECV_ENUMERATE_INPUT_EVENT_PARAMS {
			continue
		}
		h, p, err := msg.ToRecvInputEventParams()
		if err != nil {
			continue
		}
		if ie := byHash[h]; ie != nil && ie.Params == "" {
			ie.Params = p
			left--
		}
	}

	res := make([]InputEvent, len(out))
	for i, e := range out {
		res[i] = *e
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
