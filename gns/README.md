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
  (OurAirports, user-supplied X-Plane `earth_fix.dat` / `earth_nav.dat`).

Never used:

- Disassembly, decompilation or reading of the trainer's `.exe`/`.dll` files,
  `sys_nand0` or any of its data files (`terrain.*`, `basemap.bin`, `worldwide.bin`).
- Garmin/Jeppesen databases, logos, fonts or artwork. Nothing from the trainer
  install is shipped with or loaded by this code.

## Layout

| Package        | Role |
|----------------|------|
| `gns/geo`      | Great-circle maths: distance, bearing, cross/along track, projection. |
| `gns/airspace` | OpenAir airspace parser (classes, floor/ceiling, polygons, DA/DB arcs, circles) with inside / near / projected-entry queries. |
| `gns/navdb`    | Waypoint database (airports, VOR, NDB, intersections, user wpts) with ident lookup, Spell'N'Find, nearest search; loaders for OurAirports CSV and X-Plane fix files. |
| `gns/nav`      | Navigation engine: Direct-To, flight plans, leg sequencing, OBS/SUSP, CDI scaling (ENR/TERM), computed data (DTK, BRG, DIS, ETE, ETA, XTK, TKE...). |
| `gns/gfx`      | Minimal raster canvas (lines, circles, bitmap text) used to draw the screen. |
| `gns/unit`     | The device: keys and knobs, page groups (NAV/WPT/AUX/NRST), FPL and Direct-To pages, COM/VLOC tuning, cursor data entry, messages, and `Draw()` for the 320x234 530W screen. |
| `cmd/gns`      | Runs a unit in a browser (bezel buttons + live screen), fed by a demo flight, MSFS or X-Plane. |

## Run it

```
go run ./cmd/gns                          # demo flight near Sydney, built-in demo data
go run ./cmd/gns -data D:\navdata         # OurAirports CSVs (+ optional earth_fix.dat)
go run ./cmd/gns -sim msfs -data D:\navdata
go run ./cmd/gns -airspace D:\navdata\airspace.txt   # OpenAir airspace file
```

Open http://localhost:8530. Keyboard: arrows turn the right knobs, Enter = ENT,
Esc = CLR, d = Direct-To, f = FPL, m = MENU, c = cursor.

## Scope (first slice)

Implemented:
- Power-up: database page and instrument panel self-test (ENT, ENT), then Map.
- NAV: Default NAV (5 configurable fields, boxed CDI), Map (north/track up,
  CLR declutter, fly-by turn arcs), NAVCOM.
- WPT: airport info/runways/frequencies, intersection, NDB, VOR.
- NRST: airports (two-line rows, Setup 2 criteria), intersections, NDBs, VORs,
  airspace (up to nine, status and time to entry; ENT for class, agency,
  frequency to COM standby, floor/ceiling).
- Airspace (OpenAir file): boundaries on the Map and Default NAV maps (CLR
  declutter -1 hides MOA/other, -2 hides all), alert messages "Airspace ahead
  -- less than 10 minutes", "Airspace near and ahead", "Near airspace less than
  2nm", "Inside Airspace" (3-D, constant-altitude projection).
- AUX: Flight Planning (fuel, trip, density alt / TAS / winds), Utility
  (departure time, flight timer, odometer, max speed), Setup 1 (CDI scale,
  arrival alarm, airspace alarms per type and altitude buffer, UTC/local
  time), Setup 2 (map orientation, nearest criteria).
- FPL: active plan (WAYPOINT INFORMATION pop-up entry, activate leg, invert,
  store, delete) and a 19-plan catalog saved to disk (create, edit,
  activate, invert & activate, copy, delete).
- Direct-To, OBS/SUSP (OBS course from the sim's HSI), CDI scaling ENR/TERM,
  fly-by turn anticipation (15° bank), waypoint/turn/arrival alerts.
- VNAV page (target altitude, offset, profile, VSR, messages) and VSR/FLOW fields.
- COM/VLOC tuning and flip-flop (121.5 on hold), auto-tune from lists.

Not yet: approaches/departures/arrivals (PROC — needs procedure data),
terrain and obstacles, nearest center/FSS (not in OpenAir data), map
"Review Airspace?" panning, per-class map ranges (Map Setup), base map,
ESA/MSA, the 430W screen layout, and the trainer's panel styling and fonts.
Value entry on AUX/VNAV uses knob increments rather than digit-by-digit entry.

## Data

Point `cmd/gns -data <dir>` at a folder containing OurAirports
`airports.csv`, `navaids.csv`, `airport-frequencies.csv`, `runways.csv`
(download from https://ourairports.com/data/) and optionally an X-Plane
`earth_fix.dat` for intersections.

Airspace comes from an OpenAir text file you supply with `-airspace <file>`
(many national gliding/paragliding sites publish them). Nothing is shipped.
AGL limits are compared as MSL (no terrain model) and flight levels as
altitude at standard pressure. Unreadable lines are skipped and logged.

## Checks

Behaviour checks against the trainer live in `gns/checks/`.
