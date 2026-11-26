package sim

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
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

// AirportLister is a simulator that lists every airport it has (MSFS 2024,
// msfs.FS2020.AllAirports).
type AirportLister interface {
	AllAirports(timeout time.Duration) ([]msfs.ListAirport, error)
}

// serveAirportList puts the simulator's world airport list on the bus as
// the object navbus.FacAirportList (gzipped JSON), once per connection, so
// navigators on any host can spell any airport the simulator has. It is
// kept in memory only, like the other facility objects.
func serveAirportList(ctx context.Context, l AirportLister, port bus.Port) {
	start := time.Now()
	list, err := l.AllAirports(time.Minute)
	if err != nil {
		slog.Warn("sim: simulator airport list", "error", err)
		return
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(list); err != nil || zw.Close() != nil {
		return
	}
	if ctx.Err() != nil {
		return
	}
	port.Objects().Put(navbus.FacAirportList, navbus.FacSchema, buf.Bytes())
	slog.Info("sim: simulator airport list", "airports", len(list), "bytes", buf.Len(), "took", time.Since(start).Round(time.Millisecond))
}

// Describe implements Extension.
func (Procs) Describe(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdProcFetch)
	d.Owns = append(d.Owns, bus.ObjectSchema{Name: "fac/*", Min: navbus.FacSchema, Max: navbus.FacSchema})
	d.Caps = append(d.Caps, navbus.CapProcs)
}

// Run implements Extension.
func (Procs) Run(ctx context.Context, p *Panel, port bus.Port) {
	if l, ok := p.Sim.(AirportLister); ok {
		go serveAirportList(ctx, l, port)
	}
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
