# S-TEC System 50 autopilot (`stec.system50`, STEC#n)

A two-axis rate autopilot in the style of the S-TEC System 50: a roll
axis with HDG, NAV, APR and REV modes, a standby (STB) that drives
nothing, and altitude hold. With it
comes the panel's GNSS switch, which selects GPS steering (GPSS). In HDG
mode the autopilot takes its heading from the heading bug; with GPSS
selected it takes its steering from the GPS navigator instead.

It is here so a pilot can practise with the autopilot in their own
aircraft. The face follows a photograph of the user's unit.

## Sources

- S-TEC System Forty / Fifty Pilot's Operating Handbook, PN 8780, 3rd
  Ed., Mar 15, 07: cited as "POH".
- A System 50 Aircraft Flight Manual Supplement for a PA-28 with an Aspen
  PFD: cited as "AFMS". It gives the controls' descriptions (4-1) and the
  GPS tracking procedure (4-3).

No S-TEC artwork, logo or font is used; the logo's place is left blank.

## How it flies

Like the GFC 600 ([README](../../garmin/gfc600/README.md)), the panel
works out a bank and a pitch and sends `SERVO_CMD`. The gateway's servos
(`panels/sim/servo.go`) move the controls and switch the simulator's own
autopilot off. So it couples to fshub's navigators the same way in MSFS,
X-Plane and the demo aircraft.

- The autopilot starts off. The roll axis is driven in HDG, NAV, APR and
  REV; the pitch axis only in altitude hold (POH 1.3). In STB neither is:
  the servos are released and the pilot flies.
- No autotrim and no yaw damper (the yaw damper is an option, POH 3.3).
  In altitude hold the TRIM UP and DN lights prompt a manual trim.

It is a unit of an AP system (`panels/avsys`), AP 1 unless the cockpit
profile moves it. Several units on one AP system are one autopilot
(`avsys.APShare`, label `AP_SHARED`):

- Another System 50, on any host, shows the same programmer: on or off, the
  mode, ALT and the altitude held, the GNSS switch and the turn knob. A key
  on any of them works them all. One that is switched on later takes the
  state the others have.
- The autopilot you switch on is the one that flies. To change to a GFC 600
  in flight, switch the autopilot off and press AP on the GFC. Until one is
  switched on, it is the first unit in. When the panel that flies is closed,
  the next one flies on in the same modes.
- The heading bug is the aircraft's, so every unit flies the same one.
- A GFC 600 shows and works the modes both have: AP, HDG, NAV, APR and ALT.
  What the flying unit does not have goes back: VS pressed on a GFC does
  nothing while a System 50 flies. STB shows as AP off on a GFC, and HDG
  pressed there then engages. While a GFC flies in a mode this unit does
  not have (ROL, VS, GP), this one shows STB or its roll mode alone.

## The face

The MODES window shows STB, HDG and NAV over APR, ALT and REV, lit amber.
Under it are the ON/OFF, ALT and NAV keys. RDY (green) is on the left,
the TRIM UP and DN lights (amber) on the right. The knob is in the
middle, marked L– and –R, with PUSH HDG/STB under it. APR and REV are at
the bottom. A strip under the face holds the yoke's AP DISC and the
panel's GNSS switch with its light.

## Controls

| Control | What it does | Source |
|---|---|---|
| `ON/OFF` | Switches on in STB, when RDY is lit; the servos stay released until a mode is chosen. When operating, disengages and puts out every annunciation. | POH 1.4.1, 3.4; AFMS 4-1 item 3 |
| Knob, turned (`TURN`) | Turns on the face and stays where it is turned; it commands nothing (see Differences). | User request 2026-12-22 |
| Knob, pushed (`PUSH`) | HDG/STB: STB and HDG alternate; from NAV, APR or REV it goes to HDG. | POH 1.4.1; AFMS 4-1 item 6 |
| `NAV`, `APR`, `REV` | Engage their mode. | POH 1.4.1 |
| `ALT` | Engages and disengages altitude hold, alternately. It needs HDG, NAV, APR or REV; going back to STB cancels it. | POH 1.4.2, 3.1.6 |
| `AP DISC` (yoke) | Disengages the autopilot. | POH 3.4 |
| `GNSS` (panel) | Selects GPSS. Its light shows it on. | AFMS 4-3 |

On a screen, touch the knob's cap to push it, or its ring left or right
of centre to turn it a click; dragging sideways on it turns it too.

### From a control head

While this panel is AP 1's active unit (switched on last, or first in), the autopilot buttons of other panels (a
Honeycomb Bravo, a hardware autopilot panel) work it:

| Button | What it does |
|---|---|
| AP | Switches on in STB, or off. In STB the heads see AP off, so AP again leaves it on once their light has gone out; use the unit's `ON/OFF` or `AP DISC`. |
| HDG | HDG, or from HDG back to STB. |
| NAV, APR | Their mode. |
| ALT | Altitude hold on or off. |
| FD, VS, IAS | Nothing: the unit has no such mode. |

With the AP off, only AP does anything. An autopilot that starts alone
starts off, whatever the heads show.

## Modes

Each roll mode lights alone in the MODES window, and ALT lights beside it
(POH 2.1.2). Nothing flashes but a TRIM light.

| Mode | Behaviour | Source |
|---|---|---|
| STB | Standby: no servo is engaged. | User request 2026-12-22; differs from POH 3.1.1 |
| HDG | Turns the short way to the heading bug and holds it, 1.5° of bank per degree of error. | POH 3.1.2 |
| HDG with GPSS | Flies the GPS steering (`GPS_STEERING`) of the navigator coupled to the CDI, with turn anticipation: the steered path's course, an intercept for the cross-track, and the bank for the path's turn ahead. With no steering (no flight plan) the wings stay level. | AFMS 4-3 |
| NAV | Tracks the CDI with low gain (30° of intercept per full scale), smoothing the needle over 5 s so a short swing at VOR station passage is ignored. | POH 3.1.3; AFMS 4-1 item 9 |
| APR | Tracks a LOC, GPS or VOR course with high gain (60° per full scale). | POH 3.1.4; AFMS 4-1 item 5 |
| REV | APR's gain with the needle's sensing reversed: the localizer back course inbound, or the front course outbound. | POH 3.1.5; AFMS 4-1 item 7, 4-3 |
| ALT | Holds the altitude when engaged, with a smooth level-off at most 500 fpm, pitch +15° / −10°. | POH 3.1.6 |
| TRIM | In ALT, a load the trim has not taken lights TRIM UP or DN after 3 s; 4 s later the light flashes; it goes out once trimmed. | POH 3.1.7 |

The largest turn rate is 90% of standard rate, as on a piston aircraft
(`Config.TurnRate`, 0.75 for a turboprop; POH 4.1). Lost attitude or a
servo fault disengages, as the unit does on a low gyro RPM (AFMS 4-1); the
handbook gives no annunciation for it.

Displays see the modes as `AFCS_STATE`: STB is AP off, HDG is HDG (GPS with
GPSS), NAV is NAV, APR and REV are VAPP, and altitude hold is ALT. There
is no flight director.

## Differences from the unit

- STB is a standby that drives nothing, at the user's request
  (2026-12-22). In the handbook STB holds the wings level or flies the
  knob's turn (POH 3.1.1). So the turn knob moves on the face but commands
  nothing.
- NAV, APR and REV use the CDI's course as well as its needle: set the
  course pointer or OBS to the course, also on a localizer. The handbook
  sets the course pointer "for reference only" on a localizer (POH
  3.2.1.2), which suggests the unit tracks the needle alone. The handbook
  has the aircraft within one needle width and 10° of the course before
  engaging; this panel intercepts from further out, at most 45°.
- The handbook gives no gains or trim threshold. They are this panel's
  (`Config`).
- The power-up self test (all lights, the TRIM light sequence, RDY within
  3 minutes; POH 2.1.2, AFMS 4-2) is not drawn: RDY lights as soon as the
  attitude and the servos are there.
- The handbook does not say what NAV, APR or REV pressed again does. Here
  the mode stays.
- The optional control-wheel ALT ENG/DSNG switch and the yaw damper are
  not drawn.

## Not done yet

- No hardware (Pico) version yet. A hardware panel would send the same
  keys and knob.
- Not flown in MSFS or X-Plane yet: tested on the demo aircraft only.

## Testing

- `ap_test.go`: engagement, STB driving nothing, PUSH HDG/STB, the annunciations, each roll
  mode's bank (REV included), NAV's smoothing against APR, altitude hold,
  the trim prompt timing, servo faults and touch areas, with made-up
  inputs.
- `draw_test.go`: the screen. Set `STEC_SCREENSHOTS` to a folder to save a
  PNG.
- `share_test.go`: the shared settings, and a standby that loses its
  inputs.
- `panels/all/apshare_test.go`: several units on the bus: joining in STB
  and in a mode, keys on either, failover, a GFC 600 with it, no loop.
- `panels/all/aphead_test.go`: a Honeycomb Bravo's buttons working it.
- `panels/all/stec_test.go`: the whole chain on the bus with the demo
  aircraft and a GTN: STB with the servos released, HDG to the bug with ALT, then GPSS onto a GTN
  direct-to, then AP DISC.
