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
```

Open http://localhost:8530. Keyboard: arrows turn the right knobs, Enter = ENT,
Esc = CLR, d = Direct-To, f = FPL, m = MENU, c = cursor.

## Scope (first slice)

Implemented: Default NAV page, Map page (waypoints + flight plan), NRST
airport, WPT airport info, Direct-To (ident entry, ENT/ENT), active flight
plan entry/edit/delete, OBS/SUSP, CDI scaling ENR/TERM, COM/VLOC standby
tuning and flip-flop (121.5 on hold), CLR-hold to Default NAV.

Not yet: approaches/procedures (PROC), VNAV, terrain, airspace, base map,
flight plan catalog, AUX utilities, MSG queue beyond simple alerts, and the
430W screen layout (only the 530W 320x234 layout exists).

## Data

Point `cmd/gns -data <dir>` at a folder containing OurAirports
`airports.csv`, `navaids.csv`, `airport-frequencies.csv`, `runways.csv`
(download from https://ourairports.com/data/) and optionally an X-Plane
`earth_fix.dat` for intersections.

## Checks

Behaviour checks against the trainer live in `gns/checks/`.
