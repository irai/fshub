package bridge

import "fmt"

// Capabilities advertised by bridges speaking protocol version 1.
const (
	CapRouteEFBGet       = "route.efb.get"
	CapRouteEFBBroadcast = "route.efb.broadcast"
	CapRouteEFBRequest   = "route.efb.request"
)

// RouteSource says why a ROUTE message was sent.
type RouteSource uint8

const (
	SourceEFBBroadcast RouteSource = 1 // "Send Route To Avionics"
	SourceEFBQuery     RouteSource = 2 // answer to GET_ROUTE
)

// Status is a RESULT status.
type Status uint8

const (
	StatusOK             Status = 0
	StatusError          Status = 1
	StatusUnsupported    Status = 2
	StatusNoRoute        Status = 3
	StatusUnknownRequest Status = 4
)

func (s Status) String() string {
	switch s {
	case StatusOK:
		return "ok"
	case StatusError:
		return "error"
	case StatusUnsupported:
		return "unsupported"
	case StatusNoRoute:
		return "no route"
	case StatusUnknownRequest:
		return "unknown request"
	}
	return fmt.Sprintf("status(%d)", uint8(s))
}

// Hello identifies a peer.
type Hello struct {
	Protocol     uint16
	Software     string
	Capabilities []string
}

// Has reports whether the peer advertised capability c.
func (h Hello) Has(c string) bool {
	for _, x := range h.Capabilities {
		if x == c {
			return true
		}
	}
	return false
}

// Result answers a client message.
type Result struct {
	Ref       MsgType
	Status    Status
	Text      string
	RequestID int64
	HasID     bool
}

// EncodeHello builds a HELLO message.
func EncodeHello(h Hello) []byte {
	w := NewMessage(MsgHello)
	w.U16(TagProtocolVersion, h.Protocol)
	w.Str(TagSoftware, h.Software)
	for _, c := range h.Capabilities {
		w.Str(TagCapability, c)
	}
	return w.Bytes()
}

// DecodeHello reads a HELLO message.
func DecodeHello(m Message) Hello {
	var h Hello
	for _, r := range m.Records {
		switch r.Tag {
		case TagProtocolVersion:
			h.Protocol = r.U16()
		case TagSoftware:
			h.Software = r.Str()
		case TagCapability:
			h.Capabilities = append(h.Capabilities, r.Str())
		}
	}
	return h
}

// EncodeGetRoute builds a GET_ROUTE message.
func EncodeGetRoute() []byte { return NewMessage(MsgGetRoute).Bytes() }

// EncodeRoute builds a ROUTE message (bridge side; used by tests).
func EncodeRoute(src RouteSource, r Route) []byte {
	w := NewMessage(MsgRoute)
	w.U8(TagSource, uint8(src))
	w.Route(r)
	return w.Bytes()
}

// DecodeRouteMsg reads a ROUTE message.
func DecodeRouteMsg(m Message) (RouteSource, Route, error) {
	var src RouteSource
	if r, ok := m.Get(TagSource); ok {
		src = RouteSource(r.U8())
	}
	rec, ok := m.Get(TagRoute)
	if !ok {
		return src, Route{}, ErrMalformed
	}
	r, err := DecodeRoute(rec)
	return src, r, err
}

// EncodeRouteRequest builds a ROUTE_REQUEST message (bridge side; tests).
func EncodeRouteRequest(id int64) []byte {
	w := NewMessage(MsgRouteRequest)
	w.I64(TagRequestID, id)
	return w.Bytes()
}

// DecodeRouteRequest reads a ROUTE_REQUEST message.
func DecodeRouteRequest(m Message) (int64, error) {
	r, ok := m.Get(TagRequestID)
	if !ok {
		return 0, ErrMalformed
	}
	return r.I64(), nil
}

// EncodeRouteResponse builds a ROUTE_RESPONSE message.
func EncodeRouteResponse(id int64, r Route) []byte {
	w := NewMessage(MsgRouteResponse)
	w.I64(TagRequestID, id)
	w.Route(r)
	return w.Bytes()
}

// DecodeResult reads a RESULT message.
func DecodeResult(m Message) Result {
	var res Result
	for _, r := range m.Records {
		switch r.Tag {
		case TagRefMsgType:
			res.Ref = MsgType(r.U16())
		case TagStatus:
			res.Status = Status(r.U8())
		case TagText:
			res.Text = r.Str()
		case TagRequestID:
			res.RequestID, res.HasID = r.I64(), true
		}
	}
	return res
}
