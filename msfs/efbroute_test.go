package msfs

import (
	"bytes"
	"testing"

	"github.com/irai/fshub/msfs/bridge"
)

// bridgePeer plays the WASM bridge. Frames are queued, like SimConnect
// delivers them, and moved by flush.
type bridgePeer struct {
	s          *FS2020
	link       *bridge.Link
	toPeer     [][]byte
	toClient   [][]byte
	fromClient [][]byte
}

func newBridgePeer() *bridgePeer {
	p := &bridgePeer{s: &FS2020{}}
	p.s.efb.link = bridge.NewLink(func(f []byte) error { p.toPeer = append(p.toPeer, bytes.Clone(f)); return nil }, p.s.bridgeMessage)
	p.link = bridge.NewLink(func(f []byte) error { p.toClient = append(p.toClient, bytes.Clone(f)); return nil },
		func(m []byte) { p.fromClient = append(p.fromClient, m) })
	return p
}

func (p *bridgePeer) flush() {
	for len(p.toPeer) > 0 || len(p.toClient) > 0 {
		toPeer, toClient := p.toPeer, p.toClient
		p.toPeer, p.toClient = nil, nil
		for _, f := range toPeer {
			p.link.Receive(f)
		}
		for _, f := range toClient {
			p.s.efb.link.Receive(f)
		}
	}
}

func TestBridgeHelloRouteRequest(t *testing.T) {
	p := newBridgePeer()
	s, peer := p.s, p.link
	fromClient := &p.fromClient
	p.flush() // nothing yet

	var routes []bridge.Route
	var requests []int64
	s.SetEFBRouteHandlers(EFBRouteHandlers{
		Route:   func(_ bridge.RouteSource, r bridge.Route) { routes = append(routes, r) },
		Request: func(id int64) { requests = append(requests, id) },
	})

	if err := s.RequestEFBRoute(); err != ErrNoBridge {
		t.Errorf("before HELLO: %v", err)
	}

	peer.Send(bridge.EncodeHello(bridge.Hello{Protocol: 1, Software: "test", Capabilities: []string{bridge.CapRouteEFBGet}}))
	p.flush()
	if h, ok := s.BridgeHello(); !ok || h.Software != "test" {
		t.Fatalf("hello %+v %v", h, ok)
	}
	// the client re-syncs with GET_ROUTE
	if len(*fromClient) != 1 {
		t.Fatalf("client sent %d messages", len(*fromClient))
	}
	if m, _ := bridge.DecodeMessage((*fromClient)[0]); m.Type != bridge.MsgGetRoute {
		t.Errorf("client sent type %d", m.Type)
	}

	r := bridge.Route{DepartureAirport: bridge.ICAO{Type: 'A', Ident: "YSSY"}, Legs: []bridge.Leg{{Fix: bridge.ICAO{Type: 'V', Ident: "RIC"}}}}
	peer.Send(bridge.EncodeRoute(bridge.SourceEFBBroadcast, r))
	p.flush()
	if len(routes) != 1 || routes[0].DepartureAirport.Ident != "YSSY" {
		t.Fatalf("routes %+v", routes)
	}
	if got, src, ok := s.EFBRoute(); !ok || src != bridge.SourceEFBBroadcast || len(got.Legs) != 1 {
		t.Errorf("EFBRoute %+v %d %v", got, src, ok)
	}

	peer.Send(bridge.EncodeRouteRequest(77))
	p.flush()
	if len(requests) != 1 || requests[0] != 77 {
		t.Fatalf("requests %v", requests)
	}
	if err := s.RespondEFBRouteRequest(77, r); err != nil {
		t.Fatal(err)
	}
	p.flush()
	if len(*fromClient) != 2 {
		t.Fatalf("client sent %d messages", len(*fromClient))
	}
	m, _ := bridge.DecodeMessage((*fromClient)[1])
	id, _ := m.Get(bridge.TagRequestID)
	if m.Type != bridge.MsgRouteResponse || id.I64() != 77 {
		t.Errorf("response type %d id %d", m.Type, id.I64())
	}
}
