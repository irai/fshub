# Check record: pitch swing in turbulence (2026-12-04)

## Sources

- *GFC 600 Pilot's Guide*, 190-01488-00 Rev H, section 2.2 (trim): the
  autopilot trims to unload the pitch servo, and shows `ELE TRM UP` or
  `DN` when the load stays. The guide gives no trim rates or gains; the
  numbers here are fshub's own.
- No trainer exists for the GFC 600.
- A recording of fshub flying MSFS 2024 at YBTH with storms about, in GPS
  and ALT, taken from the bus by a listener with no panels (40 s of
  `ATTITUDE`, `AIR_DATA`, `SERVO_CMD`, `SERVO_STATUS`, `AFCS_STATE`).

## What was seen in MSFS

The pilot reported the autopilot swinging the nose up and down, with
`ELE TRM UP`, stopping on AP DISC. The recording showed a steady swing
with a period of about 11.6 s:

| Signal | Swing |
|---|---|
| Pitch | −9° to +11° |
| Vertical speed | ±2000 fpm |
| Altitude | 5740 to 5875 ft (ALT reference 5810) |
| FD pitch command | a triangle, at the 2°/s FD pitch rate all the time |
| Elevator | ±0.5 (the limit is 0.6) |
| Trim | a sawtooth from −0.10 to +0.21, at the full trim rate (0.05/s) |
| Elevator load | ±0.38 (the message shows above 0.15) |

Roll stayed within 0.6° of level.

At each pitch peak the trim was at its nose-up end and the elevator was
pushing against it. With the pitch rate near zero the elevator balances
the trim, which gives the strength of the trim next to the elevator:
0.25 of elevator against 0.11 of trim at the top, 0.34 against 0.15 at
the bottom. The trim of that aircraft is about 2.3 times as strong as its
elevator.

## Cause

Autotrim moved the trim at a fixed rate whenever the elevator carried
more than 0.01, and took the same amount off the pitch integrator, as if
trim and elevator were equally strong. With a trim 2.3 times as strong,
each move left 1.3 times as much again on the aircraft, in the direction
the trim was moving. The pitch followed the trim, the trim overshot and
came back. In calm air the loads stay too small to start it. In gusts
the pitch errors are large, the integrator counted them in full (up to
0.4 of elevator per swing), and the swing kept itself going.

The demo aircraft did the same once its trim was made 2.3 times as
strong as its elevator and it was given gusts: a 12 s swing, pitch 20°
peak to peak, vertical speed ±2500 fpm, the elevator at its limit and the
trim a sawtooth over 0.35. With the trim four times as strong, moderate
gusts were enough.

## Changes

- Autotrim moves the trim in proportion to the load (0.3 of it per
  second, at most 0.05 of elevator per second), not at a fixed rate.
- The servos learn the trim's strength (`trimPower`). They start at 1.
  When the trim turns back by 0.01 twice within 20 s it is hunting, and
  they take it for 1.5 times stronger, up to 16: it moves that much
  less, and each move takes that much more off the integrator. Too high
  a figure only trims more slowly. One step is given back at each
  engagement.
- The pitch integrator counts at most 1.5° of error.
- A servo that leaves its deadband moves to half the deadband short of
  the command. Moving all the way made the elevator step back and forth
  about once a second in still air.

## Evidence

- `panels/sim`: `TestServoAltitudeHoldInTurbulence`, with the trim 0.5,
  1, 2.3, 4 and 8 times as strong as the elevator. In a storm (gusts of
  12 ft/s RMS vertical, 8 deg/s roll, 6 kt along the path): pitch swings
  9° to 11° peak to peak, vertical speed about 3300 fpm, altitude within
  60 ft, trim under 0.02. Holding the pitch (PIT) in the same gusts gives
  5° and 2300 fpm, so the gusts are most of it. Back in calm air: pitch
  within 0.14°, vertical speed within 30 fpm, altitude within 5 ft.
  Before the change, at 2.3: pitch 20°, vertical speed 5000 fpm, trim
  0.35.
- `panels/sim`: `TestServoTrimsAnyTrimPower`: in a climb the pitch holds
  within 0.04° and the load is under 0.01 for every trim strength. The
  servos took the trim for 1, 1.5, 1.5, 3.4 and 5.1.
- `TestServoStillInLevelFlight`: the aileron, elevator and rudder moved
  2, 3 and 0 times in 10 s.
- The other servo and GFC 600 tests pass unchanged.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Autotrim unloads the elevator | PG 2.2 | `TestServoHoldsPitchAndTrims`, `TestServoTrimsAnyTrimPower` |
| No pitch swing with a trim stronger or weaker than the elevator | fshub; MSFS recording | `TestServoAltitudeHoldInTurbulence` |
| Controls still in steady flight | fshub | `TestServoStillInLevelFlight` |

## What differs or is not done yet

- Not flown in MSFS or X-Plane after the change. The cause was measured
  in MSFS and reproduced on the demo aircraft; the fix was tested on the
  demo aircraft only.
- The demo aircraft's gusts are a simple model (three filtered noises),
  not the simulator's weather.
- In gusts the servos take the trim for stronger than it is (11 to 16 in
  the storm test), because gusts make the trim turn back too. The trim is
  then slow until the next engagements, which give one step back each.
- In ALT in a severe storm the pitch moves about twice as much as with
  the pitch held, because the vertical speed law follows the gusts. It is
  bounded and was left as it is.
- The roll and pitch rate loops have not been checked against the delay
  of a real simulator. The recording showed no roll problem.

## Second flight: yaw swing in a turn

Flown again in MSFS 2024 with the changes above, same weather. A second
recording from the bus (40 s, HDG and ALT):

- Level flight: pitch within 0.5°, altitude within 5 ft, the trim moving
  slowly one way, elevator load under 0.05. The pitch swing is gone.
- In a 19° banked turn the heading advanced in jerks and the rudder swung
  with it every 1.8 s, growing from 0.03 to 0.15 in 8 s. The pitch moved
  ±1° with it. The pilot found it stops with YD off.

Cause: the yaw damper was the slip ball alone (rudder = 0.6 of the ball
plus its integral). The ball lags the sideslip, so the rudder pushed the
aircraft's Dutch roll on instead of damping it. Wings level, the ball
stays inside the servo's deadband and the rudder does not move; in a turn
it works all the time.

Change: the rudder opposes the yaw rate that the turn does not account
for (the body yaw rate less 1091·sin(bank)/IAS, washed out over 3 s), and
follows the ball smoothed over 1 s with lower gains. The sign of the yaw
rate from MSFS was read live in a left turn (`TestLiveControlsRead`):
bank −18.8°, heading falling 2.6°/s, yaw rate −2.6 to −3.7. Nose right
is positive, as the servos take it.

The demo aircraft's sideslip is now a Dutch roll (1.8 s, lightly damped)
with a ball that lags it, and it has side gusts. With the old rudder law
it swung in a calm turn until the ball hit its stops, more strongly than
MSFS did.

Evidence: `TestServoYawDamperInTurn`. Calm 18° turn: yaw rate within
0.09 deg/s, rudder still, ball within 0.002. Storm: the yaw rate swings
9.2 deg/s with the damper and 13.6 without. `TestServoYawDamperCentresTheBall`
passes.

Not done: not flown after this change. The rudder's strength in MSFS is
not known, so the damping gain (0.02 of rudder per deg/s) is a careful
guess. The demo's ball lag (0.3 s) and Dutch roll damping are guesses
that give the swing seen, not measurements.