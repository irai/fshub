# GDU 1210 panel (`garmin.gdu1210`)

A GDU 1210-style display unit: the G500/G600 TXi's 1280 x 800 display in
its split MFD/PFD/EIS layout. The PFD is on the left (40%), the MFD in the
middle and the engine indication strip (EIS) on the right. The knob
function bar runs along the bottom.

Sources (clean-room rules, see `gns/README.md`):

- G500/G600 TXi Pilot's Guide, 190-01717-10 Rev. T ("PG"), sections 3
  (PFD), 4 (AFCS), 5 (MFD) and 9 (EIS). It ships with the TXi trainer.
- The TXi trainer v3.85 ("TXi Trainer - GDU1"), observed on screen only.
  Nothing from its files is used, and no screenshot is committed.

The panel reads labels and sends `SIM_*` and `NAV_SOURCE_SELECT` commands
only, so it works with MSFS, X-Plane and the demo aircraft, on the gateway
or on any other fshub host.

## Inputs

| Input | Does |
|---|---|
| Key `CDI` | Next CDI source: each navigator's GPS, then VLOC (PG 3-56). |
| Key `PFD_FUNC` | Next PFD knob function: HDG, ALT, VS, CRS, BARO. |
| Key `PFD_PUSH` | With HDG selected: HDG SYNC, the bug to the current heading (PG 3-52). |
| Knob `PFD` | Turns the selected function. |
| Knobs `HDG`, `ALT`, `VS`, `CRS`, `BARO` | Select that function and turn it (for hardware with one knob each). |
| Touch | The CDI key; the HDG, CRS and VS controls, the selected altitude box and the baro box select the knob function. |

## Build phases

Each phase ends with something that flies. A phase is done when its tests
pass, it has been looked at running with the demo aircraft, and its check
record is written.

### Phase 1: flight instruments, engine strip, map (done)

- **PFD**: sky and ground; pitch scale every 2.5°, labelled every 5°; roll
  scale (10/20/30/45/60) turning with the sky, fixed roll pointer,
  slip/skid bar, standard rate turn marks from TAS; chevron aircraft
  symbol.
- **Airspeed tape**: 4.2 px/kt from 20 kt, speed range strip
  (low speed, flap, normal, caution, barber pole), rolling units digit,
  6 s trend vector, overspeed and underspeed colours, TAS (computed from
  IAS, altitude, baro and OAT) and GS.
- **Altimeter**: 0.525 px/ft tape, rolling 20 ft digits, selected
  altitude box and bug (cyan box within 1000 ft), 6 s trend vector, baro
  setting in inches or STD BARO.
- **VSI**: standard ±2000 fpm scale with pointer and selected VS bug.
- **HSI**: 360° heading-up card, heading box, cyan heading bug, magenta
  track diamond, turn rate indicator with 6 s trend, course pointer,
  deviation bar and TO/FROM for GPS (magenta) and VLOC (green), source
  name, GPS phase, OBS/SUSP, ident and distance. HDG, CRS and VS
  controls above it.
- **Other PFD fields**: AFCS mode strip, glideslope/glidepath indicator,
  SAT, relative wind (No Wind Data below 30 kt GS, Calm at 2.5 kt or
  less), UTC clock, Menu/CDI/Full keys.
- **EIS**: MAP and RPM dials, fuel flow tape, EGT, oil pressure and
  temperature, fuel pressure, fuel quantity, amps and volts. RPM, oil,
  fuel flow and EGT are live; the rest show dashes until phase 2.
- **MFD**: heading-up moving map with the coupled navigator's flight plan
  (active leg magenta) and a data bar (GS, DTK, TRK, waypoint, distance,
  ETE).
- **Failures**: red X over attitude/heading (AHRS), airspeed and altitude
  (ADC) when their labels are missing, stale or failed.
- Demo aircraft engine data, so the EIS moves without a simulator.

### Phase 2: engine and airframe data in real units

The ENGINES label carries oil, fuel flow and EGT as 0..1 gauge positions,
and nothing for MAP, CHT, fuel pressure, fuel quantity or electrics.

- Append real-unit fields to `EngineRec` (records only grow at the end):
  MAP, fuel flow GPH, EGT and CHT °F, oil psi and °F, fuel psi.
- A new label (or fields on an existing one) for fuel quantity per tank,
  bus volts and alternator amps, G load and OAT in tenths.
- MSFS simvars, X-Plane datarefs and the demo engine model for each.
- Aircraft profiles: V-speeds, VSI range and gauge ranges picked from the
  aircraft title (SIM_INFO), with the current default as the fallback.
- G-meter readout (PG section 3) and CHT bar.

### Phase 3: MFD pages and HSI map

- Map: range knob, track-up/north-up, terrain shading (`gns/terrain`),
  traffic (TRAFFIC label), airports and navaids from `navdb`, range to
  altitude arc (PG 3-36).
- HSI map mode with the lateral deviation indicator strip, as the trainer
  shows by default (PG 4-2).
- Active flight plan page with legs, DTK and distance (PG 5-39), and the
  GPS NAV status field under the PFD (PG 3-76).
- Ask a navigator for its plan when the display starts: today a plan is
  only shared after an edit (`navbus.Crossfill` treats the start-up plan as
  a baseline), so a display that starts after the navigator sees no plan
  until the next edit.
- Engine page with the full EIS (PG section 9).

### Phase 4: controls and the browser page

- A browser page with the bezel and the two concentric knobs, like
  `panels/garmin/gns530/web.go`.
- Touch menus: PFD Menu, Full/split toggle, bearing pointers, V-speeds,
  minimums keypad (PG 3-32, 3-41).
- Selected airspeed (IAS knob) and BARO STD: they need sim variables the
  bindings don't have yet (a selected airspeed readback, a settable baro).
- Push Sync for ALT and VS.

### Phase 5: approach and autopilot detail

- AFCS status box as on a GFC 500/600: armed and active modes, flashing on
  change, flight director command bars (PG 4-22).
- Bearing pointers 1 and 2 (PG 3-71), DME window, marker beacons.
- VNAV indications: target altitude field, required VS chevron, VDI from a
  navigator's VERT_SOLUTION (no navigator publishes it yet).
- Minimums bug and alerting, selected altitude alerting with flashing
  (PG 3-40, 3-44).
- V-speed bugs on the tape.

### Phase 6: reversion, failures and a second display

- Full-screen PFD and reversionary layouts (PG section 10).
- Per-instrument failure flags from the instructor's FAIL command.
- Two GDUs on the bus (PFD + MFD), synchronised selections (heading,
  altitude, baro) through the sim panel.
- Synthetic vision (SVT) terrain on the attitude display (PG 4-13).

## What differs from the trainer today

- The ground is brown, as without SVT; the trainer has SVT on.
- The trainer's PFD shows the HSI map with a separate deviation strip;
  phase 1 draws the standard HSI.
- Compass card labels are upright, not rotated with the card.
- The selected airspeed box shows dashes (no data, phase 4).
- The aircraft profile is fixed (phase 2).

## Tests

```powershell
go test ./panels/garmin/gdu1210/
$env:GDU_SCREENSHOTS="C:\some\dir"; go test ./panels/garmin/gdu1210/   # also save PNGs
```
