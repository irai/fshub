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
| `pfd.go`, `hsi.go`, `pfdrefs.go`, `svt.go` | The PFD: attitude, SVT with runways and the flight path marker, tapes, VSI, HSI and HSI map, FD, bearing pointers, minimums, alerting, VNAV. |
| `alerts.go`, `annunc.go` | Traffic advisories, terrain alerting (FLTA), the TRAFFIC and TERRAIN annunciations and the aural alerts. |
| `home.go` | The MFD's Home page, Back and Home keys, the map menu, the full layout's MFD key. |
| `mfd.go`, `mapview.go`, `overlays.go`, `pages.go` | MFD pages, the map renderer shared with the HSI map, airspace and runway overlays, CHRT, SXM and lean assist. |
| `eis.go`, `profiles.go` | The engine strip and the aircraft profiles. |
| `input.go`, `ctlmenu.go` | Knobs, keys, touches, and the control menus with their keypad. |
| `menus.go`, `pfdmenu.go`, `mfdmenu.go` | The menu system (keys with on/off bars and values, frames, pick lists, pages), the PFD menu tree and the MFD page menus with Map Setup. |
| `engmenu.go` | The Engine Menu's pages: the fuel computer, engine hours, zero fuel weight, engine advisories, lean assist alerts, the MFD keypad and the fuel range rings. |
| `face.go` | The bezel and knobs for a window, a Pi or the browser page (`panels/face`). |

The attitude display, the colours and type, the drawing helpers, TAS, the
airspeed profiles, the sensor-bound bus reading and the NAV receiver view
are shared with the GI 275 in `panels/garmin/efis`; the engine side of
the profiles stays here (`profiles.go`).

## Inputs

The unit has two dual concentric knobs (PG section 1). On its face they
sit at the bottom corners of the bezel; hardware sends the same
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
| Drag | A sideways swipe turns a PFD menu page (PFD Setup 1 of 2); an up or down swipe scrolls an MFD list. Touching the page dots turns the page too. |
| Touch | The CDI, Menu and Full keys; the HDG, CRS and VS controls, selected airspeed and altitude boxes and baro box take the knob and open their menu at the foot of the PFD (SYNC or STD BARO on the left, the value in the middle; the value opens a keypad, Enter sets it; Close shuts the menu; the knob goes back to heading 10 s after the last input, PG 3-12 to 3-14); the lower half of the altitude tape opens the minimums keypad (PG 3-41); the bottom bar picks the knob function and the MFD page; the PFD menu's keys; Lean Assist on the ENG page. On the MFD: the Home page's keys open pages; Back, Home and the map's Menu at the foot of each page; the map menu's orientation and overlay keys. In the full layout the MFD key, where the Full key was, brings back the split layout. |
| Sound | The aural alerts (`Sounds`) play in the panel's window, on by default; "Sound" in the window's menu turns them off. The browser page plays them too, but starts silent, because browsers only play sound after a tap: tap "Sound off" in its lower left corner. The Pi's own screen plays none yet. |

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
   runways on the map; runways and a flight path marker on SVT. Terrain
   is drawn by the shared renderer (`gns/terrain/relief`): smooth and
   hill shaded on the maps, and SVT with hills that hide the ground
   behind them and stand above the horizon
   (`checks/2026-12-15-terrain-rendering.md`).
10. **VNAV.** GTN-family navigators publish VERT_SOLUTION; the PFD shows
    the deviation, the required vertical speed and the target altitude.
11. **More pages.** CHRT (an airport page), SXM (no receiver), lean
    assist on ENG, flashing exceedances.
12. **Menus as on the trainer.** The PFD menu (Airspeeds, Minimums, HSI
    Setup, TAWS-B SVT, PFD Setup) and every inner menu, and the MFD page
    menus (Map Menu with Map View, Map Detail and Map Setup's five tabs;
    Terrain Menu; Engine Menu), laid out from the trainer's screen. The
    choices change the display: V-speed bugs one by one, minimums source,
    bearing pointers, HSI map TOPO/terrain/traffic, TAWS inhibit, clock
    format and offset, SAT/TAT/ISA/DALT in °C or °F, wind, AGL and
    G-meter fields, BARO alerting at the transition altitude (PG 3-46),
    menu timeout, map orientation (north, track, heading up, North Up
    Above), track vector, range-to-altitude arc, and which airports,
    VORs, NDBs, intersections and traffic the map shows.
13. **Engine Menu pages.** A fuel computer (PG 9-83): the pilot's
    estimate of the fuel on board (or Sync From Gauges) less what the fuel
    flow burns, with range, endurance, fuel and endurance at the flight
    plan's destination, efficiency and weights; its Setup. Hobbs, flight
    and tach hours. Zero fuel weight. Engine advisories with their limits,
    raised by an Advisory key at the MFD's foot. Lean assist alerts (rich
    or lean of peak). Fuel range rings on the map (yellow at the
    endurance range, dashed green at the reserve).

## What differs from the real unit

- **Fonts and artwork** are our own (Go Bold, anti-aliased at every
  scale, and simple shapes), as the clean-room rules require. The colours,
  translucency and rounding of the fields and keys were matched to the
  trainer's screen by eye and by sampling pixels.
- **SVT** is basic: shaded terrain from the terrain tiles, runways and the
  flight path marker; no obstacles or pathway boxes. It needs terrain
  tiles (the app downloads them around the aircraft); without them the
  ground is the plain brown of a non-SVT unit.
- **Runways** on SVT and the map lie between their thresholds, from the
  airport records of the gateway (`efis/strips.go`), and on SVT on level
  ground (`efis/level.go`). At an airport with no record they are drawn
  through the airport's reference point along the heading their name gives:
  close for a single runway, approximate for parallel and crossing ones. The
  airport page's sketch still draws them all through its middle.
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
  Weather opens the SXM page. The keys' symbols are our own.
- **Menus**: keys for things fshub has no data or drawing for are grey
  but keep their setting: Airways, Charts, Radar and NEXRAD overlays,
  NEXRAD/Stormscope/Obstacles on the HSI map, Test TAWS, most Land and
  Weather items of Map Setup, its Settings keys, and on the Engine
  Temperature Menu Reset Normalize, Display Detail, Lean Source and FF
  Peak (fshub has one EGT and CHT and no normalized view). Calibrate
  FFLOW, the Full and Tab preset keys, zero fuel weight presets and the
  EGT DIFF advisory are not built.
- **Engine data** starts at zero on each start: fshub keeps no fuel
  computer, hours or advisory acknowledgements on disk. Tach hours count
  real time at the top of the RPM green arc. The advisory list's layout
  is our own (the trainer had none active to show), and the Reset Lean
  question's wording follows PG 9-40. Map views 1 to 3 share one set of settings; Customize is grey.
  Map Detail and Wx Datalink are kept but change nothing. The menus have
  no icons. TEMP COMP minimums work as BARO. The G-meter Gauge style is
  kept but the digital readout is drawn (the split layout's style).
- **Bearing pointers** offer GPS1, GPS2 (with a second navigator) and
  NAV1 on both pointers: fshub reads one NAV receiver. The trainer's
  configuration showed GPS1 on pointer 1 and GPS2, NAV2 on pointer 2.
- **Pick lists** are the trainer's, choice for choice: each Map Setup
  range list has its own span (NDBs 1 to 50 NM, Heliports 500 FT to
  800 NM...), and Up and Down move a list three rows. TEMP Units and the
  G-meter Style are toggles, as on the trainer.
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
