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
| Servos (`sim.Servo`) | the gateway's sim panel | Holds the commanded bank and pitch with the aileron and elevator, damps yaw with the rudder, and moves the trim to unload the elevator. Runs every 20 ms next to the simulator. Publishes `SERVO_STATUS`. |
| Simulator handler (`fs.FlightControls`) | gateway | Moves the controls: the demo aircraft's model, MSFS axis events, X-Plane joystick overrides. |

This keeps the network rule that only the sim panel writes to the
simulator, and it keeps bus delays out of the attitude loop.

The servos let go of the controls and report why when:

- `SERVO_CMD` stops arriving (500 ms);
- the simulator's autopilot comes back on;
- pitch goes past ±50° or bank past ±75° (PG 2.1);
- the simulator stops sending data.

After a fault they stay off until the GFC sends a command with no axes. The
GFC then shows an abnormal disconnect: AP flashes red until acknowledged.

When the servos engage they switch the simulator's autopilot off.

## Inputs

| Input | From |
|---|---|
| Attitude, air data | `ATTITUDE`, `AIR_DATA` from the bound AHRS and ADC |
| Heading bug, selected altitude | `AP_STATE` (`HeadingLock`, `AltitudeTarget`). The GMC 605 has no knobs for them (PG 2.3, 2.5); they are set on the PFD (GDU 1210) or any panel that sets `HEADING_BUG` and `AP_ALTITUDE`. |
| Nav source | `CDI_SOURCE` from the gateway's coupler: the navigator's `NAV_SOLUTION` and `GPS_STEERING` on GPS; on VLOC, `NAV_RECEIVER`, with LOC told from VOR by the NAV 1 frequency |
| Servo state | `SERVO_STATUS` |

## Controls

Keys: `AP`, `FD`, `YD`, `LVL`, `HDG`, `NAV`, `APR`, `BC`, `VNV`, `ALT`,
`VS`, `IAS`. Yoke controls: `DISC` (AP DISC / TRIM INT) and `CWS`. The
wheel: `UP` and `DN` keys, the `WHEEL` knob, or a drag on the screen's
wheel. CWS is a toggle on the screen: press to hand-fly, press again to
take the new references.

## Done in this version

| Mode | Behaviour | PG |
|---|---|---|
| AP, FD, YD | AP with FD off engages in ROL and PIT, with YD. No engagement past ±50° pitch or ±75° bank, or without servos (`AP FAIL`). FD key disabled while AP is engaged. | 2.1, 1.4 |
| Disconnect | AP key or AP DISC: AP flashes amber for 5 s. AP DISC also turns YD off. Servo fault, attitude limits or lost attitude: AP flashes red until the AP key or AP DISC acknowledges it. | 2.1 |
| ROL | Levels the wings under 6° of bank, holds 6° to 20°, holds 20° beyond that. Levels the wings after a reversion. | 2.5 |
| HDG | Flies the heading bug and turns the way the bug was turned, even past 180°. A turn of more than 330° reverses. | 2.5 |
| NAV | GPS (roll steering when the navigator gives it), VOR, LOC. Arms above half-scale deflection and captures below. Reverts to ROL wings level when the source or frequency changes. | 2.5 |
| LVL | Engages AP if off. Clears every mode and holds wings level and 0 fpm. | 2.3 |
| PIT | Holds pitch; the wheel moves 0.5° per click. | 2.3 |
| VS | Holds the rounded VS; the wheel moves 100 fpm per click. | 2.3 |
| IAS | Holds the speed with pitch; the wheel moves 1 kt per click, and nose up slows down. | 2.3 |
| ALT | Holds the altitude rounded to 10 ft; the wheel moves 10 ft per click, within 200 ft of the aircraft. | 2.3 |
| ALTS | Armed in PIT, VS and IAS. Captures toward the selected altitude, hands over to ALT within 50 ft, and goes to PIT with ALTS re-armed if the selected altitude changes. | 2.3 |
| Lost data | Lost air data puts the vertical modes in PIT (`AIRDATFAIL`). Lost attitude turns the FD off. | 2.1 |
| Autotrim | The servos move the trim to unload the elevator. `ELE TRM UP` or `DN` shows when the elevator still carries a load. | 2.2 |
| CWS | Releases pitch and roll, then takes the new references. | 1.4 |
| Annunciations | Active modes large, armed modes small; a mode that changed by itself flashes for 10 s; up to four messages; key lights. The GDU 1210 PFD shows the same modes and the flight director. | 1.5 |

## Not done yet

- APR (GS, GP, VAPP), BC and VNV. The keys show `DISABLD KEY`.
- GA, overspeed and underspeed protection, ESP, EDM, Low Bank, Smart
  Glide, reversionary GPS track and the preflight test.
- The aural alerts (disconnect tone, "AIRSPEED").
- Not flown in X-Plane.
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

## Testing

- `afcs_test.go`: the mode rules against the guide, with made-up inputs.
- `draw_test.go`: the screen. Set `GFC_SCREENSHOTS` to a folder to save PNGs.
- `panels/sim/servo_test.go`: the servos fly the demo aircraft. They hold
  the bank against its roll drift, trim in a climb, centre the ball, and
  let go on each fault.
- `panels/all/gfc600_test.go`: the whole chain over the bus, about a minute
  long. The GFC on one instance and the demo aircraft on the gateway: HDG,
  then VS to ALTS to ALT, then NAV onto a GTN direct-to.
- `panels/all/gfc600_live_test.go` (tag `integration`): flies the aircraft
  loaded in MSFS through a private in-process cockpit, so a running fshub
  is left alone. The sequence is LVL, ALT, a 30° HDG turn, then VS to
  ALTS to ALT. It moves the aircraft, so it runs only with
  `FSHUB_LIVE_FLY=1`, and a watchdog hands back to the simulator's
  autopilot past 35° of bank, 15° of pitch or under 70 kt.
  `msfs/controls_live_test.go` checks the axis signs.

```powershell
$env:FSHUB_LIVE_FLY=1; install\test.ps1 -Only panels/all -Tags integration -Run LiveGFC
```

Check records are in [checks/](checks/).
