# Check record: flight test panel and demo aircraft (2026-11-25)

Applies to the GTN and the GNS in the `fshub` app. The flight test panel
(`panels/flightctl`, `FLT#n`) lets a tester fly the aircraft by hand while
checking a navigator, as the control panel of the Garmin GNS/GTN Windows
trainer does. The demo aircraft (`panels/sim/demo`) stands in for a
simulator, so this works with no MSFS or X-Plane.

## Sources

- The trainer's control panel, from a screenshot the user supplied (not
  committed). It has:
  - an HSI with a rotating compass card, a heading bug, a course pointer
    with a deviation bar, GS flags at both sides, and a knob at each bottom
    corner;
  - an autopilot box with a mode readout ("NAV") and HDG, NAV and ALT
    buttons;
  - a vertical SPEED slider with a readout in knots ("150 kts");
  - an ALTITUDE readout in feet ("0 ft") with UP and DN buttons.
- Our layout follows that arrangement loosely. Every shape is our own,
  drawn with `gns/gfx`. Nothing from the trainer was copied.
- Not observed on the trainer: the knobs' exact step sizes, and whether UP
  and DN move the aircraft or a selected altitude. Here a knob click is 1°
  (wheel with Shift: 10°), and UP/DN step a selected altitude of 100 ft,
  which the aircraft flies to at 1000 fpm while ALT is on.

## Evidence

- `go test ./panels/sim/demo`: the demo aircraft turns at standard rate to
  the bug in HDG, flies the coupler's GPS output in NAV, passes the
  coupler's Auto check of the sim GPS, climbs to the selected altitude,
  changes speed at 5 kt/s, and drifts in its 10 kt wind.
- `go test ./panels/sim -run TestDemoHooks`: the demo runs only when it is
  turned on. It ends when it is turned off, or when a real simulator starts
  on this host (not with `-nosim`).
- `go test ./panels/flightctl`:
  - each control sends the right `SIM_*` command;
  - two quick knob clicks build on each other;
  - the HSI follows `CDI_SOURCE`: a navigator's `NAV_SOLUTION` on GPS, the
    `NAV_RECEIVER` on VLOC, with the glideslope;
  - the browser endpoints answer once, repeat or drag.
- `go test ./panels/all -run TestFlightPanelFliesTheDemoWithTheGTN`: a GTN
  direct-to YSCN. NAV on the panel turns the demo aircraft onto the GTN's
  course, the panel's HSI matches the GTN's DTK and cross-track, and HDG,
  SPD and UP work after.
- `go test ./app -run TestDemoAircraft`: the cockpit page switch, and an
  instance started with `-nosim` becomes the demo gateway.
- Manual run (`fshub -nosim -nohw -web :8601`, browser):
  1. Turned on the demo aircraft. The panel showed 120 kts, 3500 ft, ALT.
  2. Gave the GTN a direct-to YSCN. The HSI showed GPS, the course pointer
     on 234° with a TO arrow, and the deviation bar.
  3. Pressed NAV. The aircraft turned toward the course and the bar moved
     toward the centre.
  4. Dragged the slider to about 200 kt: IAS rose. Two UP clicks gave SEL
     3700, and the aircraft climbed.
  5. The HDG knob and the wheel moved the bug.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| HSI card turns with the heading, heading bug on the card | trainer screenshot | `TestHSIShowsTheNavSource` (drawn), manual run |
| Course pointer and deviation bar from the selected nav source; TO/FROM | trainer screenshot | `TestHSIShowsTheNavSource`, `TestFlightPanelFliesTheDemoWithTheGTN` |
| GS flags when there is no glideslope | trainer screenshot | `TestHSIShowsTheNavSource` |
| Course and heading knobs at the HSI's bottom corners | trainer screenshot | `TestControlsSendSimCommands` |
| AP mode readout and HDG/NAV/ALT buttons | trainer screenshot | `TestControlsSendSimCommands` |
| SPEED slider with a readout in knots | trainer screenshot | `TestControlsSendSimCommands`, `TestSliderScale` |
| Altitude readout in feet with UP and DN | trainer screenshot | `TestControlsSendSimCommands` |

## Differs or not done yet

- The step sizes of the knobs and of UP/DN are our choice (see Sources).
- The panel also shows the heading, bug and course as numbers, and the
  selected altitude. The trainer screenshot shows none of these.
- With a real simulator, SPEED sets the new `AP_AIRSPEED` variable (MSFS
  `AP_SPD_VAR_SET`, X-Plane `airspeed_dial_kts_mach`). That only changes
  the speed when the aircraft's autopilot holds airspeed. Not yet tried on
  MSFS or X-Plane.
- The demo aircraft has no VOR or ILS receiver, so VLOC shows a NAV flag.
- A demo gateway does not step down for a simulator started on *another*
  host. Turn the demo off there.
