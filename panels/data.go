package panels

// The data fshub brings in for the panels (docs/network-architecture.md,
// "Data services"). Each kind, and each of its sources, has a switch for the
// whole cockpit in the cockpit profile. A panel works without any of them,
// and shows that it has none.
//
// The names are kept in the profile, so they never change meaning and are
// never reused.

// Kinds of data. A panel type lists the ones it uses in Info.Data.
const (
	DataAirports   = "airports"
	DataNavaids    = "navaids"
	DataFixes      = "fixes"
	DataProcedures = "procedures"
	DataAirspace   = "airspace"
	DataTerrain    = "terrain"
	DataTraffic    = "traffic"
	DataVFR        = "vfr" // VFR waypoints
)

// Sources of data. A source of a kind is named by DataSource. Downloaded
// terrain has the ID of its terrain.Source.
const (
	SourceOurAirports = "ourairports" // the OurAirports files
	SourceSimulator   = "simulator"   // the simulator, through the gateway
	SourceXPlane      = "xplane"      // files of the X-Plane installed on a host
	SourceBuiltin     = "builtin"     // fshub's own few waypoints around Sydney
	SourceCIFP        = "cifp"        // the FAA CIFP file (-cifp)
	SourceFile        = "file"        // a file or folder given at the start (-airspace, -terrain), or the VFR waypoint file
)

// DataSource names a source of a kind of data: "airports/ourairports".
func DataSource(kind, source string) string { return kind + "/" + source }

// DataOff has the kinds of data and the sources that are off, true for
// each. The zero value is everything on.
type DataOff map[string]bool

// On reports whether a source of a kind of data is used: both are on.
func (o DataOff) On(kind, source string) bool {
	return !o[kind] && !o[DataSource(kind, source)]
}
