# GFC 600 autopilot (`garmin.gfc600`, GFC#n)

fshub's own autopilot. It flies the aircraft through the flight controls and
leaves the simulator's autopilot off, so it couples to fshub's navigators
(GTN, GNS, GNC) the same way in MSFS, X-Plane and the demo aircraft.

The behaviour follows the GFC 600 Pilot's Guide, 190-01488-00 Rev H. Its
section numbers are cited as "PG". The clean-room rules in
[gns/README.md](../../../gns/README.md) apply: the guide is the only source.
Nothing is copied from Garmin artwork.

## How it is split

The real GFC 600 is split between the GMC 605 mode controller and the
servos, which hold the autopilot computer (PG 1.2). fshub does the same:

| Part | Where | What it does |
|---|---|---|
| GFC panel (`garmin.gfc600`) | any instance | Keys, modes, flight director. Reads attitude, air data, the heading bug and selected altitude, and the selected nav source. Publishes `AFCS_STATE` for displays and `SERVO_CMD` (bank and pitch to hold, axes to drive). |
| Servos (`sim.Servo`) | the gateway's sim panel | Holds the commanded bank and pitch with the aileron and elevator: the bank follows a smooth profile, the aileron for the profile's roll rate is applied at once and what the aircraft did is read back and corrected, both through the aircraft's roll power, which the servos learn in each commanded roll. The gateway keeps what they learn (roll power and trim strength) by aircraft title in `<user cache dir>/fshub/servo/servo.json`, so the next flight in that aircraft starts with it. Pitch damping uses the rate of the pitch attitude, not the body's pitch rate, so a turn does not move the elevator. Damps yaw with the rudder (it opposes the yaw rate the turn does not account for, and centres the slip ball slowly), and moves the trim to unload the elevator. Runs every 20 ms next to the simulator. Publishes `SERVO_STATUS`. |
| Simulator handler (`fs.FlightControls`) | gateway | Moves the controls: the demo aircraft's model, MSFS axis events, X-Plane joystick overrides. |

This keeps the network rule that only the sim panel writes to the
simulator, and it keeps bus delays out of the attitude loop.

Several GFCs can be in one cockpit. Each is a unit of an AP system
(`panels/avsys`): AP 1 unless the cockpit profile moves it. Every GFC runs
and sends `SERVO_CMD`, and none knows whether it flies the aircraft. The
servos take the commands of AP 1's active unit: the first GFC on AP 1 to
send, until it stops. The GFCs on one AP system are one autopilot: they
share engagement, modes and references (`share.go`, object
`afcs.settings`), so a key on any of them shows on all. Switch the active
one off and the next GFC on AP 1 takes over and flies on in the same
modes. A GFC that comes back is second in line and takes the system's
settings. A GFC on AP 2 is a separate autopilot.

With another type of autopilot on the same AP system (a System 50) a GFC
shares the modes both have: AP, FD, HDG, NAV, APR, ALT, VS and IAS with their
references (`apshare.go`, label `AP_SHARED`). While another unit flies, of
either type, the GFC is a standby: it shows that unit's modes, changes none by itself, and
its keys work that unit. A mode the flying unit does not have goes out again.

The autopilot the pilot switches on, with AP off everywhere, becomes the
active unit, in place of the first in. So AP pressed on a GFC, after AP off on
a System 50, gives the flight to the GFC. No key does that while one flies.

The servos must hold roll and pitch within 1.5 s of the engagement, else
the AP disconnects abnormally (PG 2.1). After that a servo fault
disconnects at once. Servos that let go with no fault get another 1.5 s:
that is a failover, when they engage again for the next GFC.

The servos let go of the controls and report why when:

- `SERVO_CMD` stops arriving (2 s; until then they hold the last attitude);
- the simulator's autopilot comes back on;
- pitch goes past ±50° or bank past ±75° (PG 2.1);
- the simulator stops sending data.

After a fault they stay off until the GFC sends a command with no axes. The
GFC then shows an abnormal disconnect: AP flashes red until acknowledged.

When the servos engage they switch the simulator's autopilot off.

On MSFS and X-Plane, `AP_STATE` stays the simulator's own autopilot, which
is off while the GFC flies. The demo aircraft has no autopilot of its own:
the GFC is its autopilot. The sim panel's `AFCSDisplay` extension passes
the state of AP 1's active GFC to it (`fs.AutopilotDisplay`), so its
`AP_STATE` shows AP on, in the GFC's modes. The heading bug, selected
altitude and VS stay the aircraft's, as the panels set them. The demo's
own HDG, NAV and ALT are a test pilot for the Demo Aircraft window; they show
in `AP_STATE` only when no GFC is running.

## Inputs

| Input | From |
|---|---|
| Attitude, air data | `ATTITUDE`, `AIR_DATA` from the bound AHRS and ADC |
| Heading bug, selected altitude | `AP_STATE` (`HeadingLock`, `AltitudeTarget`). The GMC 605 has no knobs for them (PG 2.3, 2.5); they are set on the PFD (GDU 1210) or any panel that sets `HEADING_BUG` and `AP_ALTITUDE`. |
| Nav source | `CDI_SOURCE` from the gateway's coupler: the navigator's `NAV_SOLUTION` (with its glidepath) and `GPS_STEERING` on GPS; on VLOC, `NAV_RECEIVER` (with the glideslope), with LOC told from VOR by the NAV 1 frequency |
| Servo state | `SERVO_STATUS` |

## Controls

Keys: `AP`, `FD`, `YD`, `LVL`, `HDG`, `NAV`, `APR`, `BC`, `VNV`, `ALT`,
`VS`, `IAS`. Yoke controls: `DISC` (AP DISC / TRIM INT) and `CWS`. The
wheel: `UP` and `DN` keys, the `WHEEL` knob, or a drag on the screen's
wheel. CWS is a toggle on the screen: press to hand-fly, press again to
take the new references.

The screen is laid out as the GMC 605 in the guide's equipment figure
(PG 1.2): AP, FD and YD stacked on the left with their LEDs; the LCD
across the top; HDG, NAV, APR, BC, the photocell, VNV, IAS and VS in a row
under it; LVL (blue) above ALT right of the LCD; and the wheel on the far
right, with DN printed at its top and UP at its bottom. As on a trim
wheel, rolling it down (a drag down, or a touch on its lower half) is nose
up. AP DISC and CWS are not on the GMC 605 (PG 1.4); they are in a strip
labelled YOKE under the unit.

## Done in this version

| Mode | Behaviour | PG |
|---|---|---|
| AP, FD, YD | AP with FD off engages in ROL and PIT, with YD. No engagement past ±50° pitch or ±75° bank, or without servos (`AP FAIL`). FD key disabled while AP is engaged. | 2.1, 1.4 |
| Disconnect | AP key or AP DISC: AP flashes amber for 5 s. AP DISC also turns YD off. Servo fault, attitude limits or lost attitude: AP flashes red until the AP key or AP DISC acknowledges it. | 2.1 |
| ROL | Levels the wings under 6° of bank, holds 6° to 20°, holds 20° beyond that. Levels the wings after a reversion. | 2.5 |
| HDG | Flies the heading bug and turns the way the bug was turned, even past 180°. A turn of more than 330° reverses. | 2.5 |
| NAV | GPS (roll steering when the navigator gives it: the steered path's course and deviation, and the bank its turn needs, commanded at once: from the navigator's turn rate ahead, or else from how fast the steering course turns), VOR, LOC. On GPS the cross-track gain is held where it would be underdamped, on a narrow approach scale. Arms above half-scale deflection and captures below. Reverts to ROL wings level when the source or frequency changes. | 2.5 |
| APR | Approach mode on the selected source: GPS (arms GP), LOC (arms GS), VOR (VAPP, tracked more tightly than VOR NAV). Arms above half scale, captures below; LOC does not capture more than 105° off its course. The other modes stay active while it is armed (HDG and ALT on vectors). APR again cancels it; NAV cancels GS and GP. | 2.5, 1.4 |
| GP | Armed by APR on GPS. Captures on reaching the navigator's glidepath (within a quarter of full scale) with GPS active, the CDI under full scale and no SUSP, then flies down it. The selected altitude is not captured. Reverts to PIT if the glidepath is lost or GPS is no longer active. | 2.3 |
| GS | Armed by APR on LOC. Captures on reaching the glideslope once LOC is active, then flies down it; reverts like GP. | 2.3 |
| LVL | Engages AP if off. Clears every mode and holds wings level and 0 fpm. | 2.3 |
| PIT | Holds pitch; the wheel moves 0.5° per click. | 2.3 |
| VS | Holds the rounded VS; the wheel moves 100 fpm per click. | 2.3 |
| IAS | Holds the speed with pitch; the wheel moves 1 kt per click, and nose up slows down. | 2.3 |
| ALT | Holds the altitude rounded to 10 ft; the wheel moves 10 ft per click, within 200 ft of the aircraft. | 2.3 |
| ALTS | Armed in PIT, VS and IAS. Captures toward the selected altitude, hands over to ALT within 50 ft, and goes to PIT with ALTS re-armed if the selected altitude changes. | 2.3 |
| Lost data | Lost air data puts the vertical modes in PIT (`AIRDATFAIL`). Lost attitude turns the FD off. | 2.1 |
| Autotrim | The servos move the trim to unload the elevator, slowly and in proportion to the load. They learn how strong the aircraft's trim is next to its elevator: trim that hunts is taken for stronger, and moved less. `ELE TRM UP` or `DN` shows when the elevator still carries a load. | 2.2 |
| CWS | Releases pitch and roll, then takes the new references. | 1.4 |
| After a move | Not in the guide: a real aircraft never jumps. When the instructor station moves the aircraft (an altitude or position change no aircraft can fly), the modes take new references there. The GFC then sets the heading bug to the heading (a `HEADING_BUG` write, as the pilot pushing the HDG knob) and, once the bug shows it and the servos answer, engages AP in HDG and ALT at the new heading and altitude, within 20 s. This gives the pilot time to take over: with the AP off the aircraft spirals within a minute, and the old ALT would fly back to the old altitude. | — |
| Annunciations | Active modes large, armed modes small; a mode that changed by itself flashes for 10 s; up to four messages; key lights. The GDU 1210 PFD shows the same modes and the flight director. | 1.5 |

## Not done yet

- BC and VNV. The keys show `DISABLD KEY`.
- GA, overspeed and underspeed protection, ESP, EDM, Low Bank, Smart
  Glide, reversionary GPS track and the preflight test.
- The aural alerts (disconnect tone, "AIRSPEED").
- Not flown in X-Plane yet. The test is written
  (`panels/all/gfc600_approach_live_test.go`) but was not run: see the
  check record. X-Plane's control signs are still unchecked
  (`xplane/controls_live_test.go`).
- GS has been tested with made-up inputs only. The glideslope's sign and
  scale from `NAV_RECEIVER` have not been checked against a simulator.
- Per-aircraft gains and limits. Today every aircraft uses
  `DefaultConfig` and `DefaultServoGains`, which suit the demo aircraft
  and light singles. The aircraft profile is the place for them.

## Numbers the guide leaves to the aircraft

The guide leaves these to the flight manual supplement (PG 2.2). They are
in `Config`:

| Value | Default |
|---|---|
| FD bank limit in HDG and NAV | 25°, and never more than standard rate (3°/s) |
| FD pitch limits | +15° / −10° |
| VS range | ±2000 fpm |
| IAS range | 60–200 kt |
| FD roll and pitch rates | 5°/s, 2°/s |
| Level-off (ALTS, ALT) | the VS falls at a steady 60 fpm per second toward the altitude (√(2·a·h)), then 15 fpm per foot in the last feet |
| ALTS capture start | where that level-off needs to start, with a 25% lead, never under 100 ft (ALT takes over at 50 ft, so ALTS stays visible): 100 ft at 700 fpm, 160 ft at 1000 fpm |
| Turn rate | standard rate: the FD bank is at most atan(3·TAS/1091), about 17° at 120 kt TAS, and never over the FD bank limit |
| Mistrim message | elevator load over 0.15 |
| GS and GP capture | within a quarter of the deviation's full scale |
| GS and GP path law | the path's descent rate (ground speed × tan of the path angle; 3° for a glideslope) plus 3 fpm per foot off the path, at most ±600 fpm |
| GS full scale | ±0.7° turned into feet at the DME distance (4 NM without DME) |

## Testing

- `afcs_test.go`: the mode rules against the guide, with made-up inputs.
- `draw_test.go`: the screen. Set `GFC_SCREENSHOTS` to a folder to save PNGs.
- `panels/sim/servo_test.go`: the servos fly the demo aircraft. They hold
  the bank against its roll drift, trim in a climb, centre the ball, and
  let go on each fault. `TestServoAltitudeHoldInTurbulence` holds an
  altitude in a storm (the demo aircraft's gusts, `demo.SetTurbulence`)
  with the trim from half to eight times as strong as the elevator
  (`demo.Options.TrimPower`), then checks that nothing is left swinging
  in calm air. `TestServoNoShakeWithDelay` flies an aircraft that rolls fast with 80 ms of control delay, level and in turns, and counts how often the aileron and elevator turn back; `TestServoLearnsRollPower` flies the same turn on aircraft that roll 30 to 250 deg/s. `TestServoYawDamperInTurn` flies a turn on the demo
  aircraft's Dutch roll, in calm air and in a storm.
- `panels/all/gfc600_test.go`: the whole chain over the bus, about a minute
  of flight. The GFC on one instance and the demo aircraft on the gateway:
  HDG, then VS to ALTS to ALT, then NAV onto a GTN direct-to.
- `panels/all/gfc600_move_test.go`: the instructor moves the demo aircraft
  with the AP off and the bug elsewhere; the GFC sets the bug, engages AP
  in HDG and ALT, and holds the new heading and altitude.
- `panels/all/gfc600_apr_test.go`: the RNAV 36 (LPV) at the fictional
  KXMP on the demo aircraft, coupled to a GTN over the bus: APR armed in
  HDG and ALT, GPS then GP captured, down the glidepath. About 90 s of
  flight.
- `panels/all/gfc600_approach_live_test.go` (tag `integration`): flies
  RNAV 16R at YSSY on a GTN and on a GNS, and the ILS 16R on VLOC, in a
  running X-Plane with X-Plane's own procedures. It needs the aircraft
  already flying: X-Plane 12 leaves an aircraft moved from the ground
  stuck as "on ground" in the air. Not run yet.
- `panels/all/gfc600_live_test.go` (tag `integration`): flies the aircraft
  loaded in MSFS through a private in-process cockpit, so a running fshub
  is left alone. The sequence is LVL, ALT, a 30° HDG turn, then VS to
  ALTS to ALT. It moves the aircraft, so it runs only with
  `FSHUB_LIVE_FLY=1`, and a watchdog hands back to the simulator's
  autopilot past 35° of bank, 15° of pitch or under 70 kt.
  `msfs/controls_live_test.go` checks the axis signs.

The two demo-aircraft flights run in a `testing/synctest` bubble: the
aircraft and every timer use a fake clock, so each flight takes well under
a second of real time.

```powershell
$env:FSHUB_LIVE_FLY=1; install\test.ps1 -Only panels/all -Tags integration -Run LiveGFC
```

Check records are in [checks/](checks/).
