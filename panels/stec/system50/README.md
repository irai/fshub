# S-TEC System 50 autopilot (`stec.system50`, STEC#n)

A two-axis rate autopilot in the style of the S-TEC System 50: a roll
axis with STB, HDG, NAV, APR and REV modes, and altitude hold. With it
comes the panel's GNSS switch, found in aircraft with a GPS steering
converter. In HDG mode the autopilot takes its heading from the heading
bug; with the GNSS switch on (GPSS) it takes its steering from the GPS
navigator instead.

It is here so a pilot can practise with the autopilot in their own
aircraft. The face and its controls follow a photograph of the user's
unit. How each mode behaves is written from general knowledge and has
**not** been checked against the S-TEC pilot's operating handbook yet.
No S-TEC artwork, logo or font is used; the logo's place is left blank.

## How it flies

Like the GFC 600 ([README](../../garmin/gfc600/README.md)), the panel
works out a bank and a pitch and sends `SERVO_CMD`. The gateway's servos
(`panels/sim/servo.go`) move the controls and switch the simulator's own
autopilot off. So it couples to fshub's navigators the same way in MSFS,
X-Plane and the demo aircraft.

- The roll axis is always driven while the AP is engaged.
- The pitch axis is driven only in altitude hold. Otherwise the pilot
  flies pitch.
- No autotrim and no yaw damper. In altitude hold the TRIM UP and DN
  lights show which way to trim when the elevator carries a load.

It is a unit of an AP system (`panels/avsys`), AP 1 unless the cockpit
profile moves it. Turn off the GFC 600 when you use it: the servos take
the first AP 1 unit that sends.

## The face

The MODES window shows STB, HDG and NAV over APR, ALT and REV, lit amber.
Under it are the ON/OFF, ALT and NAV keys. RDY (green) is on the left,
the TRIM UP and DN lights (amber) on the right. The knob is in the
middle, marked L– and –R, with PUSH HDG/STB under it. APR and REV are at
the bottom. A strip under the face holds the yoke's AP DISC and the
panel's GNSS switch with its light.

## Controls

| Control | What it does |
|---|---|
| `ON/OFF` | Engages in STB, wings level, when RDY is lit. Pressed again, disengages. After an abnormal disconnect the first press stops RDY flashing. |
| Knob, turned (`TURN`) | In STB, commands a turn: wings level at the centre, a standard rate turn at full travel (10 clicks). |
| Knob, pushed (`PUSH`) | HDG/STB: from STB to HDG; from any other mode to STB, wings level. |
| `NAV`, `APR`, `REV` | Selects the mode. Its key again goes back to HDG. |
| `ALT` | Altitude hold on or off, at the altitude when pressed. Needs the AP engaged. |
| `AP DISC` (yoke) | Disengages the AP and altitude hold. |
| `GNSS` (panel) | The GPS steering switch. Its light shows it on. |

On a screen, touch the knob's cap to push it, or its ring left or right
of centre to turn it a click; dragging sideways on it turns it too.

## Modes

| Mode | Lit | Behaviour |
|---|---|---|
| STB | STB | Bank in proportion to the knob, up to standard rate. |
| HDG | HDG | Turns the short way to the heading bug, 1.5° of bank per degree of error, up to standard rate. |
| HDG, GNSS on (GPSS) | HDG | Flies the GPS steering (`GPS_STEERING`) of the navigator coupled to the CDI: the steered path's course, an intercept for the cross-track, and the bank for the path's turn ahead. HDG and the GNSS light stay steady. With no valid steering (no flight plan) the wings stay level. |
| NAV | NAV | Tracks what the CDI shows (`CDI_SOURCE`: the navigator on GPS, NAV 1 on VLOC). Intercepts at 30° per full-scale deflection, at most 45°, and corrects for wind on the ground track. |
| APR | NAV APR | As NAV, at approach sensitivity: 60° per full scale. |
| REV | NAV APR REV | A localizer back course with the front course set on the CDI: flies its reciprocal with the sensing reversed, at approach sensitivity. |
| ALT | ALT | Holds the altitude when engaged, with a smooth level-off at most 500 fpm, pitch +15° / −10°. |

NAV flashes, and the wings stay level, when NAV, APR or REV has no valid
course. Lost attitude or a servo fault disconnects; RDY then flashes until
ON/OFF or AP DISC acknowledges it.

Displays see the modes as `AFCS_STATE`: STB is ROL, HDG is HDG (GPS with
the GNSS switch on), NAV is NAV, APR and REV are VAPP, and altitude hold
is ALT. There is no flight director.

## Not done yet

- Not checked against the S-TEC POH: the engagement in STB, what NAV, APR
  and REV pressed again do, the gains and the fault indication are
  assumptions to check against the user's aircraft.
- No glideslope and no VS.
- Several S-TECs on one AP system don't share their state (the GFCs do,
  `avsys.ObjectShare`). Use one per cockpit.
- No hardware (Pico) version yet. A hardware panel would send the same
  keys and knob.
- Not flown in MSFS or X-Plane yet: tested on the demo aircraft only.

## Testing

- `ap_test.go`: engagement, PUSH HDG/STB, the annunciations, each lateral
  mode's bank (REV included), altitude hold, trim lights, servo faults and
  touch areas, with made-up inputs.
- `draw_test.go`: the screen. Set `STEC_SCREENSHOTS` to a folder to save a
  PNG.
- `panels/all/stec_test.go`: the whole chain on the bus with the demo
  aircraft and a GTN: STB, HDG to the bug with ALT, then GNSS onto a GTN
  direct-to, then AP DISC.
