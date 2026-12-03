package msfs

import (
	"fmt"
	"math"
	"time"

	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/simconnect"
)

// ListAirport is one airport of the simulator's world list: ident, ICAO
// region and position only (names and runways come from AirportFacility).
type ListAirport = facility.ListAirport

// ListWaypoint is one waypoint of the simulator's world list.
type ListWaypoint = facility.ListWaypoint

// AllAirports returns every airport in the simulator's navigation database
// (SimConnect_RequestAllFacilities), for spelling idents. That call needs
// MSFS 2024's protocol, so it opens its own short connection with it and
// leaves the main connection as it is; MSFS 2020 answers with an error.
// Like the rest of the simulator's data, the list is never redistributed
// (AGENTS.md, "Data licensing"). Positions are rounded to 1e-5° (about 1 m) and elevation to 1 ft, which
// keeps the list small on the bus.
func (h *FS2020) AllAirports(timeout time.Duration) ([]ListAirport, error) {
	var out []ListAirport
	err := allFacilities("airport list", simconnect.FACILITY_LIST_TYPE_AIRPORT, simconnect.RECV_AIRPORT_LIST,
		simconnect.Message.ToRecvAirportList, timeout, func(a simconnect.FacilityListAirport) {
			out = append(out, ListAirport{Ident: a.Ident, Region: a.Region,
				Lat: round5(a.Lat), Lon: round5(a.Lon), ElevFt: math.Round(a.AltitudeM / ftToM)})
		})
	return out, err
}

// AllWaypoints returns every waypoint (intersection) in the simulator's
// navigation database, the same way as AllAirports and with the same
// limits: MSFS 2024 only, never redistributed. The facility records give
// no enroute fixes by themselves, so this list is how navigators get the
// fixes of the simulator's AIRAC cycle.
func (h *FS2020) AllWaypoints(timeout time.Duration) ([]ListWaypoint, error) {
	var out []ListWaypoint
	err := allFacilities("waypoint list", simconnect.FACILITY_LIST_TYPE_WAYPOINT, simconnect.RECV_WAYPOINT_LIST,
		simconnect.Message.ToRecvWaypointList, timeout, func(a simconnect.FacilityListAirport) {
			out = append(out, ListWaypoint{Ident: a.Ident, Region: a.Region, Lat: round5(a.Lat), Lon: round5(a.Lon)})
		})
	return out, err
}

func round5(v float64) float64 { return math.Round(v*1e5) / 1e5 }

// allFacilities requests the whole list of one facility type on its own
// MSFS 2024 connection and calls add for each entry with an ident.
func allFacilities(what string, listType uint32, recv simconnect.RECV_ID,
	decode func(simconnect.Message) (simconnect.RecvAirportList, error),
	timeout time.Duration, add func(simconnect.FacilityListAirport)) error {
	sc, err := simconnect.OpenWith("fshub "+what, simconnect.DefaultAddr, simconnect.SunRise)
	if err != nil {
		return err
	}
	defer sc.Close()
	sc.SetReadDeadline(time.Now().Add(timeout))
	b := make([]byte, 4<<20)
	msg, err := sc.GetNextDispatch(b)
	if err != nil {
		return fmt.Errorf("msfs: %s: open: %w", what, err)
	}
	if msg.Type() != simconnect.RECV_OPEN {
		return fmt.Errorf("msfs: %s: no open answer", what)
	}
	const reqID = 1
	if err := sc.RequestAllFacilities(listType, reqID); err != nil {
		return err
	}
	seen := map[uint32]bool{}
	for {
		msg, err := sc.GetNextDispatch(b)
		if err != nil {
			return fmt.Errorf("msfs: %s: %d of the parts: %w", what, len(seen), err)
		}
		switch msg.Type() {
		case simconnect.RECV_EXCEPTION:
			return fmt.Errorf("msfs: %s: simulator exception %d", what, msg.ToRecvException().Exception)
		case recv:
			l, err := decode(msg)
			if err != nil {
				return err
			}
			if l.RequestID != reqID || seen[l.EntryNumber] {
				continue
			}
			seen[l.EntryNumber] = true
			for _, a := range l.Airports {
				if a.Ident != "" {
					add(a)
				}
			}
			if uint32(len(seen)) >= l.OutOf {
				return nil
			}
		}
	}
}
