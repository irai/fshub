package sim

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/simnav"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/panels/navbus"
)

// Procs serves PROC_FETCH: airport and navaid facility records from the
// simulator's navigation database (MSFS only). Each answer is stored as an
// object of the sim panel ("fac/..."), which the navigator fetches and
// turns into procedures with its own waypoint data (gns/simnav). The
// objects are kept in memory only; a navigator may keep the airport's
// waypoint (not its procedures) in its host's waypoint cache.
type Procs struct{}

// Describe implements Extension.
func (Procs) Describe(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdProcFetch)
	d.Owns = append(d.Owns, bus.ObjectSchema{Name: "fac/*", Min: navbus.FacSchema, Max: navbus.FacSchema})
	d.Caps = append(d.Caps, navbus.CapProcs)
}

// Run implements Extension.
func (Procs) Run(ctx context.Context, p *Panel, port bus.Port) {
	src, ok := p.Sim.(simnav.Source)
	port.Serve(labels.CmdProcFetch, func(c bus.Cmd) bus.Result {
		if !ok {
			return bus.Result{Status: labels.StatusUnsupported}
		}
		q := labels.DecodeText(c.Rec).Text
		var name string
		var v any
		var err error
		if strings.HasPrefix(q, "NAV:") {
			parts := strings.SplitN(q, ":", 3)
			region := ""
			if len(parts) == 3 {
				region = parts[2]
			}
			name = navbus.FacNavaidPrefix + parts[1] + "/" + region
			v, err = src.NavaidFacility(parts[1], region, 5*time.Second)
		} else {
			name = navbus.FacAirportPrefix + strings.ToUpper(q)
			v, err = src.AirportFacility(strings.ToUpper(q), 5*time.Second)
		}
		if errors.Is(err, msfs.ErrFacilityNotFound) {
			return bus.Result{Status: labels.StatusError, Rec: []byte(navbus.NotFound)}
		}
		if err != nil {
			return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
		}
		b, err := json.Marshal(v)
		if err != nil {
			return bus.Result{Status: labels.StatusError}
		}
		port.Objects().Put(name, navbus.FacSchema, b)
		return bus.Result{Status: labels.StatusOK, Rec: []byte(name)}
	})
	<-ctx.Done()
}
