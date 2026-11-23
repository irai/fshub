package navbus

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/simnav"
	"github.com/irai/fshub/msfs"
)

// Facility objects served by the sim panel for PROC_FETCH.
const (
	FacAirportPrefix = "fac/apt/"
	FacNavaidPrefix  = "fac/nav/"
	FacSchema        = 1 // JSON of the msfs facility structs
	CapProcs         = "procs.sim"
	NotFound         = "facility not found"
)

// ProcSource is a simnav.Source that asks the sim panel over the bus, so a
// navigator on any host flies the simulator's procedures.
type ProcSource struct{ Port bus.Port }

var _ simnav.Source = ProcSource{}

func (s ProcSource) fetch(query string, timeout time.Duration, v any) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var simAddr bus.Addr
	for _, p := range s.Port.Directory().ByRole("sim") {
		if p.Desc != nil && p.Desc.HasCap(CapProcs) {
			simAddr = p.Addr
		}
	}
	if simAddr == 0 {
		return errors.New("navbus: no simulator procedures on the bus")
	}
	res, err := s.Port.Command(ctx, bus.To(simAddr), labels.CmdProcFetch, labels.TextCmd{Text: query}.Append(nil))
	if err != nil {
		return err
	}
	if res.Status != labels.StatusOK {
		if string(res.Rec) == NotFound {
			return msfs.ErrFacilityNotFound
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
func (s ProcSource) AirportFacility(ident string, timeout time.Duration) (*msfs.FacilityAirport, error) {
	var fa msfs.FacilityAirport
	if err := s.fetch(strings.ToUpper(ident), timeout, &fa); err != nil {
		return nil, err
	}
	return &fa, nil
}

// NavaidFacility implements simnav.Source.
func (s ProcSource) NavaidFacility(ident, region string, timeout time.Duration) (*msfs.FacilityNavaid, error) {
	var fn msfs.FacilityNavaid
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
