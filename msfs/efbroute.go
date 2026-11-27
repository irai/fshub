package msfs

// EFB route sync through the fshub-bridge WASM module (msfs/bridge/wasm,
// protocol in msfs/bridge/PROTOCOL.md). MSFS 2024's Planned Route API is
// WASM-only; the bridge relays it over two SimConnect client data areas.
// Without the bridge installed nothing answers: the HELLO is dropped after
// its retries and BridgeHello reports false.

import (
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/irai/fshub/msfs/bridge"
	"github.com/irai/fshub/simconnect"
)

// Client data ids, definitions: private to this SimConnect connection.
const (
	bridgeAreaToClient    = 0x46530001
	bridgeAreaToBridge    = 0x46530002
	clientDataPeriodOnSet = 3  // SIMCONNECT_CLIENT_DATA_PERIOD_ON_SET
	exceptionAlreadyMade  = 32 // SIMCONNECT_EXCEPTION_ALREADY_CREATED
)

var ErrNoBridge = errors.New("msfs: fshub bridge not connected")

// EFBRouteHandlers receive bridge events. They are called from the
// SimConnect dispatch goroutine and must not block.
type EFBRouteHandlers struct {
	// Route: a route from the EFB, pushed by "Send Route To Avionics"
	// (SourceEFBBroadcast) or answering RequestEFBRoute (SourceEFBQuery).
	Route func(src bridge.RouteSource, r bridge.Route)
	// Request: the player pressed "Sync Route From Avionics". Answer at most
	// once with RespondEFBRouteRequest, within 60 s, and only if this
	// navigator should provide the route: the aircraft's own avionics may
	// answer too, and the EFB expects a single answer.
	Request func(id int64)
	// Result: the bridge's answer to RequestEFBRoute (no route) or
	// RespondEFBRouteRequest.
	Result func(res bridge.Result)
	// Hello: the bridge (re)started or answered our HELLO.
	Hello func(h bridge.Hello)
}

type efbBridge struct {
	link        *bridge.Link
	toClientDef uint32
	toBridgeDef uint32
	reqID       uint32
	createIDs   [2]uint32 // packet ids of CreateClientData (ALREADY_CREATED is fine)
	stop        chan struct{}
	stopOnce    sync.Once

	mu       sync.Mutex
	handlers EFBRouteHandlers
	hello    bridge.Hello
	helloOK  bool
	route    bridge.Route
	routeSrc bridge.RouteSource
	routeOK  bool
}

// setupBridge maps and creates the two client data areas, subscribes to the
// bridge's area and says HELLO.
func (s *FS2020) setupBridge() error {
	b := &s.efb
	sc := s.simConnect
	b.stop = make(chan struct{})
	if err := sc.MapClientDataNameToID(bridge.AreaToClient, bridgeAreaToClient); err != nil {
		return err
	}
	if err := sc.MapClientDataNameToID(bridge.AreaToBridge, bridgeAreaToBridge); err != nil {
		return err
	}
	// both sides create both areas; whoever is second gets ALREADY_CREATED
	for i, area := range []uint32{bridgeAreaToClient, bridgeAreaToBridge} {
		if err := sc.CreateClientData(area, bridge.AreaSize, 0); err != nil {
			return err
		}
		b.createIDs[i] = sc.GetLastSentPacketID()
	}
	b.toClientDef = sc.NewDefineID()
	b.toBridgeDef = sc.NewDefineID()
	if err := sc.AddToClientDataDefinition(b.toClientDef, 0, bridge.AreaSize, 0, simconnect.UNUSED); err != nil {
		return err
	}
	if err := sc.AddToClientDataDefinition(b.toBridgeDef, 0, bridge.AreaSize, 0, simconnect.UNUSED); err != nil {
		return err
	}
	b.reqID = sc.NewRequestID()
	if err := sc.RequestClientData(bridgeAreaToClient, b.reqID, b.toClientDef, clientDataPeriodOnSet, 0, 0, 0, 0); err != nil {
		return err
	}

	b.link = bridge.NewLink(func(frame []byte) error {
		return sc.SetClientData(bridgeAreaToBridge, b.toBridgeDef, 0, frame)
	}, s.bridgeMessage)
	go func() {
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-b.stop:
				return
			case <-t.C:
				if err := b.link.Tick(); err != nil {
					slog.Debug("msfs: bridge resend", "error", err)
				}
			}
		}
	}()
	return b.link.Send(bridge.EncodeHello(bridge.Hello{Protocol: bridge.ProtocolVersion, Software: "fshub"}))
}

func (s *FS2020) stopBridge() {
	if s.efb.stop != nil {
		s.efb.stopOnce.Do(func() { close(s.efb.stop) })
	}
}

// bridgeException reports whether e is an expected ALREADY_CREATED for the
// bridge areas.
func (s *FS2020) bridgeException(e simconnect.RecvException) bool {
	return e.Exception == exceptionAlreadyMade && e.SendID != 0 &&
		(e.SendID == s.efb.createIDs[0] || e.SendID == s.efb.createIDs[1])
}

// bridgeClientData handles RECV_CLIENT_DATA; false if it is not ours.
func (s *FS2020) bridgeClientData(msg simconnect.Message) bool {
	obj, data := msg.ToRecvSimObjectData() // SIMCONNECT_RECV_CLIENT_DATA has the same layout
	if s.efb.link == nil || obj.RequestID != s.efb.reqID {
		return false
	}
	if err := s.efb.link.Receive(data); err != nil {
		slog.Error("msfs: bridge ack", "error", err)
	}
	return true
}

func (s *FS2020) bridgeMessage(b []byte) {
	m, err := bridge.DecodeMessage(b)
	if err != nil {
		slog.Error("msfs: bridge message", "error", err)
		return
	}
	e := &s.efb
	e.mu.Lock()
	h := e.handlers
	e.mu.Unlock()
	switch m.Type {
	case bridge.MsgHello:
		hello := bridge.DecodeHello(m)
		slog.Info("msfs: fshub bridge connected", "software", hello.Software, "protocol", hello.Protocol, "capabilities", hello.Capabilities)
		e.mu.Lock()
		e.hello, e.helloOK = hello, true
		e.mu.Unlock()
		if hello.Has(bridge.CapRouteEFBGet) {
			e.link.Send(bridge.EncodeGetRoute()) // re-sync
		}
		s.calcHello(hello)
		if h.Hello != nil {
			h.Hello(hello)
		}
	case bridge.MsgRoute:
		src, r, err := bridge.DecodeRouteMsg(m)
		if err != nil {
			slog.Error("msfs: bridge route", "error", err)
			return
		}
		slog.Debug("msfs: EFB route", "source", src, "from", r.DepartureAirport.Ident, "to", r.DestinationAirport.Ident, "legs", len(r.Legs))
		e.mu.Lock()
		e.route, e.routeSrc, e.routeOK = r, src, true
		e.mu.Unlock()
		if h.Route != nil {
			h.Route(src, r)
		}
	case bridge.MsgRouteRequest:
		id, err := bridge.DecodeRouteRequest(m)
		if err != nil {
			slog.Error("msfs: bridge route request", "error", err)
			return
		}
		slog.Debug("msfs: EFB asks for the avionics route", "id", id)
		if h.Request != nil {
			h.Request(id)
		}
	case bridge.MsgResult:
		res := bridge.DecodeResult(m)
		if res.Status != bridge.StatusOK && res.Status != bridge.StatusNoRoute {
			slog.Warn("msfs: bridge result", "ref", res.Ref, "status", res.Status, "text", res.Text)
		}
		if h.Result != nil {
			h.Result(res)
		}
	case bridge.MsgCalcResult, bridge.MsgWatchValues:
		s.calcMessage(m)
	default:
		slog.Debug("msfs: bridge message ignored", "type", m.Type)
	}
}

// SetEFBRouteHandlers sets the callbacks for bridge events.
func (s *FS2020) SetEFBRouteHandlers(h EFBRouteHandlers) {
	s.efb.mu.Lock()
	s.efb.handlers = h
	s.efb.mu.Unlock()
}

// BridgeHello returns the bridge's HELLO, if it has connected.
func (s *FS2020) BridgeHello() (bridge.Hello, bool) {
	s.efb.mu.Lock()
	defer s.efb.mu.Unlock()
	return s.efb.hello, s.efb.helloOK
}

// EFBRoute returns the last route received from the EFB.
func (s *FS2020) EFBRoute() (bridge.Route, bridge.RouteSource, bool) {
	s.efb.mu.Lock()
	defer s.efb.mu.Unlock()
	return s.efb.route, s.efb.routeSrc, s.efb.routeOK
}

// RequestEFBRoute asks the bridge for the route currently on the EFB; it
// arrives through the Route handler (or a Result with StatusNoRoute).
func (s *FS2020) RequestEFBRoute() error {
	if _, ok := s.BridgeHello(); !ok {
		return ErrNoBridge
	}
	return s.efb.link.Send(bridge.EncodeGetRoute())
}

// RespondEFBRouteRequest answers a "Sync Route From Avionics" request with
// r. The bridge answers each id once; the outcome arrives as a Result.
func (s *FS2020) RespondEFBRouteRequest(id int64, r bridge.Route) error {
	if _, ok := s.BridgeHello(); !ok {
		return ErrNoBridge
	}
	return s.efb.link.Send(bridge.EncodeRouteResponse(id, r))
}
