# GI 275D panel (`garmin.gi275d`)

A GI 275D-style standby attitude indicator: a round 3.125" touch screen
with one dual concentric knob in the lower left corner. It shows
attitude, airspeed and altitude (the 3-1 configuration), with heading at
the foot of the screen in the 4-1 configuration, and the VOR/LOC deviation
of the NAV receiver on the attitude display. No other pages.

Source (clean-room rules, see `gns/README.md`):

- GI 275D Pilot's Guide, 190-03060-00 Rev. C, software 3.40 ("PG"),
  sections 1 (system overview), 2 (flight instruments) and appendix A
  (annunciations and messages). Its figures were not used: the layout is
  laid out from the text.
- No trainer was observed: Garmin has no PC trainer for the GI 275D.

The panel reads labels and sends `SIM_SET` for the altimeter setting and
NAV 1's course, so it works with MSFS, X-Plane and the demo aircraft, on
the gateway or on any other fshub host. Attitude, air data and GPS come
from the sensors the cockpit profile binds (`panels/sensor`), so a GI 275D
can read a different AHRS from the PFD's. The altimeter setting and the
course belong to no system (`panels/avsys`), so the panel is a unit of
none.

## Shared code

The flight instrument parts are shared with the GDU 1210 through
`panels/garmin/efis`: the attitude display (sky and ground, pitch scale,
roll scale and pointer, slip/skid, both aircraft symbols), the rolling
digits, the failure X, the colours and type, TAS, the aircraft profiles
with their airspeed markings, the sensor-bound bus reading and the NAV
receiver view. The GDU 1210 draws through the same code, pixel for pixel
as before.

## Files

| File | What |
|---|---|
| `gi275d.go` | Registration, installation options, settings, bus plumbing. |
| `state.go` | One snapshot of the bus per frame; messages, unusual attitude, GSL, heading or track. |
| `draw.go` | The screen: attitude, tapes, VSI, CDI and VDI, misc field, message indicator, heading card, round mask. |
| `menu.go` | The knob, the push, touches and the menu tree. |
| `face.go`, `web.go`, `index.html` | The bezel for a window or a Pi, and the browser page. |

## Inputs

| Input | Does |
|---|---|
| Knob `SMALL` | The altimeter setting, 1 hPa a detent (PG 2-13). In the menu: the selected value (CRS, Backlight), else the selection. |
| Knob `LARGE` | In the menu: the selection. |
| Key `PUSH` | STD BARO, and back to the setting before it (PG 2-13). In the menu: the selected item. |
| Key `PUSH`, held | Open or close the menu (PG 1-2). The browser page and the face send it after 0.7 s. |
| Key `BACK` | The menu's Back button. |
| Touch | A menu item, its ◀ ▶ arrows, or Back. On a field of the flight instruments, the page that sets it (below); elsewhere, the menu. |
| Drag | Up or down: the menu's selection. |

A touch on a field opens its page, and Back there goes straight back to
the instruments (`touch.go`):

| Field | Page |
|---|---|
| BARO setting | BARO: a keypad to type the setting (29.92 as `2992`, or 3 to 4 digits in hPa), BKSP, STD, Enter and Back. The Small knob still turns the setting; a push enters what is typed. |
| Misc field | Misc. Field: TAS, GS, OAT or Off. |
| MSG | Messages. |
| CDI or VDI | NAV. |
| Altitude tape or overlay | Units. |

At an extreme attitude the knob, the push and touches do nothing (PG
2-20).

## Installation options

The real unit's installer settings are panel options (`installFrom`):

| Option | Default | Does |
|---|---|---|
| `config=3-1` | 4-1 | No heading card. |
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

- **Attitude** (PG 2-9, 2-10): sky and ground, the pitch scale every 2.5°
  to ±20° and every 5° beyond, the roll scale with ticks at 10°, 20°, 30°,
  45° and 60°, fixed or sky pointer, slip/skid, chevron or standard
  aircraft symbol in yellow or white.
- **Airspeed** (PG 2-10 to 2-12): the moving tape with ticks every 5 kt and
  labels every 10 kt, the speed range strip from the aircraft profile,
  the rolling readout, dashes below the come alive speed, and the readout
  white on red above VNE.
- **Altimeter** (PG 2-12, 2-13): the moving tape with labels every 100 ft
  and ticks every 50 ft, the rolling readout, the overlay in the other
  unit above it, and the setting below in inHg or hPa, STD BARO.
- **VSI** (PG 2-13, 2-14): a fixed scale in thousands of fpm or in m/s,
  ±2000, 3000 or 4000 fpm.
- **Heading** (PG 2-14): a heading-up compass card with letters and labels
  every 30°, ticks every 10° and 5°; the GPS track in magenta, "TRK",
  without the AHRS heading.
- **Misc field** (PG 2-15): TAS, GS, OAT or off.
- **Navigation** (PG 2-16, 2-17): NAV 1's deviation in green with to/from,
  the source (VOR1, ILS, BC), the selected course with CRS Select, the
  glideslope on a localizer or NO GS, CRS DEVS on or off, the back course
  reversing the deviation, and the course set from NAV > CRS.
- **Abnormal operation** (PG 2-18 to 2-20, 3-21, 3-22): a red X over the
  attitude, the airspeed, the altimeter and VSI, and the heading;
  GSL altitude from the GPS with the ADC failed; extreme pitch chevrons;
  a bar of sky or ground with the horizon off the screen; the declutter
  at extreme pitch and bank.
- **Menu** (PG 1-2 to 1-6): Misc. Field; NAV (CRS, CDI Source, CRS DEVS,
  CRS Select, Mode); Backlight; System (Units: BARO and ALT/VS; Symbol;
  Overlay; Info; Battery); Messages.
- **Messages** (PG 1-3, 3-23, 3-24): GPS INOP, AHRS no GPS and NAV INOP,
  with the Message Alert Indicator flashing until the Messages page is
  seen.

## What differs from the real unit

- **Fonts and artwork** are our own (Go Bold and simple shapes). The
  guide's figures were not available as pictures, so sizes and places
  follow the text, not the unit's screen. Not checked against a real
  unit.
- **The screen** is drawn on 480 x 480 pixels: the guide gives no
  resolution.
- **The menu's look** (rows with values, ◀ ▶ arrows, Back at the foot) is
  our own. The guide names the items but shows no layout in its text.
- **Touch** is fshub's own: the guide says all operations are done with
  the knobs (PG 1-2). A touch on a field opens the page that sets it,
  and the BARO keypad and the Misc. Field page are fshub's.
- **Baro** steps 1 hPa a detent, also in inHg: the simulators report the
  setting in whole hectopascals.
- **NAV 2** is not available: fshub reads one NAV receiver, so CDI Source
  is grey on VOR1/LOC1. A localizer is recognised by its glideslope, so a
  localizer without one shows as VOR1. With the simulator's GPS driving
  the NAV receiver the deviation is removed.
- **Not built:** Mach and Mmo (no Mach in the air data), the flap and
  altitude VNE, the inverted airspeed tape, the airspeed pointer at zero,
  the backup battery and its annunciations (fshub has no unit power), the
  AHRS alignment, PFD syncing, the remaining system messages (hardware
  faults), the sky pointer moving to the centre at large banks, and
  remembering the pilot's settings across restarts.
- **Backlight** darkens the picture for a negative offset; a positive
  offset changes nothing (the browser and the Pi have no backlight to
  turn up).

## Tests

```powershell
go test ./panels/garmin/gi275d/
$env:GI_SCREENSHOTS="C:\some\dir"; go test ./panels/garmin/gi275d/   # also save PNGs
```
