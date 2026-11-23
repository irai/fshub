// Package navdata shares navigation data files between fshub hosts, so a
// Pi needs no copy step: an instance started with -data runs a navdata
// panel (DATA#n) that serves the files as objects, and an instance without
// data fetches them into its cache.
//
// Only the OurAirports CSV files are shared: they are public domain.
// earth_fix.dat comes with the user's X-Plane licence and is never sent;
// terrain and airspace files stay with the host they were given to.
package navdata

import (
	"context"
	"encoding/json"
	"errors"
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels"
)

// Type is the panel type name.
const Type = "fshub.navdata"

// Role and object names.
const (
	Role     = "navdata"
	ObjIndex = "navdata/index"
	ObjFile  = "navdata/file/"
	Schema   = 1
)

// Files is what is shared (public-domain OurAirports data).
var Files = []string{"airports.csv", "navaids.csv", "runways.csv", "airport-frequencies.csv"}

// Entry is one shared file in the index.
type Entry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Hash string `json:"hash"`
}

func hashOf(b []byte) string {
	h := fnv.New64a()
	h.Write(b)
	return strconv.FormatUint(h.Sum64(), 16)
}

// Server serves a data folder.
type Server struct{ Dir string }

// Descriptor implements bus.Panel.
func (s *Server) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindAdapter)
	d.Impl = "fshub navdata"
	d.Roles = []string{Role}
	d.Owns = []bus.ObjectSchema{{Name: "navdata/*", Min: Schema, Max: Schema}}
	return d
}

// Run implements bus.Panel.
func (s *Server) Run(ctx context.Context, port bus.Port) error {
	var idx []Entry
	for _, f := range Files {
		b, err := os.ReadFile(filepath.Join(s.Dir, f))
		if err != nil {
			continue
		}
		e := Entry{Name: f, Size: int64(len(b)), Hash: hashOf(b)}
		idx = append(idx, e)
		port.Objects().Put(ObjFile+f, Schema, b)
	}
	b, _ := json.Marshal(idx)
	port.Objects().Put(ObjIndex, Schema, b)
	<-ctx.Done()
	return nil
}

// Fetch copies the shared files from the first navdata panel on the bus
// into dir, skipping files it already has with the same hash. It waits up
// to wait for a server to appear. changed reports whether any file was
// written.
func Fetch(ctx context.Context, in *bus.Instance, dir string, wait time.Duration) (changed bool, err error) {
	deadline := time.Now().Add(wait)
	var src bus.PanelInfo
	for {
		if l := in.Directory().ByRole(Role); len(l) > 0 && !l[0].Local {
			src = l[0]
			break
		}
		if time.Now().After(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	io, err := in.FetchObject(cctx, src.Addr, ObjIndex, Schema)
	if err != nil {
		return false, err
	}
	var idx []Entry
	if err := json.Unmarshal(io.Data, &idx); err != nil {
		return false, err
	}
	if len(idx) == 0 {
		return false, errors.New("navdata: the server has no files")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	for _, e := range idx {
		path := filepath.Join(dir, filepath.Base(e.Name))
		if b, err := os.ReadFile(path); err == nil && hashOf(b) == e.Hash {
			continue
		}
		changed = true
		o, err := in.FetchObject(cctx, src.Addr, ObjFile+e.Name, Schema)
		if err != nil {
			return false, err
		}
		if hashOf(o.Data) != e.Hash {
			return false, errors.New("navdata: " + e.Name + " changed while copying")
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, o.Data, 0o644); err != nil {
			return false, err
		}
		if err := os.Rename(tmp, path); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// Have reports whether dir holds the airports file.
func Have(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "airports.csv"))
	return err == nil
}

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Navigation data server", New: func(cfg panels.Config) (bus.Panel, error) {
		dir := cfg.Options["dir"]
		if dir == "" {
			return nil, errors.New("navdata: no data folder")
		}
		return &Server{Dir: dir}, nil
	}})
}
