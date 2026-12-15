# GI 275 panels (`garmin.gi275pfd`, `garmin.gi275`)

A GI 275-style electronic flight instrument: a round 3.125" touch screen
with one dual concentric knob in the lower left corner. Like the G1000,
it is two panel types, and people pick which one to turn on:

| Panel | Type | Configuration |
|---|---|---|
| GI 275 PFD | `garmin.gi275pfd` | The primary ADI: the ADI page only, with the half-screen menu. |
| GI 275 MFD | `garmin.gi275` | The standby ADI / MFD: every page, with the full-screen menu. |

On the MFD the Large knob turns through its pages: ADI, CDI, HSI, HSI
Map, Traffic, Terrain, Map, MFD Data, Main EIS and Fuel. It starts on
the HSI page; the ADI is two detents counter-clockwise, or a rapid
counter-clockwise turn away. Each page has
touch fields or buttons that pick what the Small knob sets, and its own
options in the menu. An aircraft with a primary ADI and a standby beside
it turns on both, and has two panels, `GI#1` and `GI#2`. The MFD keeps
the type name of the first GI 275 panel, so a cockpit that had one on
keeps it.

Sources (clean-room rules, see `gns/README.md`):

- GI 275 Pilot's Guide, 190-02246-01 Rev. T ("GI 275 PG"): section 1
  (configurations, pages, controls, menus, keypad, reversionary
  operation), 2 (flight instruments: ADI, CDI, HSI, HSI Map), 3 (EIS), 4
  (Map, MFD Data) and 5 (terrain and traffic). The ADI's layout follows
  the guide's figures of the ADI (the round layout below); the other
  pages follow its text only.
  "PG p. N" in the code is the guide's printed page number.
- The ADI was first built from the GI 275D guide (190-03060-00 Rev. C,
  software 3.40). Its page numbers are the "PG x-y" references left in
  `draw.go`; the GI 275 guide describes the same ADI.
- The aim is the real unit's behaviour: where the guide says how a
  control works, the panel does that, and nothing of fshub's own is added
  to the controls. What fshub cannot do is listed under "What differs".
- No trainer was observed: Garmin has no PC trainer for the GI 275.

The panel reads labels, sends `SIM_SET` for the altimeter setting and NAV
1's course, and sets the heading bug, the selected altitude and the
airspeed bug as a unit of the AP 1 controls (`panels/avsys`), so it works
with MSFS, X-Plane and the demo aircraft, on the gateway or on any other
fshub host. With two GI 275s (or a GI 275 and a GDU 1210) the bugs stay
the same on both. Attitude, air data and GPS come from the sensors the
cockpit profile binds (`panels/sensor`). The CDI source is the one the
sim panel keeps (`CDI_SOURCE`), the same on every display. It is set for
the unit, not for a page: the CDI button on the HSI, HSI Map and CDI
pages and CDI Source in the ADI's NAV Options all change the one source,
and the ADI's CDI, the HSI and the CDI page all show it until the pilot
changes it again.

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
| `apbar.go` | The autopilot's mode bar on the ADI. |
| `draw.go` | The ADI page: attitude, tapes and bugs, VSI, CDI and VDI, misc field, message indicator, heading card; the render dispatch and round mask. |
| `views.go` | The other pages. |
| `menu.go`, `options.go` | The knob, the push, touches, drags, the menu tree and each page's options. |
| `touch.go` | The ADI's touch fields. |
| `face.go` | The bezel for a window, a Pi or the browser page (`panels/face`). |

## The ADI's round layout

The ADI is laid out for the round screen as the guide's ADI figures show
it (`layoutFor` in `draw.go`):

- The attitude fills the screen. The aircraft symbol is at the screen's
  centre in every configuration, and the roll scale is just under the top
  of the rim.
- The airspeed and altitude scales follow the rim: the ticks start at
  the screen's edge, at the left for airspeed and at the right for
  altitude, with the labels inside them. The speed range strip, the
  trend vectors and the selected airspeed and altitude bugs are on the
  rim too.
- Each readout points outward at its scale: the airspeed pointer to the
  left, the altitude pointer to the right. The last digits roll in the
  taller end of the box.
- Altitude labels have the thousands with a small hundreds digit beside
  them (5700 ft is "5" and a small "7").
- The vertical speed is a readout under the altitude readout: an arrow
  up or down and thousands of feet per minute to a tenth (metres per
  second with metric units). It is absent in level flight.
- The flight director's command bars are a magenta chevron as long as
  the aircraft symbol's. Its underside has the shape of the symbol's
  top, so the symbol flown into it fits neatly inside and neither covers
  the other. It is shown while a
  flight director is on: fshub's own autopilot's (`AFCS_STATE`) when
  there is one, else the simulator's (`AP_STATE`).
- The autopilot's mode bar crosses the screen under the HDG and BARO
  buttons: the lateral mode at the left, AP (or FD, in white) and YD in
  the middle, the vertical mode at the right; active modes green, armed
  ones small and white. It is absent with the autopilot, flight director
  and yaw damper off. The modes are fshub's own autopilot's
  (`AFCS_STATE`) when there is one, else the simulator's.
- The misc field is flush against the left rim and the Message Alert
  Indicator against the right rim, beside the heading card, which sits
  directly under the mode bar.
- The pitch scale has a labelled line every 10°, a shorter line at each
  5° and a short one every 2.5° near the horizon.
- The four buttons (airspeed and altitude above the scales, HDG and BARO
  below them, with the CDI between those two) sit flush against the rim, which cuts their outer ends.
  They are rounded and shaded light at the top to dark at the foot, so
  they read as keys to touch; the one with the Small knob has a cyan
  rim. In
  the 4-1 configuration the compass card is at the foot of the screen
  with the heading readout on it.

## Configurations

The panel type picks the configuration: the PFD is always `primary-adi`.
On the MFD the `unit` option can pick another (GI 275 PG 1.4, Normal
Operation):

| `unit=` | Pages |
|---|---|
| `standby` (or `secondary`, the default) | Every page: the standby ADI / MFD. |
| `primary-adi` (or `primary`) | The ADI only. |
| `primary-hsi` | HSI and HSI Map. |
| `standby-hsi` | HSI, HSI Map and the ADI. |

A unit starts on its first page, except the standby ADI / MFD, which
starts on the HSI.

`pages=` keeps only the listed pages of the configuration, in the listed
order (for example `pages=ADI,HSI,Map,Main EIS`). The unit then starts
on the first page listed.

**Reversion** (GI 275 PG 1.4, Reversionary Operation): a standby unit
that has seen a primary ADI on the bus (`adi.primary` role) and then
loses it shows the ADI page only, until the primary is back. A rapid
counter-clockwise turn of the Large knob (three detents at once) goes to
the ADI page on any unit that has it.

## Inputs

| Input | Does |
|---|---|
| Knob `LARGE` | The page: clockwise right, counter-clockwise left. The ring stops at the first and last pages; a turn past them flashes a white half circle at that side of the screen for 1.2 s, and the pilot turns the other way. The page bar shows the page's name and a dot for each page for 3 s. A rapid counter-clockwise turn: the ADI page. In the menu: the selection. |
| Knob `SMALL` | The field or button last touched on the page, which stays highlighted; else the page's own: BARO on the ADI (1 hPa a detent), the heading bug on the HSI, the course on the CDI, the range on the maps (clockwise zooms in). In the menu: the selected value, else the selection. |
| Key `PUSH` | Sync the Small knob's function: STD BARO and back, the heading bug to the heading, the selected altitude to the altitude (to 100 ft), the course to the VOR; on the Map, back over the aircraft. In the menu: the selected item. |
| Key `PUSH`, held | Open or close the menu. The face sends it after 0.7 s. |
| Key `BACK` | The menu's Back button. |
| Touch | A page's field or button; an alert banner (to its page); on MFD Data a field's list; on an EIS page, RPM or MAP to Main EIS and the fuel to Fuel. In the menu: an item, its ◀ ▶ arrows, or Back; on the half-screen menu, its scroll arrows, and a touch above it closes it. |
| Touch and hold | On a field or button, the sync (as a push after a touch); on the menu's Back, the menu closes (PG p. 7, 9). Held still for 0.7 s on the face; `TOUCH_HOLD` on the bus. |
| Drag | Up from the foot of the screen: the menu. On the Map page: pans. In the full-screen menu, up or down: the selection; in the half-screen menu, side to side. |

Touch fields and buttons (PG p. 43 to 52):

| Page | Fields and buttons |
|---|---|
| ADI | The Barometric Pressure Datafield below the altimeter, the Selected Altitude field above it, the airspeed reference above the airspeed indicator, the Heading Datafield below the airspeed indicator (4-1 only). A touch opens the field's keypad (BARO in inches as 29.92 or in hPa, ALT, IAS, HDG) and gives it the Small knob, which it keeps after Enter or Back; a touch and hold syncs it instead. |
| HSI, HSI Map | HDG, CDI (the next source at each touch: each GPS system, then VLOC; navigators on the same GPS system are one source, so with all of them on GPS 1 it goes GPS1, VOR1, GPS1), CRS. |
| CDI | CDI, CRS. |
| Map, Traffic, Terrain | Range. |

The airspeed reference is a button above the airspeed indicator, shown
with an autopilot: it holds the autopilot's selected airspeed ("---KT"
when unset). A touch gives it the Small knob, 1 kt a detent; a push or a
touch and hold sets it to the airspeed. Its bug shows on the tape while
the autopilot holds an airspeed (PG p. 244).

The GI 275 is a display: it never engages or changes an autopilot mode.
The selected altitude, the airspeed reference and the heading bug it sets
are the targets of AP 1 (`avsys.Controls`), armed for the autopilot to
capture: a new selected altitude is captured from VS, PIT, IAS or FLC,
and the airspeed reference is flown only in an airspeed mode. Neither
moves the aircraft by itself.

The Barometric Pressure Datafield shows "STD" on STD BARO: "STD BARO"
does not fit it.

At an extreme attitude the ADI's knob, push and touches do nothing (PG
p. 65).

## Menu

A swipe up from the foot of the screen or a push and hold of the Small
knob opens it (PG p. 9). A standby unit has the full-screen menu: the
page's title at the top, four large rows down the middle (a row's name
above its value, ◀ ▶ at its ends when the value turns), Back on the left
with the knob's "Scroll / PSH SEL" under it, the scroll arrows on the
right and a scroll bar while the page is longer than the screen. Every
button is sized for a finger. The page's options are under "ADI
Options", "HSI Options" and so on.

A menu item that takes a number opens the keypad on a touch or a push
(PG 1.3, Data Entry): the item's name at the top, the Entered Data field
with BKSP beside it, the keys 1 to 9, +/- and 0, Back on the left and
Enter on the right. The field opens on the value, all highlighted; the
first digit typed clears it, and digits come in at the right. The Large
knob moves the cursor along the field and the Small knob turns the digit
under it. Enter or a push sets the value and goes back to the menu; a
value out of range keeps the keypad open with the field in red. Back, or
`BACK`, goes back without a change; a push and hold closes the menu. The
items with a keypad: NAV > CRS, Airspeeds > each Vspeed's Speed,
Minimums > Alt Min Value, Backlight > Offset, and the ADI's touch fields. A primary ADI or HSI has the half-screen menu
under the instruments, its tiles scrolled side to side, and the page's
options under the generic "Options" (PG p. 10, 39).

Options, Backlight, System (Units, Info, Battery, Setup > SYNC Control >
Standby SYNC, Crew Profile), Messages. The pages' options:

| Page | Options |
|---|---|
| ADI | Misc. Field; NAV Options (CRS, CDI Source: the unit's source, each GPS system then VOR1/LOC1, CRS DEVS, CRS Select, Mode); Airspeeds (All On, All Off, Glide, Vx, Vy, Vr, each with its Bug and Speed, Restore Defaults); Minimums (Alt Min Bug, Alt Min Source, Alt Min Value); ADI ACFT Symbol; Overlay. |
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
| `unit=` | standby | The MFD's configuration (above). The PFD ignores it. |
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
| `trend=10` | 6 | The airspeed trend vector's look-ahead in seconds (PG p. 41). |

## What is built

- **ADI** (PG 2-9 to 2-20), in the round layout above: attitude, airspeed
  with its bug, altitude with the selected altitude bug and the overlay,
  the setting in inHg or hPa and STD BARO, the vertical speed readout,
  the heading card with its bug (4-1), the misc field,
  NAV 1's CDI and glideslope, the abnormal displays and the declutter.
  The references and alerts (PG pp. 40 to 45, 60, 61): the airspeed and
  altitude trend vectors, the airspeed yellow while its trend crosses
  Vne, the Glide, Vx, Vy and Vr bugs, the minimum altitude bug, selected
  altitude alerting on the field and the bug, and the standard rate turn
  bank pointers.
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
- **Main EIS** (PG p. 76 to 78), as a single CHT/EGT installation: RPM
  and MAP dials (RPM alone with a fixed-pitch propeller), oil pressure
  and temperature, fuel pressure, fuel flow, CHT and EGT strip gauges,
  the fuel in each tank. Ranges come from the aircraft's engine profile.
  There is no CHT/EGT page in this installation (PG p. 82).
- **Fuel**: RPM and MAP, fuel remaining from the tanks, flow, fuel used (counted every
  second from the flow), endurance, range and economy at the present
  ground speed, and the tank bars.
- **Crew profile** (PG p. 20): every setting the crew changes is kept
  and the unit starts with it, except the Vspeed values and minimums.
- **Standby SYNC** (PG p. 55): on a standby unit, BARO and CDI Source
  sharing can be turned off, giving the unit its own setting or source.
- **Messages** (PG 1-3, 3-23, 3-24): GPS INOP, AHRS no GPS and NAV INOP,
  with the Message Alert Indicator.

## What differs from the real unit

- **Fonts and artwork** are our own (Go Bold and simple shapes). On the
  ADI, sizes and places follow the guide's figures; on the other pages
  its text. Not checked against a real unit.
- **Vertical speed** is the readout under the altitude readout only.
  The guide's text does not describe it; it is read from the altimeter
  figure and confirmed by the user. The 100 fpm at which it appears is
  ours. There is no
  vertical speed scale.
- **The screen** is drawn on 480 x 480 pixels: the guide gives no
  resolution.
- **The MFD's start page** is the HSI, the user's choice: the guide
  does not say which page a standby unit starts on.
- **Timings** the guide does not give are ours: the page bar shows for
  3 s; a touch and hold is 0.7 s.
- **Ranges** of the traffic page (2, 6, 12, 24 NM) and the terrain page
  (1 to 100 NM) are ours; the guide does not list them.
- **Reversion** is triggered by the primary ADI leaving the bus, not by
  its sensor faults, and there is no reversionary switch.
- **Pinch and stretch** on the maps: fshub's inputs have one finger, so
  the range is on the Small knob only.
- **Not built:** the weather pages and Stormscope (left out on purpose);
  the radar altimeter and transponder pages; the Aux EIS and Flight
  Summary pages and the EIS start-up screen; Direct-To and waypoint
  information from the map; map features touched for their banner;
  the aural alerts (the altitude tone, "Minimums"); Side SYNC; Mach;
  the backup battery; and named crew profiles.
- **Baro** steps 1 hPa a detent, also in inHg: the simulators report the
  setting in whole hectopascals.
- **Crew profile**: the 'Default' profile only. It keeps the crew's
  settings in the instance's store (`node.json`), per panel; New, Rename,
  Activate, Copy, Delete, Import and Export are not built.
- **Standby SYNC** with BARO off reads the altimeter on the unit's own
  setting with the standard atmosphere; turned on again the unit takes
  the system's setting (the guide does not say).
- **Minimums** are barometric only: fshub has no radio altimeter, so
  Alt Min Source is grey. The value steps 10 ft.
- **Vspeeds** are Glide, Vx, Vy and Vr from the aircraft profile; Vle,
  Vmca and Vyse are not drawn. The bugs are shown at start-up.
- **The 1000 ft alert's** white box stays until the 200 ft alert; the
  guide says it becomes a white box but not for how long.
- **Flight director**: single-cue bars only, also with the standard
  aircraft symbol.
- **Autopilot mode bar**: the mode names are the GFC 600's and the GDU
  1210's. Only VS shows its reference; the room under the buttons is
  kept for the bar also in an aircraft with no autopilot.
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
