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
| `pfd.go`, `hsi.go`, `phase5.go`, `svt.go` | The PFD: attitude, SVT with runways and the flight path marker, tapes, VSI, HSI and HSI map, FD, bearing pointers, minimums, alerting, VNAV. |
| `alerts.go`, `annunc.go` | Traffic advisories, terrain alerting (FLTA), the TRAFFIC and TERRAIN annunciations and the aural alerts. |
| `home.go` | The MFD's Home page, Back and Home keys, the map menu, the full layout's MFD key. |
| `mfd.go`, `mapview.go`, `overlays.go`, `pages.go` | MFD pages, the map renderer shared with the HSI map, airspace and runway overlays, CHRT, SXM and lean assist. |
| `eis.go`, `profiles.go` | The engine strip and the aircraft profiles. |
| `input.go`, `menu.go`, `ctlmenu.go` | Knobs, keys, touches, the PFD menu, and the control menus with their keypad. |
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
| Knob `MFD_OUTER` | MFD page: MAP, TRFC, TERR, FPL, CHRT, SXM, ENG (from Home: the first or last). In the full layout it picks the PFD knob function, as the left knob does. |
| Knob `RANGE` | Map or traffic range; in the full layout it turns the PFD knob function. |
| Keys `HOME`, `BACK` | The MFD's Home page; the page shown before. |
| Key `MFD_PUSH` | Heading up / north up. |
| Knobs `HDG` `ALT` `VS` `IAS` `CRS` `BARO` `MINS`, `HSI_RANGE` | Select and turn one function (one knob per function on hardware). |
| Keys `CDI`, `MENU`, `FULL`, `HSI_MAP`, `MAP_ORIENT`, `BARO_STD`, `MFD` | As their names say. |
| Touch | The CDI, Menu and Full keys; the HDG, CRS and VS controls, selected airspeed and altitude boxes and baro box take the knob and open their menu at the foot of the PFD (SYNC or STD BARO on the left, the value in the middle; the value opens a keypad, Enter sets it; Close shuts the menu; the knob goes back to heading 10 s after the last input, PG 3-12 to 3-14); the lower half of the altitude tape opens the minimums keypad (PG 3-41); the bottom bar picks the knob function and the MFD page; the PFD menu's keys; Lean Assist on the ENG page. On the MFD: the Home page's keys open pages; Back, Home and the map's Menu at the foot of each page; the map menu's orientation and overlay keys. In the full layout the MFD key, where the Full key was, brings back the split layout. |
| Sound | The page starts silent (browsers only play sound after a tap). Tap "Sound off" under the bezel to hear the aural alerts. |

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

### After the six phases

7. **Alerts.** Traffic advisories by time to closest approach, a
   TRAFFIC annunciation; forward-looking terrain alerting with TERRAIN
   caution and warning; aural alerts on the browser page (altitude alert
   tone, "Minimums, minimums", "Traffic", "Caution/Warning, Terrain,
   Terrain").
8. **Angle of attack.** AIRFRAME grew the angle of attack and the wing's
   stall and zero-lift angles. The low-speed band follows the stall speed
   at the present load factor, the readout turns red inside it, and a
   green approach speed cue marks 1.3 times the stall speed.
9. **Map and SVT detail.** Airspace from the user's OpenAir file and
   runways on the map; runways and a flight path marker on SVT.
10. **VNAV.** GTN-family navigators publish VERT_SOLUTION; the PFD shows
    the deviation, the required vertical speed and the target altitude.
11. **More pages.** CHRT (an airport page), SXM (no receiver), lean
    assist on ENG, flashing exceedances.

## What differs from the real unit

- **Fonts and artwork** are our own (Go Bold, anti-aliased at every
  scale, and simple shapes), as the clean-room rules require. The colours,
  translucency and rounding of the fields and keys were matched to the
  trainer's screen by eye and by sampling pixels.
- **SVT** is basic: shaded terrain from the terrain tiles, runways and the
  flight path marker; no obstacles or pathway boxes. It needs terrain
  tiles (the app downloads them around the aircraft); without them the
  ground is the plain brown of a non-SVT unit.
- **Runways** are drawn through the airport's reference point along the
  heading their name gives: the database has no runway ends. Close for a
  single runway, approximate for parallel and crossing ones.
- **The full PFD** is the split PFD centred with a wider attitude display;
  the real unit lays its full-screen PFD out again with larger tapes.
- **Traffic advisories** are worked out by the display (a TCAS I-style
  rule: inside 0.55 NM and 800 ft, or about 30 s to closest approach); the
  real unit takes them from its traffic system. No TCAS II resolution
  advisories: the simulators have no TCAS II and a made-up RA could
  mislead.
- **Terrain alerting** projects the path for 60 s against the terrain
  tiles. It is inhibited within 3 NM of an airport, where the real unit
  reduces its clearances by flight phase instead, and has no excessive
  descent rate or premature descent modes (TAWS-B).
- **Aural alerts** use the browser's speech, not the unit's voice.
- **CHRT** shows an airport page (a runway sketch, lengths and
  frequencies), not charts: the chart databases may not be used.
- **SXM** has no receiver: no datalink weather or audio.
- **AOA in X-Plane** uses the stall warning angle as the stall angle and
  assumes -2° zero lift: not checked against X-Plane.
- **VNAV** comes from the GTN-family navigators; the GNS 530's VNAV has
  no path to deviate from, so it publishes none. The VDI full scale is
  ±500 ft.
- **Home page**: Waypoint Info, Music and System are greyed: not built.
  Weather opens the SXM page. The keys' symbols are our own. The map
  menu has orientation and the overlays fshub has data for; Map View,
  Map Detail and Map Setup are not built.
- **Control menus** have SYNC, STD BARO, MINS SYNC (the altitude bug to
  the minimums; grey with no minimums set) and the value. On GPS the
  Course menu shows the automatic course and a VOR1 PRESET key, and the
  knob turns the preset (PG 3-62). The preset is NAV 1's OBS, so it is the
  course the HSI shows on switching to VLOC. The trainer showed no PRESET
  key on GPS; fshub follows the guide. Not built: the autopilot keys some
  installations add (ALT CAP, VS AUTO/ENG, AP HDG REF), the baro PRESET
  and the IAS/Mach switch.
- **Not built:** weather, the Fast/Slow indicator (PC-12 only, PG 3-34),
  the BARO preset, metric units, and the HPM/DG heading modes.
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
