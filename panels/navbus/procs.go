package navbus

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/simnav"
)

// Facility objects served by the sim panel for PROC_FETCH.
const (
	FacAirportPrefix = "fac/apt/"
	FacNavaidPrefix  = "fac/nav/"
	// FacAirportList is the simulator's world airport list (gzipped JSON
	// of []facility.ListAirport), for spelling idents.
	FacAirportList = "fac/airports"
	// FacWaypointList is the simulator's world waypoint list (gzipped JSON
	// of []facility.ListWaypoint): the enroute fixes.
	FacWaypointList = "fac/waypoints"
	FacSchema       = 1 // JSON of the msfs facility structs
	CapProcs        = "procs.sim"
	// CapWaypointList: the sim panel serves FacWaypointList.
	CapWaypointList = "nav.waypoint_list"
	NotFound        = "facility not found"
)

// ProcSource is a simnav.Source that asks the sim panel over the bus, so a
// navigator on any host flies the simulator's procedures.
type ProcSource struct{ Port bus.Port }

var _ simnav.Source = ProcSource{}

// procsAddr is the sim panel that answers PROC_FETCH (on the gateway, MSFS
// connected), or 0.
func procsAddr(port bus.Port) bus.Addr {
	var simAddr bus.Addr
	for _, p := range port.Directory().ByRole("sim") {
		if p.Desc != nil && p.Desc.HasCap(CapProcs) {
			simAddr = p.Addr
		}
	}
	return simAddr
}

// AirportFetcher fetches an airport waypoint from the simulator over the bus
// (for refreshing the waypoint cache).
func AirportFetcher(port bus.Port, timeout time.Duration) navdb.WaypointFetcher {
	return func(ident string) (*navdb.Waypoint, error) {
		fa, err := ProcSource{port}.AirportFacility(ident, timeout)
		if errors.Is(err, facility.ErrNotFound) {
			return nil, navdb.ErrNoWaypoint
		}
		if err != nil {
			return nil, err
		}
		return simnav.AirportWaypoint(fa), nil
	}
}

func (s ProcSource) fetch(query string, timeout time.Duration, v any) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	simAddr := procsAddr(s.Port)
	if simAddr == 0 {
		return errors.New("navbus: no simulator procedures on the bus")
	}
	res, err := s.Port.Command(ctx, bus.To(simAddr), labels.CmdProcFetch, labels.TextCmd{Text: query}.Append(nil))
	if err != nil {
		return err
	}
	if res.Status != labels.StatusOK {
		if string(res.Rec) == NotFound {
			return facility.ErrNotFound
		}
		return errors.New("navbus: " + string(res.Rec))
	}
	obj, err := s.Port.Objects().Fetch(ctx, simAddr, string(res.Rec), FacSchema)
	if err != nil {
		return err
	}
	return json.Unmarshal(obj.Data, v)
}

// AirportFacility implements simnav.Source.
func (s ProcSource) AirportFacility(ident string, timeout time.Duration) (*facility.Airport, error) {
	var fa facility.Airport
	if err := s.fetch(strings.ToUpper(ident), timeout, &fa); err != nil {
		return nil, err
	}
	return &fa, nil
}

// NavaidFacility implements simnav.Source.
func (s ProcSource) NavaidFacility(ident, region string, timeout time.Duration) (*facility.Navaid, error) {
	var fn facility.Navaid
	if err := s.fetch("NAV:"+ident+":"+region, timeout, &fn); err != nil {
		return nil, err
	}
	return &fn, nil
}

// ProcDB returns a procedure database that fetches airports from the
// simulator over the bus, falling back to fallback (a CIFP, or nil).
func ProcDB(port bus.Port, db *navdb.DB, fallback *navdb.ProcDB) *navdb.ProcDB {
	return navdb.NewFetchProcDB(simnav.Fetcher(ProcSource{port}, db, 5*time.Second), 3*time.Second, fallback)
}
