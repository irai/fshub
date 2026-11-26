package msfs

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/irai/fshub/simconnect"
)

// ListAirport is one airport of the simulator's world list: ident, ICAO
// region and position only (names and runways come from AirportFacility).
type ListAirport struct {
	Ident  string  `json:"i"`
	Region string  `json:"r,omitempty"`
	Lat    float64 `json:"a"`
	Lon    float64 `json:"o"`
	ElevFt float64 `json:"e"`
}

// AllAirports returns every airport in the simulator's navigation database
// (SimConnect_RequestAllFacilities), for spelling idents. That call needs
// MSFS 2024's protocol, so it opens its own short connection with it and
// leaves the main connection as it is; MSFS 2020 answers with an error.
// Like the rest of the simulator's data, keep the list in memory only.
// Positions are rounded to 1e-5° (about 1 m) and elevation to 1 ft, which
// keeps the list small on the bus.
func (h *FS2020) AllAirports(timeout time.Duration) ([]ListAirport, error) {
	return allAirports(timeout)
}

func allAirports(timeout time.Duration) ([]ListAirport, error) {
	sc, err := simconnect.OpenWith("fshub airports", simconnect.DefaultAddr, simconnect.SunRise)
	if err != nil {
		return nil, err
	}
	defer sc.Close()
	deadline := time.Now().Add(timeout)
	sc.SetReadDeadline(deadline)
	b := make([]byte, 4<<20)
	msg, err := sc.GetNextDispatch(b)
	if err != nil {
		return nil, fmt.Errorf("msfs: airport list: open: %w", err)
	}
	if msg.Type() != simconnect.RECV_OPEN {
		return nil, errors.New("msfs: airport list: no open answer")
	}
	const reqID = 1
	if err := sc.RequestAllFacilities(simconnect.FACILITY_LIST_TYPE_AIRPORT, reqID); err != nil {
		return nil, err
	}
	var out []ListAirport
	seen := map[uint32]bool{}
	for {
		msg, err := sc.GetNextDispatch(b)
		if err != nil {
			return nil, fmt.Errorf("msfs: airport list: %d of the parts: %w", len(seen), err)
		}
		switch msg.Type() {
		case simconnect.RECV_EXCEPTION:
			return nil, fmt.Errorf("msfs: airport list: simulator exception %d", msg.ToRecvException().Exception)
		case simconnect.RECV_AIRPORT_LIST:
			l, err := msg.ToRecvAirportList()
			if err != nil {
				return nil, err
			}
			if l.RequestID != reqID || seen[l.EntryNumber] {
				continue
			}
			seen[l.EntryNumber] = true
			for _, a := range l.Airports {
				if a.Ident != "" {
					out = append(out, ListAirport{Ident: a.Ident, Region: a.Region,
						Lat: math.Round(a.Lat*1e5) / 1e5, Lon: math.Round(a.Lon*1e5) / 1e5, ElevFt: math.Round(a.AltitudeM / ftToM)})
				}
			}
			if uint32(len(seen)) >= l.OutOf {
				return out, nil
			}
		}
	}
}
