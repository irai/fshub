# GDU 1210 panel (`garmin.gdu1210`)

A GDU 1210-style display unit: the G500/G600 TXi's 1280 x 800 display in
its split MFD/PFD/EIS layout. The PFD is on the left (40%), the MFD in the
middle and the engine indication strip (EIS) on the right. The knob
function bar runs along the bottom. The Full key switches to the PFD/EIS
layout.

Sources (clean-room rules, see `gns/README.md`):

- G500/G600 TXi Pilot's Guide, 190-01717-10 Rev. T ("PG"), sections 1
  (pilot interface), 3 (PFD), 4 (HSI map, SVT, AFCS), 5 (MFD), 7
  (traffic), 8 (terrain), 9 (EIS) and 10 (failures). It ships with the
  TXi trainer.
- The TXi trainer v3.85 ("TXi Trainer - GDU1"), observed on screen only.
  Nothing from its files is used, and no screenshot is committed.

The panel reads labels and sends `SIM_*` and `NAV_SOURCE_SELECT` commands
only, so it works with MSFS, X-Plane and the demo aircraft, on the gateway
or on any other fshub host. Position, air data and attitude come from the
sensor panels the cockpit profile binds (`panels/sensor`: GPS#1, ADC#1 and
AHRS#1 by default), so failing AHRS#1 fails only the attitude. Two or more
GDUs stay in step through the simulator. Another host's screen can mirror
the display and drive it.

## Files

| File | What |
|---|---|
| `gdu1210.go` | Registration, bus plumbing, settings, layout. |
| `state.go` | One snapshot of the bus per frame; TAS, trends, engine units, bearing pointers. |
| `pfd.go`, `hsi.go`, `phase5.go`, `svt.go` | The PFD: attitude and SVT, tapes, VSI, HSI and HSI map, FD, bearing pointers, minimums, alerting. |
| `mfd.go`, `mapview.go` | MFD pages and the map renderer shared with the HSI map. |
| `eis.go`, `profiles.go` | The engine strip and the aircraft profiles. |
| `input.go`, `menu.go` | Knobs, keys, touches and the PFD menu. |
| `web.go`, `index.html` | The browser page with the bezel and knobs. |

## Inputs

The unit has two dual concentric knobs (PG section 1). On the browser
page they sit at the bottom corners of the bezel; hardware sends the same
names as bus KEY and KNOB commands.

| Input | Does |
|---|---|
| Knob `PFD_OUTER` | Picks the PFD knob function: HDG, ALT, VS, IAS, CRS, BARO. |
| Knob `PFD` | Turns the selected function. |
| Key `PFD_PUSH` | Syncs it: heading, altitude, VS and airspeed to the present value, course to the VOR, STD BARO on and off (PG 3-39, 3-40, 3-49, 3-52). |
| Knob `MFD_OUTER` | MFD page: MAP, TRFC, TERR, FPL, ENG. |
| Knob `RANGE` | Map or traffic range. |
| Key `MFD_PUSH` | Heading up / north up. |
| Knobs `HDG` `ALT` `VS` `IAS` `CRS` `BARO` `MINS`, `HSI_RANGE` | Select and turn one function (one knob per function on hardware). |
| Keys `CDI`, `MENU`, `FULL`, `HSI_MAP`, `MAP_ORIENT`, `BARO_STD`, `MFD` | As their names say. |
| Touch | The CDI, Menu and Full keys; the HDG, CRS and VS controls, selected airspeed and altitude boxes and baro box pick the knob function; the lower half of the altitude tape sets minimums (PG 3-41); the bottom bar picks the knob function and the MFD page; the PFD menu's keys. |

## Build phases

All six phases are built. Each was tested, looked at running with the
demo aircraft, and recorded in `checks/`.

1. **Flight instruments, EIS strip, map.** Attitude with pitch and roll
   scales, slip/skid and standard rate marks; airspeed tape with speed
   bands, rolling digits, trend, TAS and GS; altimeter with rolling 20 ft
   digits, selected altitude, trend and baro; VSI; 360° HSI with heading
   bug, track, turn rate trend and course needle; SAT, wind, clock;
   AFCS mode strip; glideslope; red X on failed data.
2. **Engine and airframe data in real units.** ENGINES items grew a
   Units flag with MAP, fuel flow, EGT, CHT, oil and fuel pressure in real
   units. A new AIRFRAME label (0x0470) carries fuel per tank, volts,
   amps and load factor, from MSFS, X-Plane and the demo. Aircraft
   profiles by title (C172, SR22, PA-28, DA40, G36, else a trainer-like
   high-performance single) set the speed bands, V-speeds and gauge
   ranges. G-meter.
3. **MFD pages and map layers.** MAP (range, heading/north up,
   topographic terrain, airports and navaids, flight plan, traffic, range
   to altitude arc), TRFC, TERR (terrain relative to the aircraft), FPL
   (legs with DTK, distance and running total) and ENG (every reading,
   fuel total, endurance, range). The HSI map with the lateral deviation strip, on by default as
   on the trainer.
4. **Controls.** The two knobs and their pushes, the PFD menu, the browser
   page, selected airspeed and baro setting through the bindings (AP_STATE
   grew the selected airspeed), values shown at once while the simulator
   catches up.
5. **Approach and autopilot detail.** Flight director command bars
   (AP_STATE grew the FD state and bars), bearing pointers 1 and 2 with
   their windows, minimums bug and annunciation, selected altitude
   alerting (approaching, within 200 ft, deviating), V-speed bugs, FD and
   FLC targets in the mode strip.
6. **Layouts, failures, more displays, SVT.** The PFD/EIS layout, a red
   X over the engine strip when engine data fails, failures set from the
   instructor station, two GDUs on different hosts staying in step, and a
   basic synthetic vision terrain on the attitude display.

## What differs from the real unit

- **Fonts and artwork** are our own (Go fonts, simple shapes), as the
  clean-room rules require.
- **SVT** is basic: shaded terrain from the terrain tiles, no obstacles,
  runways, flight path marker or pathway boxes. It needs terrain tiles
  (the app downloads them around the aircraft); without them the ground
  is the plain brown of a non-SVT unit.
- **The full PFD** is the split PFD centred with a wider attitude display;
  the real unit lays its full-screen PFD out again with larger tapes.
- **Traffic alerting** is a simple distance and height rule; the real
  unit takes advisories from its traffic system.
- **Flight plan on the map** comes from the navigators' shared plan,
  which a navigator only shares after an edit (`navbus.Crossfill` treats
  its start-up plan as a baseline). A display that starts after the
  navigator sees the plan after the next edit; the HSI and data bar work
  from the start.
- **Not built:** CHRT and SXM pages, charts, weather, aural alerts, the Fast/Slow and AOA indications,
  TCAS II RAs, VNAV target fields (no navigator publishes VERT_SOLUTION
  yet), the BARO preset and metric units, and the HPM/DG heading modes.
- **Baro** steps 1 hPa per detent: the simulators report the setting in
  whole hectopascals.
- **Altitude and VS sync** set the selection directly
  (`AP_ALT_VAR_SET_ENGLISH` and `AP_VS_VAR_SET_ENGLISH` in MSFS, the
  autopilot dial datarefs in X-Plane); turning the knob steps it.
- **MSFS flight director** pitch and bank use the PLANE PITCH/BANK
  DEGREES sign convention (checked on the MSFS 2024 Dakota: both read
  about the aircraft's own attitude in level flight), so they are negated
  like the attitude.
- **MSFS bus volts and amps**: aircraft with modular electrics (the MSFS
  2024 Dakota) leave the main bus voltage and battery load at 0. The
  display then shows the battery voltage and the battery supplying
  whatever load the alternator does not.

## Tests

```powershell
go test ./panels/garmin/gdu1210/
$env:GDU_SCREENSHOTS="C:\some\dir"; go test ./panels/garmin/gdu1210/   # also save PNGs
```
