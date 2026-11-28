# Check record: GFC 600 first slice (2026-11-28)

## Sources

- *GFC 600 Pilot's Guide*, 190-01488-00 Rev H (September 2021), sections
  1.2, 1.4, 1.5 (equipment, controls, display), 2.1 (engagement and
  disconnect), 2.2 (trim), 2.3 (vertical modes) and 2.5 (lateral modes).
  The guide was read and summarised in our own words; no text or figures
  are copied.
- No trainer: Garmin has no GFC 600 trainer. Everything here is from the
  guide alone, and it has not been compared with a real unit.

## Evidence

- Tests, all on the demo aircraft and made-up inputs:
  - `panels/garmin/gfc600`: `TestEngageDefaults`, `TestEngageRefused`,
    `TestROLReference`, `TestWheel`, `TestAltitudeCapture`,
    `TestAltitudeChangeDuringCapture`, `TestNAVArmCaptureRevert`,
    `TestHDGTurnsTheWayTheBugWasTurned`, `TestDisconnects`, `TestLVL`,
    `TestCWS`, `TestScreens`.
  - `panels/sim`: `TestServoHoldsBank`, `TestServoHoldsPitchAndTrims`,
    `TestServoYawDamperCentresTheBall`, `TestServoLetsGo`,
    `TestServoEngagementLimits`.
  - `panels/all`: `TestGFC600FliesTheDemo`. Over the bus, the aircraft
    turned 60° in HDG, climbed 400 ft at 700 fpm, captured the altitude
    through ALTS and ALT, then intercepted and tracked a GTN direct-to in
    NAV to within 0.2 NM, holding the altitude. The simulator's autopilot
    stayed off throughout.
  - `panels/garmin/gdu1210`: `TestGFCAnnunciations`.
- Screens were rendered and looked at: the controller in the off,
  HDG/VS and abnormal-disconnect states, and the GDU 1210 PFD with the
  GFC's modes and flight director.
- Flown live in MSFS 2024 twice (`TestLiveGFCFliesMSFS`), in a light
  single at about 5,500 ft:
  - LVL, engaged at 84 kt in a climb: wings level within 0.2°, VS brought
    to about 50 fpm;
  - ALT: held within ±5 ft for 20 s;
  - HDG, bug 30° right: peak bank 21.6° (FD 18.7°), on the bug within
    0.5°, altitude within 10 ft. The roll integrator wound up during the
    roll-in. After the servo fix (it feeds the commanded roll rate
    forward and integrates only within 3° of the target), two more
    flights peaked 0.4° and 0.7° over the FD and rolled out on the bug;
  - VS +500 fpm: 430–760 fpm, then ALTS and ALT at the selected
    altitude. The first flights crept for 20–40 s near the end; after
    the level-off was retuned (below), a third flight was level within
    10 ft 9.5 s after ALTS captured at 458 fpm, with a 3 ft overshoot;
  - autotrim kept the elevator load under 0.03 throughout.
  - the yokes shook all the time, level and in turns. A frame-rate
    recording (read only, while fshub flew) showed the roll rate swinging
    ±0.1 deg/s at about 4 Hz in level flight, the aileron following it
    by ±0.01 and the elevator by ±0.005 every frame. The servos now
    filter the body rates (80 ms), ignore roll rate errors under 0.2
    deg/s, and move a surface only when the command changes by more than
    0.005. Not yet flown live after the change.

  Before flying, `msfs/controls_live_test.go` pulsed each axis to find
  its sign. The aileron and rudder events were reversed. The core pitch
  (`ATTITUDE INDICATOR PITCH DEGREES`) was also reversed in every fshub
  build: it read −22° in a 3,000 fpm climb. All three are fixed.
- Not flown in X-Plane.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| AP with FD off engages in ROL and PIT, with YD, and arms ALTS | PG 2.1, 2.2, 2.3 | `TestEngageDefaults` |
| FD key does nothing while AP is engaged | PG 1.4 | `TestEngageDefaults` |
| No engagement past ±50° pitch or ±75° bank | PG 2.1 | `TestEngageRefused`, `TestServoEngagementLimits` |
| ROL: level under 6°, hold 6° to 20°, hold 20° beyond | PG 2.5 | `TestROLReference` |
| ROL after a reversion levels the wings | PG 2.5 | `TestNAVArmCaptureRevert` |
| Wheel: PIT 0.5°, VS 100 fpm, ALT 10 ft within 200 ft, IAS 1 kt with nose up slowing | PG 2.3 | `TestWheel` |
| ALTS armed in PIT, VS and IAS; ALTS then ALT within 50 ft; selected altitude moved during ALTS reverts to PIT with ALTS armed | PG 2.3 | `TestAltitudeCapture`, `TestAltitudeChangeDuringCapture` |
| NAV arms above half scale, captures below, shows the source (GPS, VOR, LOC) | PG 2.5 | `TestNAVArmCaptureRevert` |
| Nav source change reverts NAV to ROL wings level | PG 2.5 | `TestNAVArmCaptureRevert` |
| HDG turns the way the bug was turned, even past 180° | PG 2.5 | `TestHDGTurnsTheWayTheBugWasTurned` |
| Turn rate at most standard rate | PG 2.5 | `TestGFC600FliesTheDemo` (18° bank at 130 kt TAS); live in MSFS (FD 15–17° at 105–120 kt) |
| Turn entry follows the FD without overshoot | fshub | `TestServoTurnEntryNoOvershoot`; live in MSFS (0.4°, 0.7°) |
| Manual disconnect: AP amber flash 5 s; AP DISC also turns YD off | PG 2.1, 2.2 | `TestDisconnects` |
| Abnormal disconnect: AP red flash until acknowledged; first AP press acknowledges | PG 2.1 | `TestDisconnects` |
| LVL engages the AP, clears every mode, wings level and 0 fpm | PG 2.3 | `TestLVL` |
| CWS releases the servos and resyncs PIT and ROL | PG 1.4 | `TestCWS` |
| Autotrim unloads the elevator in a sustained climb | PG 2.2 | `TestServoHoldsPitchAndTrims` |
| Controls still in steady flight (no yoke shake) | fshub | `TestServoStillInLevelFlight` |
| Display: active modes large, armed small, captures flash, up to four messages | PG 1.5 | `TestScreens` (looked at) |

## What differs or is not done yet

- APR, BC and VNV show `DISABLD KEY`. GS, GP, VAPP, VPTH, GA,
  overspeed and underspeed protection, ESP, EDM, Low Bank, Smart Glide,
  reversionary track, PFT and the aural alerts are not built.
- The guide gives no capture point or level-off law for ALTS. fshub
  reduces the VS at a steady 60 fpm per second toward the altitude, then
  in proportion over the last feet. ALTS starts where that needs to
  begin, with a 25% lead. A proportional law (VS = k·h) had left an
  exponential tail of 20–40 s in MSFS.
- The guide gives no load threshold for the mistrim messages. fshub uses
  an elevator load of 0.15.
- CWS is a toggle on the screen, not a held button.
- The GMC 605 is monochrome with three coloured key lights. The panel's
  layout was our own at first; since 2026-11-29 it follows the unit in the
  guide's figure (see `2026-11-29-controller-face.md`).
- After an abnormal disconnect the GMC 605 also sounds a tone. There is no
  sound yet.
- FD limits, rates and the servo gains are fshub's own defaults (see
  README.md), not values from any aircraft's flight manual supplement.
