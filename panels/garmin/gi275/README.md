# GI 275 panel (`garmin.gi275`)

A GI 275-style electronic flight instrument: a round 3.125" touch screen
with one dual concentric knob in the lower left corner. In its default
configuration, the standby ADI / MFD, the Large knob turns through its
pages: ADI, CDI, HSI, HSI Map, Traffic, Terrain, Map, MFD Data, Main EIS,
CHT/EGT and Fuel. Each page has touch buttons that pick what the Small
knob sets, and its own options in the menu. Other configurations make it
the primary ADI or an HSI, so an aircraft with two of them (a primary ADI
and a standby beside it) has two panels, `GI#1` and `GI#2`, each with its
`unit` option.

Sources (clean-room rules, see `gns/README.md`):

- GI 275 Pilot's Guide, 190-02246-01 Rev. T ("GI 275 PG"): section 1
  (configurations, pages, controls, menus, keypad, reversionary
  operation), 2 (flight instruments: ADI, CDI, HSI, HSI Map), 3 (Map, MFD
  Data), 4 (terrain and traffic) and 8 (EIS). Its figures were not used.
- The ADI was first built from the GI 275D guide (190-03060-00 Rev. C,
  software 3.40). Its page numbers are the "PG x-y" references in
  `draw.go`, `menu.go` and `touch.go`; the GI 275 guide describes the same
  ADI.
- No trainer was observed: Garmin has no PC trainer for the GI 275.

The panel reads labels, sends `SIM_SET` for the altimeter setting and NAV
1's course, and sets the heading bug, the selected altitude and the
airspeed bug as a unit of the AP 1 controls (`panels/avsys`), so it works
with MSFS, X-Plane and the demo aircraft, on the gateway or on any other
fshub host. With two GI 275s (or a GI 275 and a GDU 1210) the bugs stay
the same on both. Attitude, air data and GPS come from the sensors the
cockpit profile binds (`panels/sensor`). The CDI source is the one the
sim panel keeps (`CDI_SOURCE`), the same on every display; the CDI button
changes it.

## Shared code

Most of the drawing and reading is shared with the GDU 1210 through
`panels/garmin/efis`: the attitude display, the HSI (card, turn rate band,
heading bug, track, course pointer and deviation, bearing pointers), the
map (projection, flight plan, navaids, airspace, runways, terrain,
traffic), the traffic and terrain alerting, the CDI source and bearing
reading, the flight plans the navigators share, the engine gauges and the
engine profiles, the rolling digits, the colours and type, TAS and the
aircraft profiles. The GDU 1210 draws through the same code, pixel for
pixel as before.

## Files

| File | What |
|---|---|
| `gi275.go` | Registration, installation options, settings, bus plumbing, the AP controls. |
| `state.go` | One snapshot of the bus per frame; messages, unusual attitude, GSL, heading or track, fuel used. |
| `pages.go` | Configurations, the page ring, the page bar, reversion, the Small knob's functions, the touch buttons, the alert banner. |
| `draw.go` | The ADI page: attitude, tapes and bugs, VSI, CDI and VDI, misc field, message indicator, heading card; the render dispatch and round mask. |
| `views.go` | The other pages. |
| `menu.go`, `options.go` | The knob, the push, touches, drags, the menu tree and each page's options. |
| `touch.go` | The ADI's fields and the BARO keypad. |
| `face.go`, `web.go`, `index.html` | The bezel for a window or a Pi, and the browser page. |

## Configurations

The `unit` option picks one (GI 275 PG 1.4, Normal Operation):

| `unit=` | Pages |
|---|---|
| `standby` (or `secondary`, the default) | Every page: the standby ADI / MFD. |
| `primary-adi` (or `primary`) | The ADI only. |
| `primary-hsi` | HSI and HSI Map. |
| `standby-hsi` | HSI, HSI Map and the ADI. |

`pages=` keeps only the listed pages of the configuration, in the listed
order (for example `pages=ADI,HSI,Map,Main EIS`).

**Reversion** (GI 275 PG 1.4, Reversionary Operation): a standby unit
that has seen a primary ADI on the bus (`adi.primary` role) and then
loses it shows the ADI page only, until the primary is back. A rapid
counter-clockwise turn of the Large knob (three detents at once) goes to
the ADI page on any unit that has it.

## Inputs

| Input | Does |
|---|---|
| Knob `LARGE` | The page: clockwise right, counter-clockwise left, wrapping round. The page bar shows the page's name and a dot for each page for 3 s. A rapid counter-clockwise turn: the ADI page. In the menu: the selection. |
| Knob `SMALL` | What the last touched button picked, for 10 s after the last turn; else the page's own: BARO on the ADI (1 hPa a detent), the heading bug on the HSI, the course on the CDI, the range on the maps (clockwise zooms in). In the menu: the selected value, else the selection. |
| Key `PUSH` | Sync the Small knob's function: STD BARO and back, the heading bug to the heading, the selected altitude to the altitude (to 100 ft), the airspeed bug to the airspeed, the course to the VOR; on the Map, back over the aircraft. In the menu: the selected item. |
| Key `PUSH`, held | Open or close the menu. The browser page and the face send it after 0.7 s. |
| Key `BACK` | The menu's Back button. |
| Touch | A page's button; an alert banner (to its page); on the ADI a field (below) or the menu; on MFD Data a field's list; on the engine pages a gauge's page; on a map, the range for the knob. In the menu: an item, its ◀ ▶ arrows, or Back. |
| Drag | Up from the foot of the screen: the menu. On the Map page: pans. In the menu, up or down: the selection. |

Touch buttons:

| Page | Buttons |
|---|---|
| ADI | SPD (airspeed bug) upper left, ALT (selected altitude) upper right, HDG lower left (4-1 only). |
| HSI, HSI Map | HDG, CDI (next source: each navigator's GPS, then VLOC), CRS. |
| CDI | CDI, CRS. |
| Map, Traffic, Terrain | Range. |

On the ADI a touch on a field opens its page, and Back there goes straight
back (`touch.go`):

| Field | Page |
|---|---|
| BARO setting | BARO: a keypad to type the setting (29.92 as `2992`, or 3 to 4 digits in hPa), BKSP, STD, Enter and Back. The Small knob still turns the setting; a push enters what is typed. |
| Misc field | Misc. Field: TAS, GS, OAT or Off. |
| MSG | Messages. |
| CDI or VDI | NAV Options. |
| Altitude tape or overlay | Units. |

At an extreme attitude the ADI's knob, push and touches do nothing (PG
2-20).

## Menu

Page Options (the page's own), Backlight, System (Units, Info, Battery),
Messages. The pages' options:

| Page | Options |
|---|---|
| ADI | Misc. Field; NAV Options (CRS, CDI Source, CRS DEVS, CRS Select, Mode); ADI ACFT Symbol; Overlay. |
| HSI | Bearing 1, Bearing 2: Off, NAV1, GPS1, GPS2. |
| CDI | CDI Source. |
| HSI Map | Traffic, Terrain. |
| Map | Orientation (North Up, Track Up, Heading Up), Traffic, Airspaces, Topo, Runways, Restore Defaults. |
| Traffic | Altitude Filter: Normal (±2700 ft), Above, Below, Unrestricted. |
| Terrain | Inhibit, Legend. |
| MFD Data | Restore Defaults. |
| Fuel | Reset Fuel Used. |

## Installation options

The real unit's installer settings are panel options (`installFrom`):

| Option | Default | Does |
|---|---|---|
| `unit=` | standby | The configuration (above). |
| `pages=` | all | The configuration's pages to keep, in order. |
| `config=3-1` | 4-1 | No heading card on the ADI. |
| `pointer=sky` | fixed | The roll pointer turns with the sky (PG 2-10). |
| `rollarc=off` | on | Only the roll scale's ticks (PG 2-9). |
| `symbol=white` | yellow | The aircraft symbol's colour (PG 2-9). |
| `vsi=3000`, `4000` | 2000 | The VSI range, which sets the tapes' ranges (PG 2-14). |
| `alive=30`, `40` | 20 | The airspeed come alive speed (PG 2-11). |
| `ticks=off` | on | No minor tick marks on the tapes. |
| `gsl=off` | on | No GSL altitude when the ADC fails (PG 2-19). |
| `baro=std` | previous | A push from STD BARO leaves 29.92 set (PG 2-13). |
| `extreme=50` | 40/20 | Extreme pitch chevrons from 50° up and 30° down (PG 2-20). |

## What is built

- **ADI** (PG 2-9 to 2-20): attitude, airspeed with its bug, altitude with
  the selected altitude bug and the overlay, the setting in inHg or hPa
  and STD BARO, VSI, the heading card with its bug (4-1), the misc field,
  NAV 1's CDI and glideslope, the abnormal displays and the declutter.
- **HSI**: the heading-up card with the heading readout, the heading bug,
  the track diamond, the turn rate band, the course pointer, deviation and
  TO/FROM of the CDI source (GPS magenta, VLOC green), the GPS phase and
  OBS/SUSP, the ident and distance, bearing pointers with their sources,
  and the vertical deviation (glideslope, glidepath or VNAV).
- **CDI**: the source and phase, the waypoint or station and distance, a
  wide deviation scale with TO/FROM, the cross-track error and the
  vertical deviation.
- **HSI Map**: the card with a heading-up map inside (flight plan,
  traffic, relative terrain), the course arrow, the aircraft and the
  range.
- **Map**: the aircraft at the centre, north, track or heading up, topo
  shading, airspace, runways, airports, VORs, NDBs and intersections by
  range, the flight plan, traffic, a range ring, panning.
- **Traffic**: heading up, rings at the range and half of it, the targets
  with relative altitude and trend, the altitude filter.
- **Terrain**: heading up, terrain red within 100 ft below the aircraft
  and yellow within 1000 ft, the alert, inhibit and the legend.
- **Alerts**: forward-looking terrain alerting and traffic advisories (the
  shared rules); a banner on the other pages that leads to the page, or
  "TER" / "TFC" on a unit without it.
- **MFD Data**: the destination and six fields: Active WPT, BRG, DIS, DIS
  to DEST, DTK, ETA, ETE, GS, GSL, OAT, TAS, TKE, TRK, XTK, Time, Fuel
  Flow.
- **Main EIS**: RPM and MAP dials (RPM alone with a fixed-pitch
  propeller), oil pressure and temperature, fuel flow and EGT bars, the
  fuel in each tank. Ranges come from the aircraft's engine profile.
- **CHT/EGT**: EGT and CHT bars against their scales.
- **Fuel**: fuel remaining from the tanks, flow, fuel used (counted every
  second from the flow), endurance, range and economy at the present
  ground speed, and the tank bars.
- **Messages** (PG 1-3, 3-23, 3-24): GPS INOP, AHRS no GPS and NAV INOP,
  with the Message Alert Indicator.

## What differs from the real unit

- **Fonts and artwork** are our own (Go Bold and simple shapes). Sizes and
  places follow the guide's text, not its figures. Not checked against a
  real unit.
- **The screen** is drawn on 480 x 480 pixels: the guide gives no
  resolution.
- **The menu** is the full-screen one on every configuration. A primary
  ADI or HSI has a half-screen menu scrolled side to side on the real
  unit.
- **Touch and hold** is not there: the bus has no held touch, so the
  syncs that the guide puts on a touch and hold of a button are on a push
  of the Small knob. A touch anywhere on the ADI also opens the menu, and
  the BARO keypad and the Misc. Field page are fshub's.
- **Timings** the guide does not give are ours: the page bar shows for
  3 s, a touch button keeps the knob for 10 s.
- **Ranges** of the traffic page (2, 6, 12, 24 NM) and the terrain page
  (1 to 100 NM) are ours; the guide does not list them.
- **Reversion** is triggered by the primary ADI leaving the bus, not by
  its sensor faults, and there is no reversionary switch.
- **CHT/EGT** shows one pair of bars: the simulators report one EGT and
  one CHT per engine. No lean assist, no Aux EIS, Aux Fuel or Flight
  Summary pages.
- **Not built:** the weather pages (SXM, FIS-B), Stormscope, radar
  altimeter and transponder pages (no simulator reports them); Direct-To
  and waypoint information from the map (the navigators own the flight
  plan); map features touched for their banner; Vspeed bugs and
  minimums; the startup screen; Mach; the backup battery; and remembering
  the pilot's settings across restarts.
- **Baro** steps 1 hPa a detent, also in inHg: the simulators report the
  setting in whole hectopascals.
- **NAV 2** is not available on the ADI's CDI: it reads one NAV receiver.
- **Backlight** darkens the picture for a negative offset; a positive
  offset changes nothing.

## Tests

```powershell
go test ./panels/garmin/gi275/
$env:GI_SCREENSHOTS="C:\some\dir"; go test ./panels/garmin/gi275/   # also save PNGs
```

`TestPrimaryAndStandby` runs a primary ADI and a standby on the
in-process bus with a fake simulator: the standby's heading bug reaches
the simulator, and the standby reverts when the primary goes.
