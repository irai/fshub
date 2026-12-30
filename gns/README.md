# gns — clean-room GNS 530W/430W-style navigator in Go

This package is a **clean-room** reimplementation of the behaviour of a
Garmin GNS 530W / 430W style GPS/NAV/COM unit, written in Go so it runs on any
platform and can be driven from fshub's simulator connections (MSFS, X-Plane).

## Clean-room rules (keep these)

Sources allowed:

- Garmin's published **pilot guides and quick references** (user documentation).
- **Observed behaviour** of the running Windows trainer: screenshots, key
  presses and what the screen does in response.
- Public navigation maths (great-circle formulas) and **open data**
  (OurAirports, user-supplied X-Plane `earth_fix.dat` / `earth_nav.dat`, the
  FAA's public-domain CIFP for procedures, public terrain tiles downloaded
  at run time or user-supplied SRTM `.hgt` tiles).
- The user's own **simulator navigation database**, read at run time through
  the public SimConnect Facilities API (MSFS procedures, `gns/simnav`). Like
  `earth_fix.dat` it is licensed with the simulator: never commit or
  redistribute it. It is kept in memory, and on disk only in the gateway's
  run-time copy of the simulator's database, in the user's cache folder
  (AGENTS.md, "Simulator database cache").

Never used:

- Disassembly, decompilation or reading of the trainer's `.exe`/`.dll` files,
  `sys_nand0` or any of its data files (`terrain.*`, `basemap.bin`, `worldwide.bin`).
- Garmin/Jeppesen databases, logos, fonts or artwork. Nothing from the trainer
  install is shipped with or loaded by this code.

## Layout

| Package        | Role |
|----------------|------|
| `gns/geo`      | Great-circle maths: distance, bearing, cross/along track, projection. |
| `gns/navdb`    | Waypoint database (airports, VOR, NDB, intersections, user wpts) with ident lookup, Spell'N'Find, nearest search; loaders for OurAirports CSV, X-Plane fix files and FAA CIFP procedures (`procedures.go`). |
| `gns/nav`      | Navigation engine: Direct-To, flight plans, leg sequencing, OBS/SUSP, CDI scaling (ENR/TERM/approach), procedures and their leg types (`procedure.go`), computed data (DTK, BRG, DIS, ETE, ETA, XTK, TKE...). |
| `gns/terrain`  | Terrain elevation from `.hgt` tiles, downloaded as you fly into a size-limited cache (`cache.go`, sources in `sources.go`) or from a user folder: interpolated lookup, a coarse max-per-30" grid for drawing, highest terrain within a radius / along a route, Grid-MORA-style safe altitude. |
| `gns/terrain/relief` | How every unit draws terrain: the maps' topographic and relative shading (smooth per-pixel heights, anti-aliased colour edges, hill shading, a conservative mode that never draws a peak lower) and the synthetic vision view (height-field columns over a height pyramid), and `Cache`, which keeps a display's terrain between frames until the view moves. The GNS, GTN, GDU 1210 and GI 275 all use it. |
| `gns/airspace` | OpenAir airspace parser (classes, floor/ceiling, polygons, DA/DB arcs, circles) with inside / near / projected-entry queries. |
| `gns/gfx`      | Minimal raster canvas (lines, circles, bitmap text) used to draw the screen. |
| `gns/unit`     | The device: keys and knobs, page groups (NAV/WPT/AUX/NRST), FPL and Direct-To pages, COM/VLOC tuning, cursor data entry, messages, and `Draw()` for the 320x234 530W screen. |
| `gns/simnav`   | Airport procedures from the simulator's navigation database (MSFS Facilities API via `msfs.AirportFacility`), converted to `navdb` procedures and fetched per airport on first use. |
| `gns/link`     | Simulator output: the CDI course (NAV1 OBS), and on MSFS an external GPS override (`fs.GPSDriver`) so the sim HSI and autopilot NAV mode follow the navigator. It never writes the heading bug. |
| `panels/garmin/gns530` | The unit as a panel of the fshub app, with its bezel (`face.go`, laid out by `layout.json`) for a window, a Pi or the browser. It reaches the simulator only through the gateway. |

## Run it

The unit runs as a panel of the `fshub` app. There is no stand-alone GNS
command: one would open its own simulator connection beside the gateway's.

```
fshub -panel gns530                         # the GNS on this host
fshub -panel gns530 -data D:\navdata        # OurAirports CSVs (+ optional earth_fix.dat)
fshub -panel gns530 -cifp D:\navdata\FAACIFP18   # + US procedures
fshub -panel gns530 -terrain D:\srtm        # your own tiles (default: downloaded as you fly)
fshub -panel gns530 -airspace D:\navdata\airspace.txt   # OpenAir airspace file
```

Open http://localhost:8600 and pick the GNS. With MSFS or X-Plane running on
the gateway the unit follows it; with none, turn the demo aircraft on from
the fshub window for a flight near Sydney. Keyboard: arrows turn the right knobs, Enter = ENT,
Esc = CLR, d = Direct-To, f = FPL, m = MENU, c = cursor.

## Simulator output

AUX > Setup 2 > SIMULATOR OUTPUT:

- **AP COUPLING**: `Auto` (recommended) tests the simulator GPS at the start
  of each flight and whenever the aircraft changes: after 5 s it writes a
  test course (heading + 90°, 1 NM right) for 2 s, reads back the sim's GPS
  DTK and HSI needle, removes the test and restores the HSI source. If the
  aircraft shows the course it uses `GPS override`, otherwise `Course only`;
  the result shows under the setting. Many MSFS 2024 aircraft run their own
  avionics and ignore the legacy GPS variables (the PA28-236 Dakota takes the
  cross-track but not the course), so this is decided per aircraft.
  `Off` and `Course only` leave the sim GPS alone. `GPS override` (MSFS
  only) writes the navigator's DTK, bearing, distance and cross-track into
  the simulator GPS (`GPS OVERRIDDEN`), so the HSI and the autopilot NAV/GPS
  mode follow the navigator. Selecting Off, VLOC on the CDI key, or quitting
  (Ctrl-C) hands the GPS back. No mode writes the heading bug: it belongs to
  the pilot and the autopilot's HDG mode. (An earlier `GPSS (HDG bug)` mode
  steered through the heading bug; it was removed because it took the bug
  away from the pilot.)
- **HSI COURSE** (on by default): writes DTK to the CDI course, NAV1 OBS, in
  every AP COUPLING mode (not in OBS mode, where the panel course knob sets
  the navigator's OBS instead, and not on VLOC).
- **CDI key = VLOC**: the CDI and station window use the simulator's NAV1
  receiver (deviation, TO/FROM, ident, radial, DME), and the simulator HSI is
  switched to NAV1.

### EFB flight plan sync (MSFS 2024)

Needs the `fshub-bridge` Community package (`msfs/bridge/wasm`, see its
README). The `fshub` app installs it into MSFS 2024 at startup. Once the
bridge connects, the FPL page MENU gains "Activate EFB FPL?". These are our
additions: the real 530W has no EFB link.

- **EFB → GNS:** pressing "Send Route To Avionics" on the EFB opens an EFB
  FLIGHT PLAN window ("Activate flight plan?"). If another menu is open, the
  "EFB flight plan received" message is queued and FPL MENU > "Activate EFB
  FPL?" opens the window instead. Airports and fixes come from `-data` (the
  nearest of duplicate idents along the route). The SID, STAR and approach
  (with its runway and transitions) come from the procedure source and load
  as the PROC key would. Lat/lon EFB points become user waypoints. Fixes that
  can't be found are skipped, with a message for each. Airways are not
  expanded: the plan goes direct to the airway exit fix, and a message says
  so. The EFB's current route is also offered when the bridge connects, but
  only while the GNS has no flight plan. A route equal to the active plan is
  ignored.
- **GNS → EFB:** pressing "Sync Route From Avionics" on the EFB sends the
  active flight plan at once, with no prompt, so getting a plan into the
  aircraft's avionics takes only the two EFB buttons ("Sync Route From
  Avionics", then "Send Route To Avionics"). MSFS has no way to push a route
  to the avionics without them. All the fshub navigators share one plan
  (crossfill), so it does not matter which one answers. A plan that only
  mirrors the simulator's GPS leg is not sent: the aircraft's own avionics
  answer instead. After a sync, a change to the plan shows "Flight plan
  changed: sync the EFB" once. Airports go as airports and procedures by
  name. Other
  waypoints go as lat/lon points named after the waypoint, because the open
  data has no ICAO region codes to make VOR, NDB and intersection idents
  unique.

### Simulator GPS leg (MSFS, fshub app)

A plan entered in the simulator's own avionics (its GNS 530 or G1000) can't
be read whole over SimConnect: MSFS 2024 publishes only the active leg, as
the FROM and TO positions (`GPS WP PREV/NEXT LAT/LON`), with no waypoint
count or names. The sim panel puts that leg on the bus (`SIM_GPS_LEG`), and
a GNS or GTN with no flight plan shows it:

- The leg is a two-waypoint plan, TO active, with the comment `SIM GPS
  LEG`. Each position takes the name of the database fix within 0.1 NM
  (airport, VOR, NDB, then intersection); one with no fix becomes a user
  waypoint `SIMFR` or `SIMTO`. With no FROM (a sim direct-to), it is a
  direct-to TO.
- When the sim moves to its next leg, the navigator does too. When the sim
  plan is removed, the mirrored plan is cleared.
- A plan the pilot builds (more than two waypoints, a procedure, or a
  direct-to off the leg) stops the mirroring until it is deleted. The
  mirrored leg is not crossfilled: each navigator follows the sim itself.
- While fshub overrides the sim GPS (AP COUPLING `GPS override`), the GPS
  variables are fshub's own output, so there is no sim leg.

The message "Following simulator GPS flight plan leg" shows when it starts.
This is an fshub addition, not 530W behaviour. The full plan, with
procedures, needs the EFB bridge above. Check record:
gtn/checks/2026-11-24-sim-ground-velocity-and-gps-leg.md.

In the demo (`-sim demo`), the demo aircraft flies the active leg in NAV mode
in a 10 kt crosswind. Live MSFS 2024 results: gns/checks/2026-11-22-sim-output.md.

## Scope (first slice)

Implemented:
- Power-up: database page and instrument panel self-test (ENT, ENT), then Map.
- NAV: Default NAV (5 configurable fields, boxed CDI), Map (north/track up,
  CLR declutter, fly-by turn arcs), NAVCOM, TERRAIN (track up, 360°/120°
  views, 1–100 NM on RNG, red within 100 ft below / yellow 100–1000 ft below
  the GPS altitude, "ftG" altitude, aviation data on CLR, MENU Inhibit/Enable
  Terrain, "TERRAIN NOT AVAILABLE"), Satellite Status (receiver status,
  EPU, HFOM, VFOM from the GPS sensor's integrity report; no satellites).
- Terrain annunciator (left column): Ter N/A (no data, no fix or outside the
  tiles), Ter INHB, TERRAIN (yellow caution / red warning) from a simplified
  forward look-ahead: terrain within the phase clearance (ENR 700 ft, TERM
  350 ft) in the next 60 s, or within 100 ft below in the next 30 s.
- ESA (highest terrain within 10 NM of the route ahead) and MSA (within 10 NM
  of present position) data items, cleared by 1000 ft (2000 ft above 5000 ft)
  and rounded up to 100 ft, from the terrain tiles rather than Grid MORAs.
- WPT: airport info/runways/frequencies, intersection, NDB, VOR.
- NRST: airports (two-line rows, Setup 2 criteria), intersections, NDBs, VORs,
  airspace (up to nine, status and time to entry; ENT for class, agency,
  frequency to COM standby, floor/ceiling).
- Airspace (OpenAir file): boundaries on the Map and Default NAV maps (CLR
  declutter -1 hides MOA/other, -2 hides all), alert messages "Airspace ahead
  -- less than 10 minutes", "Airspace near and ahead", "Near airspace less than
  2nm", "Inside Airspace" (3-D, constant-altitude projection), disabled within
  30 NM of the arrival airport when an approach is loaded; AGL and surface
  limits above the terrain under the aircraft when `-terrain` tiles cover it;
  "Review Airspace?" from the map pointer (ENT on an open area inside an
  airspace: information, frequency to COM standby).
- AUX: Flight Planning (fuel, trip, density alt / TAS / winds), Utility
  (departure time, flight timer, odometer, max speed, RAIM Prediction), Setup 1 (CDI scale,
  ILS CDI Capture Auto/Manual, arrival alarm, airspace alarms per type and
  altitude buffer, UTC/local time), Setup 2 (map orientation, nearest
  criteria, SBAS Selection).
- FPL: active plan (WAYPOINT INFORMATION pop-up entry, activate leg, invert,
  store, delete, procedure headers and IA/FA/MA tags) and a 19-plan catalog
  saved to disk (create, edit, activate, invert & activate, copy, delete).
- FPL menu Closest Point of FPL? (reference waypoint, BRG/DIST to the closest
  point along the plan, Load? adds a user waypoint named from the reference;
  "Invalid closest pt of FPL") and Parallel Track? (1–99 NM left/right on
  TF/DF legs outside the approach, "-P" on the legs, GPS-PTK, magenta offset
  line with the original in white, "PTK end in xx sec" the offset distance
  before the last leg it can be flown on, Cancel?).
- Direct-To, OBS/SUSP (OBS course from the sim's HSI), CDI scaling ENR/TERM,
  fly-by turn anticipation (15° bank, at most one minute of lead, "now"
  4 s before the arc), "Next DTK" alerts at fly-over fixes and arc ends,
  arrival alerts; Cancel Direct-To resumes the plan on the closest leg.
  A Direct-To pressed while tracking away from the waypoint starts its
  course where the turn onto it can end, and roll steering flies the turn
  (fshub's own; gns/checks/2026-11-29-direct-to-turn.md).
  With roll steering the engine gives a fly-by arc's turn rate 2 s ahead
  (`Solution.SteerRate`, half the roll-in plus half a second), so an
  autopilot is banked where the arc starts and level where it ends
  (fshub's own; panels/garmin/gfc600/checks/2026-12-06-ysbk-rnav-11c-z.md).
  Distances are on the WGS-84 ellipsoid, as the trainer shows them
  (gns/checks/2026-11-24-turns-and-distances.md).
- VNAV page (target altitude, offset, profile, VSR, messages) and VSR/FLOW fields.
- COM/VLOC tuning and flip-flop (121.5 on hold), auto-tune from lists.
- PROC: Select Approach/Arrival/Departure with procedure, transition
  (approaches: VECTORS first) and runway windows, "GPS" designation,
  Load?/Activate?, Activate Approach? (with Restart Approach?), Activate
  Vectors-To-Final? ("VTF" on the active leg), monitoring-only reminder for
  non-GPS approaches; FPL menu Select/Remove Approach, Arrival, Departure.
- Procedure legs: IF, TF, DF, CF, RF and AF (DME arc) arcs, PI procedure
  turn (outbound leg + "PTURN" leg, sequenced when turned inbound), FD/CD/VD/FC
  ("D13.0" points), CA/VA/FA ("3000ft", SUSP unless a baro altitude is
  supplied), VM/FM/VI/CI/VR/CR ("man seq", SUSP, OBS to sequence), HM/HA
  (SUSP) and HF (one circuit) holds with "Hold direct/parallel/teardrop".
- Approach mode: LPV / L/VNAV / LP / LNAV+V / LNAV from the data (SBAS path
  point or the simulator's LPV, LNAV/VNAV and LP flags, coded vertical
  angle), CDI 1.0 NM tightening over the last 2 NM to the final segment's
  scale at the FAF. On the final segment LNAV and LNAV+V are the lesser of
  0.3 NM and 2°, down to 350 ft; LPV, LP and L/VNAV narrow at 2° to the
  350 ft course width exactly at the threshold, as a localizer does
  (L/VNAV at most 0.3 NM; gns/checks/2026-11-29-final-approach-scale.md);
  VTF the same from activation (max 1 NM); "Arriving at
  waypoint" and SUSP/FROM at the MAP, OBS starts the missed approach (MAPR,
  0.3 NM). From sixty seconds before the FAF the level of service is
  checked against the GPS receiver's integrity: without it an LPV, LP,
  L/VNAV or LNAV+V becomes LNAV ("Approach downgraded - Use LNAV minima",
  no glidepath), and without even LNAV's the approach is aborted; INTEG
  when integrity is lost en route (gns/checks/2026-11-29-integrity.md).
  DPRT (0.3 NM) on a departure procedure within 30 NM of the
  departure airport.
- ILS CDI capture: on an activated ILS/LOC/LDA/SDF approach with the
  localizer tuned, the CDI switches to VLOC within 1.2 NM of the final course
  between 2 and 15 NM before the FAF (once per activation; AUX Setup 1
  Manual turns it off; immediate rather than gradual). "Select VLOC on CDI for
  approach" and "Select appropriate frequency for approach" within 3 NM of
  the FAF. The localizer comes from the FAF leg's recommended navaid; its
  frequency from the simulator (CIFP: matched by the sim receiver's ident).
- Holds and procedure turns: CDI on the inbound course (as the guide says),
  roll-steering output (`Solution.SteerMag` / `SteerXTKNM`) around the whole
  racetrack (standard rate or 25° bank) and through the procedure turn; hold
  timer on the Default NAV page, reset abeam the fix outbound and when turning
  inbound. The simulator GPS gets the racetrack's cross-track, so the
  simulator's autopilot flies it too, and its HSI needle shows it
  (gns/checks/2026-12-29-user-holds.md).
- Along Track waypoints and holds at a waypoint that the pilot of a GTN or
  GNC 355 puts in the plan (`gns/nav/userleg.go`, `directhold.go`;
  gns/checks/2026-12-29-user-holds.md). The GNS flies and shows them; it
  cannot make them.
- CDI scale ramps between 2.0 and 1.0 NM over the mile 30–31 NM from the
  departure/destination airport; on-unit OBS course page (Default NAV MENU
  "Set OBS Course?" while in OBS mode; layout ours).
- Map: MENU Setup Map? (orientation North/Track/DTK up, auto zoom, aviation
  data, per-type ranges with the trainer's defaults), Measure Dist?, Data
  Fields On/Off?, Change Fields?; panning pointer (CRSR) with bearing/distance,
  waypoint under the pointer, Direct-To to it or to "+MAP"; auto zoom on the
  Map (to 1 NM) and Default NAV (to 5 NM, MENU Enable Auto Zoom?).
- User waypoints (WPT USER page): create at present position or from a
  reference waypoint/radial/distance, delete, REF/RAD/DIS from the nearest
  VOR; NRST USER page; saved with the flight plan catalog.
- WPT airport approach/arrival/departure pages (list, transition/runway, MENU
  Load into Active FPL?); APT INFO search by facility name or city.

Not yet: obstacles (FAA Digital Obstacle File), terrain pop-up alerts, PDA
and the potential-impact-point symbol, Ter Test / TER FAIL annunciations,
Copernicus GeoTIFF tiles, nearest center/FSS (not in OpenAir data),
satellites on the Satellite Status page, base map, the 430W screen layout, the "Bad geometry"
check for parallel track beyond the active leg. Value entry on AUX/VNAV uses
knob increments rather than digit-by-digit entry. Which leg becomes active
after editing the plan in flight (closest leg or same index) is unconfirmed;
ours keeps the index (Cancel Direct-To uses the closest leg, as the guide
says).

## Data

Click **Download** beside OurAirports in Settings, Data (`app/navfetch.go`),
or point `fshub -data <dir>` at a folder containing OurAirports
`airports.csv`, `navaids.csv`, `airport-frequencies.csv`, `runways.csv`
(download from https://ourairports.com/data/) and optionally an X-Plane
`earth_fix.dat` for intersections. MSFS 2024 and an installed X-Plane give
navaids too (see "Navaids" below).

### Database cycle

The units show the navigation database's AIRAC cycle with its effective
and expiry dates, as the real units do: on the GNS power-up page, and on
the GTN and GNC start-up and database info pages. X-Plane's
`earth_fix.dat` states its cycle in its header, and fshub keeps that cycle
with the loaded data (`navdb.Version`). Data that states no cycle (the
simulator's own, the open data, the demo data) is taken as current, so the
cycle shown is the one in effect today. Cycle dates are computed from the
public AIRAC calendar (`navdb.Cycle`).

### Procedures from MSFS

With `-sim msfs` (MSFS 2020 or 2024) approaches, SIDs and STARs come from
the simulator's own navigation database, which the simulator updates every
AIRAC cycle and which covers airports worldwide (Australia included). Each
airport is requested once, the first time its procedures are needed (PROC
key, WPT APT APPROACH/ARRIVAL/DEPARTURE pages), and the three nearest
airports are fetched in the background; a page waits up to 3 s for the
answer. Fix positions come with the procedure legs, and fixes are matched to
`-data` waypoints of the same ident within 1 NM so pages show their names.
Runway thresholds are the runway fixes in the airport's procedure legs
(displaced thresholds included), else the pavement ends. The localizer or
VOR of each non-GPS approach is looked up too, for its frequency (ILS CDI
capture).
With MSFS 2024, the gateway also reads the simulator's world airport list
(`SimConnect_RequestAllFacilities`, about 85,000 airports, ident, region
and position) each time the simulator connects, and puts it on the bus.
Every navigator adds the airports its data lacks as partial airports, so
Spell'N'Find and the GTN keypad complete any airport the simulator has.
MSFS 2020 has no such call; X-Plane has no list. The demo aircraft's
gateway serves the list the simulator last gave (see the simulator database
cache below).
After the airport list, the gateway reads the simulator's world waypoint
list the same way (`SimConnect_RequestAllFacilities` with the waypoint
type: ident, region and position) and puts it on the bus (object
`fac/waypoints`, capability `nav.waypoint_list`). Every navigator adds each
waypoint as an intersection unless it already has a fix or navaid of that
ident within 1 NM. This is how enroute fixes newer than the X-Plane data
(GORPU, DAMID) reach the navigators. The
magnetic variation in the list is not used: its sign convention has not
been checked against the simulator.

Last, the gateway reads the simulator's VOR and NDB lists the same way and
puts them on the bus as one list (object `fac/navaids`, capability
`nav.navaid_list`): ident, region, type, position, elevation and frequency.
The simulator lists ILS localizers with its VORs; the gateway leaves them
out. See "Navaids" below for how the navigators use it.

An airport ident the waypoint data lacks (YBTH on the demo data, or an
airport missing from OurAirports), or a partial airport, is fetched the
same way when the pilot enters it (ENT on the GNS, Enter on the GTN keypad, a crossfilled plan),
never while the ident is being spelled. Name, position, elevation,
runways and radio frequencies come from the simulator (frequency types
map to the open data's codes: TWR, GND, CTAF, ATIS, APP, CTR ...). The airport is then added to the
in-memory database, so the map, nearest lists and other panels in the
instance find it. This is an fshub addition.

**Runway points.** A runway fix (`RW04`) in a navigator's procedure is always
at the landing threshold, whatever the data came from: the glidepath, the
missed approach point and the distance to the runway are all built on it. A
new data source must give the threshold. `gns/simnav`, the step every
simulator's records go through, moves a runway fix that lies at the centre of
its runway to the runway's end. MSFS 2024 gives all of them at the centre. The
navigators don't check or correct positions.

**Simulator database cache.** The gateway keeps the simulator's whole
navigation database on disk, in `<user cache dir>/fshub/simnav` (on
Windows, `%LocalAppData%\fshub\simnav`), so the navigators work the same
when MSFS is not running (`panels/sim/navcache`, `panels/sim/procs.go`).
It is made at run time and is never in the repository.

- While MSFS is connected, every airport or navaid a navigator asks for
  goes into the cache. A background crawl fetches the rest of the airport
  list, nearest the aircraft first, about ten airports a second at most,
  with each airport's approach navaids. The first crawl of 85,000 airports
  takes hours; it carries on where it stopped at the next connection. With
  MSFS 2020, which has no airport list, only the airports already asked for
  are kept and refreshed.
- The cache follows the simulator's database. The simulator states no
  AIRAC cycle, so the gateway marks the database with a hash of its airport
  and waypoint lists. A record is up to date when it was fetched from that
  database in the current AIRAC cycle. When the lists change, or a new
  cycle starts, every record is fetched again; an unchanged one is only
  marked, a changed one is replaced, and an airport no longer listed is
  removed.
- With X-Plane, or with no simulator and the demo aircraft on, the gateway
  answers `PROC_FETCH` and serves the airport, waypoint and navaid lists from the
  cache, with the same capabilities, so navigators on any host need no
  change. The cache is on the gateway only: X-Plane or the demo aircraft
  must run on the host that was the gateway when MSFS ran.
- Under X-Plane the navigators so fly the procedures MSFS last gave, which
  may be of another AIRAC cycle than X-Plane's own data. X-Plane's CIFP
  files are used for an airport the cache lacks or has no procedures for.
- Every panel that reads the navigation database takes the gateway's
  airport and waypoint lists (`navbus.Env.SyncSim`): the navigators, the
  GDU 1210 and GI 275 maps, the instructor panel and the flight
  instructor, also on a host with no navigator.
- The panels are served the same way whatever the simulator. The gateway
  answers from the cache when its record is up to date, and asks MSFS only
  for a record that is missing or old. When MSFS does not answer, the
  gateway gives the older cached record.
- The cache holds the full record of the navaids of approaches only. The
  others are in the navaid list, with no name or variation.

The file format is in the package comment of `panels/sim/navcache`.

**Navaids.** VORs, NDBs and stand-alone DMEs come from three sources, used in
this order (`navdb.DB.AddNavaids`):

1. the simulator's navaid list (MSFS 2024, or the gateway's cache of it).
   Its frequencies are the ones the radios in the simulator receive;
2. the `earth_nav.dat` of the X-Plane installed on the same host, found like
   its `earth_fix.dat` (row codes 2, 3 and 13). It is read at run time and
   stays in the memory of that host;
3. the OurAirports `navaids.csv`.

A station that several sources have is one waypoint: the same ident and kind
within 5 NM, or within 30 NM with the same frequency, because the sources
put a few stations far apart. It has the position and frequency of the
first source, and the name, region, variation or elevation that source
lacks from the next. A source that is switched off gives nothing, not even a
name. A DME that belongs to an NDB is left out, because it would show as a
VOR on top of it.

**Base data.** The waypoint base data (the OurAirports files: airports,
navaids, runways, frequencies) has its master copy on the gateway too
(`panels/navdata`, `app/panels.go`). The gateway serves its files, and
every other host copies them into `<config dir>/fshub/navdata`, checks the
gateway's index every 15 seconds, and loads them again when a file
changed. Each host loads its copy into memory and looks waypoints up
there, so maps and ident entry are as fast as before and keep working when
the gateway is away. A host started with `-data` keeps and serves its own
files; a gateway with none takes them from such a host. `earth_fix.dat`
and `earth_nav.dat` (licensed with X-Plane), terrain and airspace files are never copied; the
gateway sends only the airspace around the aircraft, held in memory (below).

Procedures are never cached on disk. A `-cifp` file, if given, is used for airports
the simulator has no procedures for; `-simprocs=false` turns this off.

### VFR waypoints

The visual reporting and tracking points of a country's charts (such as the
encoded VFR waypoints of the Australian ERSA) are mostly in neither
simulator. fshub reads them from a CSV file the user supplies:

- press Import on the VFR waypoints of Settings, Data, and choose the file.
  fshub checks it and keeps its own copy, so yours can be moved or deleted.
  Replace takes a newer file. On Linux the button needs zenity or kdialog;
- a host with no desktop, such as a Pi with its own screen, has no button.
  Put the file in fshub's config folder there as `vfr-waypoints.csv`, which is
  where Import keeps it (on Windows `%AppData%\fshub\vfr-waypoints.csv`). A
  new, changed or removed file is picked up in a few seconds, with no restart;
- the first line names the columns. `code`, `lat` and `lon` (decimal
  degrees, south and west negative) are needed, `name` is shown beside the
  code, and other columns are ignored. A line with no code or no valid
  position is left out;
- every panel that finds or draws fixes has them, as intersections. One
  takes the place of a fix of the same ident within 1 NM (X-Plane and MSFS
  list a few VFR waypoints), but not of a navaid;
- they are a kind of data of their own in Settings, Data, with a switch;
- the file is never sent to another host. Import it on each host that needs
  the waypoints, and never put it in the repository.

### Duplicate idents

Many waypoints of the world share an ident: `PSP` is Palm Springs and, among
the Australian VFR waypoints, Prospect Reservoir. Every navigator takes the
nearest, measured from the first of these it has:

1. the aircraft's position, or the last one since fshub started;
2. the last waypoint of the flight plan;
3. the home airport (Settings, Home), one for the whole cockpit. It is
   Bankstown (YSBK) until it is changed or cleared.

With none of them, a waypoint of the user's VFR file comes first
(`nav.Engine.LookupRef`, `navdb.DB.Find`).

### Procedures from X-Plane

X-Plane gives fshub no procedures over UDP, so the `fshub` app reads them
from the X-Plane installed on the same host: one file per airport in
`CIFP\<ICAO>.dat` (`Custom Data` first, then `Resources\default data`, found
through `x-plane_install_12.txt`), read on first use and kept in memory
only (`navdb.XPlaneCIFPFetcher`). The files are X-Plane's comma-separated
ARINC 424 records (SID, STAR, APPCH, RWY, PRDAT). They give runway
thresholds but no other fix positions, so fixes come from the waypoint
data (X-Plane's `earth_fix.dat` has the terminal fixes). PRDAT lines give
the approach's levels of service (LPV, LNAV/VNAV). These are used whenever
neither the simulator nor a `-cifp` file has procedures for an airport,
and only while the X-Plane fixes and the navaids are on (Settings, Data). Like `earth_fix.dat`, the files are licensed with X-Plane: never
commit or copy them. The tests use a hand-written file for the fictional
KXMP (`gns/navdb/testdata/xp/KXMP.dat`).

### Approach glidepath

On an approach with vertical guidance (LPV, L/VNAV, LNAV+V), once approach
mode is active, the engine works out the aircraft's height above the final
approach path: the coded vertical angle through the MAP at its altitude
(the threshold crossing height above the threshold, or 50 ft above the
airport when the data gives none). The full scale is angular, as a certified
SBAS receiver's: a quarter of the path angle either side of the path
(±0.75° on a 3° path, RTCA DO-229D as EASA's AMC 20-27 clarification quotes
it), from where the path meets the ground, never over 492 ft (150 m) and
never under 49 ft (15 m) on an LPV or 148 ft (45 m) on L/VNAV and LNAV+V
(the limits a Garmin pilot's guide gives, 190-03123-01 "Glidepath - GPS
Source"; gns/checks/2026-11-29-glidepath-scale.md). The
GTN, GNC and GNS send it in `NAV_SOLUTION` (`GPValid`, `GPDevFt`,
`GPFullScaleFt`, `GPAngleDeg`) for the GFC 600's GP mode.

### Procedures from the FAA CIFP

Procedures can also come from the FAA's Coded Instrument Flight Procedures (CIFP), a
public-domain ARINC 424 file covering US airports only. Download the current
cycle from the FAA's "Digital Products / CIFP" page, unzip it and pass the
`FAACIFP18` file with `-cifp`. Nothing is shipped with this code; the tests
use a hand-written excerpt for a fictional airport
(`gns/navdb/testdata/kxmp.cifp`).

Terrain is downloaded as you fly. With no `-terrain` option, the tiles around
the aircraft are fetched from a public source and kept in
`<user cache dir>/fshub/terrain/<source>` (on Windows,
`%LocalAppData%\fshub\terrain`). Tiles stay there until the cache is over its
size limit (1 GB by default). Then the tiles used longest ago are removed, so
places you fly often are not downloaded again. Tiles used in the last half
hour are never removed. Downloads are stored at 3" (the highest of each 3x3
block of the 1" source, so peaks are kept), gzipped, about 2 MB a tile. In
`fshub`, Terrain in Settings, Data turns downloads on or off, sets the size
limit, clears the saved tiles and shows the data credits. The settings are
the same on every computer, and each keeps its own tiles.

The one source today is the AWS Open Data Terrain Tiles (`skadi` layout,
worldwide, land and sea floor, no account). Its data comes from USGS, NOAA
and national agencies, and the credits their licences ask for are listed in
`gns/terrain/sources.go` and in the settings. More sources can be added
there: each gets its own ID, cache folder and credits.

To use your own tiles instead, point `-terrain <dir>` at a folder (searched
recursively) of `.hgt` or `.hgt.gz` tiles named after their south-west
corner, e.g. `S34E151.hgt`: 1201x1201 (3") or 3601x3601 (1") big-endian
int16 metres. Sources include NASA/USGS SRTM via EarthExplorer and the
void-filled sets at viewfinderpanoramas.org. Nothing is downloaded then, and
missing tiles (open sea in SRTM sets) show Ter N/A. Nothing is shipped; terrain
from the trainer install is never read.

Airspace comes from an OpenAir text file you supply with `-airspace <file>`
(many national gliding/paragliding sites publish them). Nothing is shipped.
Without `-airspace`, or with that file turned off in Settings, Data, the `fshub` app reads the airspace file of the X-Plane
installed on that host (`Resources\default data\airspaces\airspace.txt`,
worldwide, about 24,000 airspaces, read in under a second), found the same
way as `earth_fix.dat`. Like `earth_fix.dat`, it is licensed with X-Plane:
it is read at run time and the file is never copied to another host.

A host with neither gets airspace from the gateway: the airspaces within
300 NM of the aircraft, sent again as it moves on (`panels/sim/airspace.go`,
object `airspace/near`). That host holds them in memory only. A host with a
file of its own keeps using it. Neither simulator gives fshub airspace, so
when the gateway has no file either, the maps show none.
AGL and surface limits are taken above the terrain elevation under the
aircraft when `-terrain` tiles cover it (else as MSL), and flight levels as
altitude at standard pressure. Unreadable lines are skipped and logged.

### Australian data (what this repo is tested with)

Kept outside the repo (nothing here is committed), e.g. under `C:\Users\User\gns-data`:

- `ourairports\` — `airports.csv`, `navaids.csv`, `runways.csv`,
  `airport-frequencies.csv` from https://davidmegginson.github.io/ourairports-data/
  (public domain; worldwide, ~2,800 Australian airports incl. helipads).
- `ourairports\earth_fix.dat` — copied from your own X-Plane 12 install
  (`Resources\default data\earth_fix.dat`) for named waypoints (~11,000 YM/YB
  fixes). It is Navigraph/Jeppesen-sourced data licensed with X-Plane: use it
  locally, never commit or redistribute it. The `fshub` app needs no copy:
  with no `-data` folder (or one without `earth_fix.dat`) it reads the fixes
  of the X-Plane installed on that host at start-up (`Custom Data` first,
  then `Resources\default data`, found through X-Plane's
  `x-plane_install_12.txt`). X-Plane's cycle 2406 data lacks newer fixes
  such as GORPU and DAMID; with MSFS 2024 these come from the simulator's
  waypoint list (see "Procedures from MSFS").
- `srtm\` — 3" SRTM tiles from viewfinderpanoramas.org (`dem3/SG56`, `SH56`,
  `SI55`, `SI56`, `SJ55`, `SJ56` zips, unzipped: SE Queensland, NSW, ACT, Victoria).
- Airspace: X-Plane 12's own `airspaces\airspace.txt` covers Australia (the
  Sydney CTR and CTA steps, restricted areas). The `fshub` app reads it from
  the local install. No other free Australian OpenAir source was found
  (openAIP downloads need an account; Airservices Australia data is a paid
  subscription).
- Procedures: from MSFS with `-sim msfs` (see above); in the `fshub` app,
  from the local X-Plane's CIFP files (see above); none otherwise (the FAA
  CIFP is US only; Airservices publishes PDF charts).

```
fshub -panel gns530 -data C:\Users\User\gns-data\ourairports -terrain C:\Users\User\gns-data\srtm
```

## Checks

Behaviour checks against the trainer live in `gns/checks/`.
