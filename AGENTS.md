# AGENTS.md

Guide for AI coding agents (and people) working on fshub. Read this first,
then the doc for the area you are changing.

## What fshub is

A Go hub that connects home-cockpit panels to flight simulators (MSFS
2020/2024 through SimConnect, X-Plane 12 over UDP). It contains:

- clean-room software avionics: a GNS 530W-style unit and a GTN 625-style
  unit;
- a protocol for Raspberry Pi Pico hardware panels on USB serial;
- an MSFS 2024 WASM bridge to the EFB.

It is moving to a networked cockpit: many fshub instances on a LAN sharing
panels over fsbus.

## Documents to read

| Doc | Read it when |
|---|---|
| [docs/network-architecture.md](docs/network-architecture.md) | Working on anything multi-panel, networked, the panel contract, the gateway, the bus, or protocol versioning. It is the design of record and is built; its "Implementation status" section lists deviations and what is untested. It defines the terminology, so use its terms. |
| [gns/README.md](gns/README.md) | Working on `gns/...` or the shared nav engine. Holds the **clean-room rules**, package layout, data sources and simulator output modes. |
| [gtn/README.md](gtn/README.md) | Working on `gtn/...`. |
| [msfs/bridge/PROTOCOL.md](msfs/bridge/PROTOCOL.md) | Working on the MSFS bridge, or designing any binary protocol. Its TLV and extension rules are the house style for fsbus too. |
| [msfs/bridge/wasm/README.md](msfs/bridge/wasm/README.md) | Building the WASM bridge package. |
| [docs/realsimgear.md](docs/realsimgear.md) | Working on RealSimGear hardware: the serial protocol as observed, each model's control map, and how fshub detects and captures units. |
| [docs/usb-controls.md](docs/usb-controls.md) | Working on throttle quadrants, switch boxes and other USB game controllers (the Honeycomb Bravo), or adding one. |
| [docs/gma340-design.md](docs/gma340-design.md) | Working on the audio panel or the simulator's audio selection. Built; not yet tried with MSFS or X-Plane. |
| [docs/simulator-controls.md](docs/simulator-controls.md) | Working on what panels can change in MSFS and X-Plane. Written from the code by `TestSupportTable` (`panels/sim`); don't edit it by hand. |
| [simconnect/readme.md](simconnect/readme.md) | Working on the SimConnect binding. |
| [docs/mcp.md](docs/mcp.md) | Working on the gateway's MCP endpoint (`/mcp`, `app/mcp.go`, `app/mcp`), or using it to drive fshub from a code agent. |
| `gns/checks/`, `gtn/checks/` | Before changing avionics behaviour: what has been checked against the guide or trainer, and how. |

## Terminology (from the architecture doc)

| Term | Meaning |
|---|---|
| FS host | The computer running the simulator. |
| fshub host | A networked device running one or more fshub app instances. |
| fshub app | The `fshub` binary. |
| instance | One running fshub process. |
| panel | A simulated aircraft device on the bus. It can be a software panel, a hardware panel (Pico on USB), an adapter panel, or the sim panel. |
| panel type / name / address / descriptor | What the panel is (`garmin.gtn650`) / what people see (`GTN#1`) / its 8-bit bus address / its self-description. |
| gateway | The role of the one instance connected to the sim. It hosts the sim panel. |
| bus (fsbus) | The CAN-like protocol between panels, on the network and on USB. |

Don't say "node" or "server". Use the terms above.

## Repository layout

| Path | What |
|---|---|
| `main.go`, `run.go` | The `fshub` command. Run with no arguments: everything is detected, and every flag is optional. `fshub bus dump` is the one subcommand. |
| `panel/` | Today's CSV panel transport (serial with crc8, TCP). It becomes a legacy adapter under the network design. |
| `fs/` | Simulator-neutral types: `FlightSimulatorInterface`, `Variable` table (`variables.go`), panel message structs (`proto.go`, which is copied into panel firmware). |
| `msfs/`, `simconnect/`, `msfs/bridge/` | MSFS connection, SimConnect binding, EFB bridge (Go side and `wasm/` C side). |
| `xplane/` | X-Plane 12 UDP connection (RREF/DREF/CMND, BECN). |
| `gns/` | GNS 530W unit plus shared packages: `geo`, `navdb`, `nav`, `link` (sim coupling), `simnav`, `terrain`, `airspace`, `gfx`, `efbroute`. |
| `gtn/unit/` | GTN 625 unit, with the GNC 355 (`gnc.go`) and GTN 635 (`gtn635.go`) as further models. It reuses the shared `gns/...` packages. |
| `cmd/` | There are no stand-alone unit commands: the units run as panels of `fshub`, and nothing under `cmd/` may connect to a simulator. |
| `cmd/tcppanel` | A CLI test client for the CSV panel protocol. |
| `hardware/` | 3D-printable hardware (CadQuery script and STL). |
| `docs/` | Cross-cutting design docs. |
| `bus/` | fsbus: the instance (discovery, election, signals, commands, objects), transports (`udpnet`, in-process `memnet`), `bus dump`. `bus/codec` and `bus/labels` are TinyGo-safe and shared with Pico firmware; `bus/labels/registry.lock` and `bus/testdata/` guard compatibility. |
| `panels/` | One package per panel type, registered in `panels/all`: `sim` (the gateway's sim panel and coupler; `sim/demo` is the demo aircraft used when no simulator runs), `garmin/gtn625`, `garmin/gtn635` and `garmin/gnc355` (the GTN 635 and GNC 355 models of `gtn/unit`), `garmin/gns530`, `garmin/navpanel` (what those four navigator panels share: the unit on the bus, its databases, crossfill, the 200 ms loop, and the GTN family's input, XPDR, traffic, page and face; each navigator package holds only its model, page and hooks), `garmin/g1000` (a G1000 PFD and MFD, two panel types: softkeys, each display's own FMS crossfilled on GPS 1, the radios, transponder and autopilot keys; see its README), `garmin/gdu1210` (a TXi GDU 1210 PFD/MFD/EIS display; see its README), `garmin/gi275` (a GI 275, round, touch and one knob, two panel types: the PFD, a primary ADI, and the MFD, a standby ADI with a page ring of HSI, maps, traffic, terrain, data and engine pages; see its README), `garmin/g5` (a
G5, upright screen, one knob and a power button, two panel types: the
attitude indicator and the HSI; see its README), `garmin/efis` (what the Garmin flight displays share: the attitude display, the HSI, the map, synthetic vision, where the runways are and the level ground under them, traffic and terrain alerting, CDI source reading, engine gauges and profiles, tapes' helpers, sensor reading), `garmin/gfc600` (fshub's own autopilot, flying through the controls with the servos on the sim panel, `sim/servo.go`; see its README), `stec/system50` (an S-TEC System 50-style two-axis rate autopilot with a GNSS steering switch, flying through the same servos; see its README), `garmin/gma340` (a GMA 340 audio panel, driving the simulator's own audio panel; see its README), `instructor` (the instructor panel: places the aircraft, fails systems and panels now or later, and, in `instructor/coach`, the flight instructor that holds the student to the flight plan in the navigator or runs a lesson, takes the plates it names from the gateway, checks track, altitude, approach path, heading, speed limits, frequency and squawk, gives the instructor's and ATC's lines and a debrief; see its README), `flightctl` (the Demo Aircraft window: the demo aircraft from outside over the real ground, with the controls to fly it; it works with the demo aircraft only), `csvpanel` (legacy CSV hardware), `native` (TinyGo Picos), `navdata`, `adapters/*`. `navbus` is the shared navigator glue (including COM tuning, `com.go`); `ui` is the look the fshub window and the instructor panel share (colours, buttons, failure cards, unit tiles); `failures` is what can fail in the cockpit and how to fail it, for both; `avsys` is the numbered systems (GPS 1, COM 2, AP 1): which unit is the primary, and the shared state of a system's units (`Controls` is what a panel uses); `simcalc` lets any panel run MSFS calculator code (L-vars, H-events) through the sim panel. `face` draws a panel's bezel (keys, knobs) in Go for a window or a Pi's screen; a panel type with a bezel registers its face from its own `face.go`. |
| `app/`, `display/` | The fshub app (the system screen every host shows, drawn by `app/sysui` from `app/system.go`; panels, web server on :8600, Pi screen, panel windows, the gateway's MCP endpoint for code agents at `/mcp`) and the display devices: the Linux framebuffer with touch, and desktop windows with the mouse as touch, through Win32 on Windows and a pure-Go X11 client (`x11.go`, `x11window.go`) on Linux. |
| `hid/` | Reads USB game controllers, shared with the simulator, and sets their lights. Windows only. |
| `sound/` | Plays a panel's alert tone and spoken messages from its window: winmm and SAPI on Windows, the players on the PATH on Linux. |
| `firmware/` | TinyGo Pico library (`fsbuspico`) and an example panel. |
| `install/` | Windows install script, Pi systemd unit, cross-build script. |

## Build and test

Go 1.27 module `github.com/irai/fshub`. The development machine is Windows
(PowerShell).

```powershell
go build ./...
go vet ./...
go test ./...
go test ./gtn/...                                        # one area
$env:GTN_SCREENSHOTS="C:\some\dir"; go test ./gtn/...    # also save a PNG of each step
go build -o fshub.exe .; .\fshub.exe -panel gtn625       # http://localhost:8600
```

- To see a unit with no simulator, click Fly the demo aircraft in
  the fshub window.

- Tests must pass without a simulator, network data or user data. Use the
  demo data (`navdb.Demo()`) and the hand-written fixtures in `testdata/`.
- Run `gofmt` on everything you change. Run `go vet` before committing.
- For a UI change, look at it running (the demo flight in its window), not
  just at the test results.

## Rules that must not be broken

### Clean-room avionics (`gns/`, `gtn/`, and any future Garmin-style panel)

Allowed sources:

- Garmin's published pilot's guides and quick references;
- behaviour observed on the running Windows trainer;
- public navigation maths;
- open data;
- the user's own sim nav database, read at run time.

**Never** disassemble, decompile or read the trainer's binaries or data files.
Never use Garmin or Jeppesen databases, logos, fonts or artwork. Never commit
trainer screenshots: describe them in words in check records. The full rules
are in `gns/README.md`.

The same applies to protocols. fsbus copies the *architecture* of Garmin
systems (LRUs, crossfill, ARINC 429-style labels and status), never Garmin's
unpublished wire formats.

### Data licensing

Never commit or redistribute:

- `earth_fix.dat` / `earth_nav.dat` (licensed with X-Plane);
- the simulator's navigation data. Outside the gateway's cache below, keep
  it in memory;
- SRTM tiles, OpenAir files, OurAirports dumps or VFR waypoint files (users
  supply these);
- downloaded terrain tiles (fetched at run time into the user's cache
  folder; keep each source's credits in `gns/terrain/sources.go`);
- trainer files.

**Airspace.** The gateway sends the hosts of the cockpit the airspaces
within 300 NM of the aircraft (`airspace/near`), from its OpenAir file, which
may be X-Plane's. Those hosts keep them in memory, never in a file. Never
send the file itself or the whole list.

**Simulator database cache.** The gateway keeps the navigation database of
the user's own simulator on disk (`panels/sim/navcache`), so the navigators
have the same airports, fixes and procedures when the simulator is not
running. The rules:

- it is a run-time artifact, made while fshub is connected to the
  simulator. It is never in the repository, never in an export or an
  installer, and never in a test (tests use hand-written fixtures);
- on the gateway only, in the user's cache folder
  (`<user cache dir>/fshub/simnav`). Other hosts get records from it the way
  they get them from the simulator: one at a time through the gateway's sim
  panel (`PROC_FETCH`, the `fac/*` objects). The cache is never copied to
  another host as a whole;
- it holds what the simulator gives: each airport's facility record
  (runways, frequencies, SIDs, STARs, approaches), the navaids its
  approaches are flown on, and the world airport, waypoint and navaid
  lists;
- it follows the simulator. Each answer from the simulator goes into it, and
  a background crawl fetches the rest. A record is up to date when it was
  fetched from the simulator's current database (a hash of its lists) in
  the current AIRAC cycle; anything else is fetched again. An airport the
  simulator no longer lists is removed;
- it serves the panels the same way whatever the simulator. The sim panel
  answers from the cache; a panel never knows, and must never ask, which
  simulator the data came from. A simulator that has facility records
  (a `facility.Source`) only keeps the cache in step: a record that is
  missing or not up to date is fetched from it first. A simulator that has
  none (X-Plane, the demo aircraft) leaves the cache as it is;
- it is the only copy on disk. No other host and no panel keeps simulator
  navigation data in a file.

Tests use small hand-written fixtures, for example `gns/navdb/testdata/kxmp.cifp`
(a fictional airport).

### Protocols and registries

These apply to `msfs/bridge` now and to fsbus when it is built:

- Readers skip unknown message types, labels, tags, commands and flag bits.
- A tag, label, command, variable number or panel type code **never changes
  meaning and is never reused**. New data gets a new number.
- Records only grow at the end. Missing trailing fields take documented
  defaults.
- Registries (labels, commands, sim-variable numbers, panel types) are
  append-only, and a CI lock-file check will enforce this.
- Gate features on **capabilities**, not on version comparisons.
- The fsbus codec and label packages must compile under **TinyGo** for the
  Pico: no reflection, no `fmt`, no maps on the hot path, no allocation when
  encoding.
- `fs.Variable` IDs come from declaration order (`id()`). Never put them on
  the wire or in files.

### Network architecture invariants

These are built (`bus`, `panels`); see `docs/network-architecture.md`. Keep new code compatible
with them now:

- A panel reaches other panels, the sim and peers **only through its `Port`
  (the bus)**, even inside one process.
- Panels find each other by **role and capability**, never by panel type.
- Only the sim panel (on the gateway) writes to the simulator. Only one
  coupler drives the sim GPS and CDI course. No panel's coupling writes the
  heading bug; it belongs to the pilot. fshub's own autopilot moves the
  flight controls only through the sim panel's servos (`SERVO_CMD`).
- The gateway holds no state that can't be rebuilt, so failover is cheap.
- Adding a panel type touches only its own package, one registry line and
  the registry tables.
- Adding a simulator touches only its own package and one line in
  `panels/sim/simulators.go`. Only one simulator is active in a cockpit,
  and the demo aircraft turns off when a real one runs.

### Systems and primaries

When several panels do the same job, the gateway decides whose input
reaches the simulator, and the panels stay the same. This is built for
every function (`panels/avsys`, `panels/sim/avsys.go`,
`panels/sim/actuators.go`); the design is "Systems for every function" in
`docs/network-architecture.md`. All the rules, and how the shared code
keeps them, are in "Shared avionics state: the invariants" there: read it
before you add a state that several panels show or change. These rules must
hold:

- Each function has numbered **systems**: GPS 1, AP 1 and its controls,
  COM 1, COM 2, NAV 1, NAV 2, XPDR 1, AUDIO 1. A panel with several functions is a
  unit of each (a GTN 635 is a GPS, a COM and an XPDR unit), with its own
  system number and its own primary per function.
- **Nothing is assigned automatically.** A unit is on system 1 unless the
  cockpit profile moves it. No panel hard-codes a radio or system index:
  ask `avsys.NumberOf` or `Controls.System`.
- **The primary is the first unit in**, and it stays the primary while it
  keeps sending. One exception: the autopilot the pilot switches on, while
  none flies, becomes the primary of AP 1 (`AP_SHARED` `Engaged`, decided by
  the gateway). Don't add another election rule or a take-over command.
- **Units always send and never check whether they are the primary.** The
  sim panel's actuator for a system takes the primary's input and ignores
  the rest.
- **A panel changes a system through `avsys.Controls`**, never with a
  SIM_* command of its own. Call `Set`, `Inc`, `SetString` or `Toggle`,
  or hand a raw command to `Take`. The sim panel refuses a unit that
  writes its own system's variable directly (`REFUSED`). A new function
  gets a command label, a state type and an actuator; a new variable of
  an existing function goes in `avsys.VarFunction`.
- **Units of one system show the same state.** Don't write these rules
  again; use `avsys.Shared` (a state in a label) or `avsys.ObjectShare`
  (a state in an object). Flight control systems use `avsys.APShare`,
  whatever their type:
  1. only a pilot action raises the version, or a mode change the primary
     autopilot makes itself;
  2. a unit adopts only a strictly newer version, and adopting never
     raises it;
  3. an actuator writes on a new version only, the fields it changed,
     and of those only what the simulator does not already have;
  4. a unit follows the simulator's read-back, except fields it just
     changed, held for the settle time;
  5. a unit that joins adopts; its start-up state is never adopted;
  6. the state outlives the unit it was set on, but never all of the units;
  7. a standby changes nothing except by a pilot's action on it.

  A new autopilot type keeps them with the shared code only, and goes in
  `apFlyHDG` (`panels/all/outlive_test.go`): "A new autopilot type" in
  `docs/network-architecture.md`.
- **It works with no setup.** A second panel of a kind must work the
  moment it starts, as a unit of system 1.
- Test a change here on the in-process bus (`panels/all/systems_test.go`):
  count the simulator's writes, and check they stop.
## Code conventions

- **Logging**: `log/slog` with a lowercase package prefix on the message and
  key/value pairs: `slog.Error("gtn: transponder code", "error", err)`. Don't
  log the same error in a loop: rate-limit it, as `panels/sim/procs.go`
  `cacheErr` does.
- **Errors**: wrap with `%w`. Use sentinel errors (`ErrMsgInvalid`,
  `ErrNoFlightSimulator`) for cases callers check.
- **Concurrency**: device types (`gtn/unit.Unit`, `gns/unit.Unit`) document
  that exported methods are safe for concurrent use. They hold one mutex, and
  callbacks queued while it is held run after it is released (`pending`).
  Keep that pattern. Sim handlers run on the dispatch goroutine, so do the
  work in a new goroutine.
- **Comments**: a doc comment on every exported identifier. Explain *why*,
  and cite the source of avionics behaviour, for example a pilot's guide
  section ("PG 14.4") or "trainer".
- **Dependencies**: keep them minimal (the module has one). Ask before adding
  one. Never add one to anything a Pico imports.
- **Tests**: table-driven where it fits. Scenario tests drive a unit through
  keys and touches the way a pilot would (`gns/unit/scenario_test.go`).
- **Prose** (READMEs, docs, check records, UI messages): plain English, short
  sentences, active voice, no marketing words.

## Check records

Avionics behaviour is checked against the pilot's guide and the trainer, and
recorded in `<pkg>/checks/YYYY-MM-DD-<topic>.md`. Each record has:

- a title: `# Check record: <topic> (<date>)`;
- **Sources**: the guide edition and section, and what was observed on the
  trainer;
- **Evidence**: the tests run and the manual runs done;
- a table of what matches, with columns *Behaviour | Source | Test*;
- what differs or is not done yet.

Add or update a check record whenever you add or change avionics behaviour.

## Commits

Conventional commits, with the area as scope and an imperative summary:

```
feat(gtn): Waypoint Info pages
fix(xplane): VLOC data, HSI source and 8.33 kHz COM for the GNS
docs: unified panel model and protocol versioning
```

Scopes in use: `gns`, `gtn`, `msfs`, `xplane`, `hardware`, `docs`. Add
`bus`, `gateway` and `panel` as those areas are built. The body says what
changed and why. Never commit secrets, user data or licensed data (see
above).

**Merging locally.** Branch names are temporary, so they must not appear in
the history of `main`:

- Rebase the branch onto `main`, run the tests, then run
  `git merge --ff-only <branch>` on `main`.
- To update a branch, rebase it. Don't merge `main` into it.
- If a merge commit is really needed, write its message with `-m`, as a
  conventional commit that says what the work is. Never keep git's default
  `Merge branch '...'`.
- Don't rewrite commits already pushed to `main`.
