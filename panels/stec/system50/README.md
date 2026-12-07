# S-TEC System 50 autopilot (`stec.system50`, STEC#n)

A two-axis rate autopilot in the style of the S-TEC System 50: a roll
axis with stabilizer, heading and nav tracking modes, and altitude hold.
With it comes the remote GNSS switch found in aircraft that have a GPS
steering converter. With the switch on, the heading mode flies the
navigator's GPS roll steering instead of the heading bug.

It is here so a pilot can practise with the autopilot they have in their
own aircraft. It is not a copy of the unit: the controls and modes below
are written from general knowledge of the System 50 and have **not** been
checked against the S-TEC pilot's operating handbook yet. No S-TEC artwork,
logo or font is used.

## How it flies

Like the GFC 600 ([README](../../garmin/gfc600/README.md)), the panel
works out a bank and a pitch and sends `SERVO_CMD`. The gateway's servos
(`panels/sim/servo.go`) move the controls and switch the simulator's own
autopilot off. So it couples to fshub's navigators the same way in MSFS,
X-Plane and the demo aircraft.

- The roll axis is always driven while the AP is engaged.
- The pitch axis is driven only in altitude hold. Otherwise the pilot
  flies pitch.
- No autotrim and no yaw damper. In altitude hold the TRIM arrows show
  which way to trim when the elevator carries a load.

It is a unit of an AP system (`panels/avsys`), AP 1 unless the cockpit
profile moves it. Turn off the GFC 600 when you use it: the servos take
the first AP 1 unit that sends.

## Controls

| Control | What it does |
|---|---|
| `AP` key | Engages in the mode on the selector, when RDY is lit. Pressed again, disengages. After an abnormal disconnect the first press clears the red AP light. |
| Mode selector (`MODE` knob) | `ST` stabilizer, `HD` heading, `LO` track low sensitivity, `HI` track high sensitivity. Keys `ST`, `HD`, `LO`, `HI`, `MODE+`, `MODE-` also select it. |
| `TURN` knob | In ST, commands a turn: centred is wings level, full travel (10 clicks) is a standard rate turn. Touch its centre, or key `TURN0`, to centre it. |
| `ALT` key | Altitude hold on or off, at the altitude when pressed. Needs the AP engaged. |
| `AP DISC` (yoke) | Disengages the AP and altitude hold. |
| `GNSS` (panel) | The GPS steering switch. Its light shows it on. |

On a screen, touch the left or right half of a knob to turn it a step, or
drag sideways on it.

## Modes

| Mode | Behaviour |
|---|---|
| ST | Bank in proportion to the TURN knob, up to standard rate. |
| HD | Turns the short way to the heading bug, 1.5° of bank per degree of error, up to standard rate. |
| HD with GNSS | Flies the GPS steering (`GPS_STEERING`) of the navigator coupled to the CDI: the steered path's course, an intercept for the cross-track, and the bank for the path's turn ahead. Annunciated GPSS. The GPSS and HD lights flash and the wings stay level while there is no valid steering. |
| LO / HI | Tracks what the CDI shows (`CDI_SOURCE`: the navigator on GPS, NAV 1 on VLOC). Intercepts at 30° (LO) or 60° (HI) per full-scale deflection, at most 45°, and corrects for wind on the ground track. The TRK light flashes and the wings stay level with no valid course. |
| ALT | Holds the altitude when engaged, with a smooth level-off at most 500 fpm, pitch +15° / −10°. |
| Disconnect | Lost attitude or a servo fault disconnects, with the AP light flashing red until acknowledged. |

Displays see the modes as `AFCS_STATE`: ST is ROL, HD is HDG (GPS with
the switch on), LO and HI are NAV, and altitude hold is ALT. There is no
flight director.

## Not done yet

- Not checked against the S-TEC System 50 POH. The labels, the engagement
  and the gains above are assumptions to check against the user's
  aircraft.
- No back course (reverse) mode, no glideslope, no VS. The System 50 has
  none of these as far as known.
- Several S-TECs on one AP system don't share their state (the GFCs do,
  `avsys.ObjectShare`). Use one per cockpit.
- No hardware (Pico) version yet. A hardware panel would send the same
  keys and knobs.
- Not flown in MSFS or X-Plane yet: tested on the demo aircraft only.

## Testing

- `ap_test.go`: engagement, each lateral mode's bank, altitude hold, trim
  lights, servo faults and touch areas, with made-up inputs.
- `draw_test.go`: the screen. Set `STEC_SCREENSHOTS` to a folder to save a
  PNG.
- `panels/all/stec_test.go`: the whole chain on the bus with the demo
  aircraft and a GTN: ST, HD to the bug with ALT, then GNSS onto a GTN
  direct-to, then AP DISC.
