# Check record: first slice (2026-11-23)

**Sources:**

- GTN 625/635/650 Cockpit Reference Guide (190-01004-04 Rev N).
- GTN 625/635/650 Pilot's Guide (190-01004-03 Rev P).
- The GTN 6.72 Windows trainer, configured as a GTN 625 with a transponder
  and in demo mode, parked at YSBK.

**Method:** The trainer window was captured (PrintWindow), and its screen
keys were pressed by sending mouse messages to the window. Only the running
program's screen was observed. Its screenshots are not in the repo.

**Evidence:**

- `go test ./gtn/...`: all passing. Set `GTN_SCREENSHOTS` to also save
  screenshots of every step.
- A run of `go run ./cmd/gtn` in a browser: Direct-To YSCN typed on the
  screen keypad, the knob pushed for Enter and again for Activate. The Map
  page came up, the demo aircraft turned onto the course, and dragging
  panned the map.

## Matches the trainer / guides

| Behaviour | Source | Test |
|---|---|---|
| 600 x 266 screen | PG 1.3 | frame geometry |
| Layout: left keys (Menu/Find/Remove, MSG, Back/Cancel); right column with DIS and BRG fields, XPDR window and context keys (Up/Down, In/Out, Map, Activate); annunciator bar with flight phase, GPS and the knob hint | trainer | screenshots |
| Home tiles and their order: Map, Traffic, Terrain, Weather / Default NAV, Flight Plan, PROC, Nearest / Waypoint Info, Services, Utilities, System; Up/Down scroll by a row | trainer | `TestHomeAndPages` |
| HOME shows Home; holding HOME shows Default Navigation | PG 1.3.2.3 | `TestHomeAndPages` |
| Back returns to the previous page | PG 1.2.2 | `TestHomeAndPages` |
| Map corner fields default to DTK, TRK, GS and DIS. TRK UP orientation. In/Out keys. Range ring with compass labels | trainer | `TestMapZoomAndPan` |
| Map: touch and drag pans; Back leaves pan mode | CRG "Pan Mode" | `TestMapZoomAndPan` |
| Default Navigation: DIS, DTK, BRG / GS, TRK, ETE. A from → to → next strip, with the to waypoint and its arrow in magenta. CDI with two dots each side. OBS key. Map key | trainer | `TestDirectToByKeypad` (rendered) |
| Direct-To: Waypoint, FPL and NRST APT tabs. "Select Waypoint" until one is chosen. Course To, Hold and SAR boxes. City and region lines, BRG with arrow, DIS. Remove and Cancel keys. Activate key and the hint "Edit Wpt / Psh Activate" | trainer, CRG | `TestDirectToByKeypad` |
| Keypad: QWERTY layout, BKSP, best match beside the entry, ABC/123, Space, Enter. Find in the left column. Back changes to Cancel once something is typed. Hints "Wpt Ident" and "Wpt Ident / Psh Enter" | trainer | `TestDirectToByKeypad` |
| Activating a Direct-To shows the Map page | trainer | `TestDirectToByKeypad` |
| Direct-To YSCN from YSBK goes to TERM; distance about 16.5 NM (trainer 16.6 NM with its own database) | trainer | `TestDirectToByKeypad` |
| Flight plan: "Add Waypoint" row opens the keypad. The header shows the first and last waypoints | CRG "Creating a Flight Plan" | `TestFlightPlanAddWaypoints` |
| Nearest tiles: Airport, INT, VOR, VRP, NDB, User WPT, Airspace | trainer | `TestNearestAirports` |
| Nearest Airport rows: ident, name, DIS, BRG with a relative arrow. YSHW 4.6 NM at 190°, as on the trainer. The airport you are at reads 360° | trainer | `TestNearestAirports` |

## Differs from the trainer (choices in this slice)

- **Flight plan columns:** we show DTK and DIS. The trainer shows ALT and
  DIS/ETA. Altitude constraints are not modelled yet.
- **Nearest Airport right column:** we show the longest runway's surface and
  length. The trainer shows the best approach type over runway length.
  Approach types need procedure data, which is not wired in yet.
- **Map:** the background is black. There is no basemap, terrain or SafeTaxi.
  Waypoint ranges are plausible defaults, not read from the trainer's Map
  Setup.
- **Knobs:** the trainer's knob could not be turned by sending messages to
  its window. The knob behaviour comes from the guide and from the knob hints
  the trainer shows. On the Map the small knob changes range: this is assumed
  and not confirmed.
- **Demo mode:** the trainer shows Demo in the empty top-left slot of the
  Home page and DEMO in the annunciator bar. We leave both empty.
- **XPDR:** the window shows the simulator's transponder code and mode. It
  cannot be edited yet.

## Not implemented

Traffic, Terrain, Weather, PROC, Services and Utilities (each tile opens a
"not available" page). Also not implemented: power-up and database pages,
data field selection for the right column, the flight plan catalog, airways,
VNAV, map Setup, graphical flight plan editing, pinch zoom, user waypoint
creation, and the Find search.
