# G5 panels (`garmin.g5`, `garmin.g5hsi`)

A G5-style electronic flight instrument: a 3.5" upright colour screen
(240 x 320 pixels), a power button in the upper left corner and one
selection knob, with a push, in the lower right. It is two panel types,
for the two ways a G5 is installed:

| Panel | Type | Installation |
|---|---|---|
| G5 ADI | `garmin.g5` | The attitude indicator: starts on the PFD page; the HSI page can be shown from the menu. |
| G5 HSI | `garmin.g5hsi` | The HSI: starts on the HSI page; the PFD page can be shown from the menu. |

A cockpit with both turns on both. They share the G5 unit numbering, so
the app shows them as `G5#1` and `G5HSI#2`.

Sources (clean-room rules, see `gns/README.md`):

- G5 Electronic Flight Instrument Pilot's Guide for Certified Aircraft,
  190-01112-12 Rev. L (February 2023, software 8.00) ("PG"). "PG n.n" in
  the code is the guide's section. The text was read; the guide's figures
  could not be viewed, so the layout is built from the text (what is
  where, its colour and range), the screen size, and public descriptions
  of the unit's layout (heading tape across the top, airspeed left,
  altimeter and VSI right, turn rate and slip/skid at the foot).
- No trainer was observed: Garmin has no PC trainer for the G5.
- Where the guide leaves a choice to the installer (the PG says "if
  configured"), it is a panel option (below).

The panel reads labels, sends the altimeter setting and NAV 1's course,
and sets the heading bug and the selected altitude as a unit of the AP 1
controls (`panels/avsys`). It works with MSFS, X-Plane and the demo
aircraft, on the gateway or on any other fshub host. The CDI source is the
one the navigator selects (`CDI_SOURCE`): on a G5 the source is changed on
the external navigator (PG 2.3).

## Shared code

The attitude display (sky, ground, horizon, pitch ladder, roll scale,
aircraft symbol), the flight director command, the selected altitude
alerting, the airspeed and heading trends, TAS, the aircraft profiles
(Vspeeds and the airspeed bands), the CDI source and bearing reading and
the colours come from `panels/garmin/efis`. The G5 draws its own tapes,
rose and boxes at its own size. Four bold type sizes for small screens
were added to `gns/gfx` (`BoldTiny` to `BoldLarge`).

## Layout

PFD page (PG 2.1), top to bottom:

- the heading tape across the top (labels every 10°, ticks every 5° and
  1°), the heading in the box, the cyan heading bug, the magenta ground
  track and the navigation course;
- under it the battery status (left), the autopilot status box (middle,
  with a GFC 500 or fshub's GFC 600) and the selected altitude (right);
- the attitude across the whole screen, with the airspeed tape on the left
  and the altimeter and VSI on the right; the vertical deviation scale left
  of the altimeter;
- under the airspeed tape the ground speed and TAS; under the altimeter
  the altimeter setting and the OAT;
- at the foot the turn rate indicator and the slip/skid ball, and the CDI.

HSI page (PG 2.2): the heading over the lubber line, the rose (labels
every 30°, ticks every 10° and 5°), the heading bug, the ground track
with its dashed line, the bearing pointers outside the white ring, the
course pointer and deviation bar, the TO/FROM arrow, the source and the
CDI scale inside the rose, the distance and waypoint top left, the
selected heading top right, the vertical deviation on the right and the
wind (GAD 13) bottom left.

## Controls

| Control | PFD page | HSI page | Menu |
|---|---|---|---|
| Knob turn | altimeter setting | heading bug | move the cursor, or change the value being edited |
| Knob push | open the menu | open the menu | select; push again to finish |
| Knob push and hold | | sync the heading bug to the heading | while editing: sync (heading, altitude, VOR course) |
| Power press | the backlight page; again: Auto | same | |
| Power hold 5 s | off (and on) | same | |

On the backlight page the knob sets the level (and leaves Auto) and a push
closes it (PG 1.4.2). Keyboard in a panel window: arrows turn the knob,
Enter pushes, H pushes and holds, P presses the power button.

## Menu

The main menu (PG 1.5.2) shows what applies now:

- Heading (Track with no magnetometer): the bug; closes with a push.
- Altitude (PFD page): the selected altitude, 100 ft a detent.
- HSI (PFD page, when the HSI page is enabled) or PFD (HSI page).
- Course: the VOR or localizer course, while the G5 has VOR or LOC data.
- GPSS (with `gpss=on`): GPSS on or off.
- ESP (PFD page, with an autopilot that reports AFCS state).
- Message: the system messages, when there are any.
- Setup: Bearing Pointer 1, Bearing Pointer 2 (None, GPS, VLOC), Baro
  Units (inHg, hPa, mb), GPS Status, About.
- Back.

The settings (bearing pointers, baro units, backlight, ESP, GPSS) are kept
in the instance's store for each panel.

## Panel options (the installation)

| Option | Meaning |
|---|---|
| `hsi=off` | no HSI page on the attitude indicator |
| `pointer=sky` | the sky pointer (default: the ground pointer) |
| `battery=always` / `battery=none` | the battery status always shown / no battery (default: shown on battery power) |
| `gad13=off` | no GAD 13: no OAT, TAS or wind |
| `gpss=on` | a GAD 29B/29D: the GPSS menu item |
| `unusual=off` | stay on the HSI page at an unusual attitude |
| `espbank=60` | the ESP roll limit, 45 to 60° |

## Battery and power

The simulator gives no G5 battery, so the panel keeps one: when the bus
voltage the simulator reports drops below 10 V the unit runs on its
battery, raises "External Power Lost", drains it over four hours (PG 1)
and turns off when it is empty. With power back it charges. The battery
status shows the charge, or after a minute on battery the time left. With
`battery=none` the unit turns off with the aircraft's power.

## What differs

- The guide's figures were not seen: positions and sizes are fshub's,
  from the text. Setup's GPS Status and About pages and the menu's look
  are fshub's.
- The menu's ESP item turns the roll limit indicators on and off only:
  fshub's autopilots have no ESP.
- GPSS is shown (the hollow bug and the annunciation) but fshub sends no
  GPSS steering: the heading bug belongs to the pilot.
- The OBS menu item, the dual-cue flight director, MAXSPD and MINSPD, and
  the navigator messages (MSG, WPT) are not built.
- The altimeter setting steps 1 hPa a detent in every unit: the bus
  carries whole hectopascals.
- The unusual attitude limits are fshub's (pitch +30°/-20°, bank 60°): the
  guide leaves them to the installation manual.
- ALIGNING shows for 10 s after the unit is turned on; the simulator's
  attitude is good at once.
