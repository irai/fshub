# Check record: yoke shake and servo review (2026-12-04)

## Sources

- *GFC 600 Pilot's Guide*, 190-01488-00 Rev H, sections 1.2 (the flight
  director computes, the smart servos move the surfaces), 2.5 (NAV, GPS
  roll steering). The guide gives no gains or rates.
- FAA *Advanced Avionics Handbook*, FAA-H-8083-6, chapter 4, Automated
  Flight Control: the flight director works out the commands and the
  servos carry them out; NAV keeps the CDI centred; GPS steering (GPSS)
  follows the navigator's path to the active waypoint more closely than
  NAV on the needle; HDG can bank abruptly on a large change; modes arm,
  then capture; autotrim. It is a pilot's handbook and gives no control
  laws.
- No trainer exists for the GFC 600.
- The second recording of fshub flying MSFS 2024 (see
  `2026-12-04-pitch-swing-in-turbulence.md`), read again for the aileron
  and elevator: 40 s, HDG and ALT, level and then a 19° turn.
- Servo practice, public: fly a profile, feed its rate forward and correct
  what is left; keep the gain of a rate loop inside what the loop's delay
  allows; schedule gains on the surface's strength; damp the attitude's
  rate, not the body's, in a turn.

## What was seen in MSFS

The pilot reported the stick shaking, more in a turn.

| Signal | Level flight | In and out of the turn |
|---|---|---|
| Aileron command | turns back about 9 times a second, by 0.02 to 0.08 | bursts of 0.15 to 0.3 every 0.3 s |
| Bank | within 0.3°, moving slowly | follows the command |
| Elevator command | small steps, turning back 2 to 4 times a second | swings ±0.04 with the yaw |
| Aileron during the 5°/s roll-in | about 0.04 | |

The aileron worked all the time while the bank hardly moved. From the
roll-in, full aileron rolls that aircraft about 125 deg/s at 115 kt.

## Causes

1. **Roll rate gain too high for the simulator's delay.** The aileron
   was 0.07 per deg/s of roll rate error. On the demo aircraft (50 deg/s
   at full aileron, no delay) that loop gain is 3.5; on the MSFS aircraft
   it is about 9. With a frame or two of delay each way the loop rings,
   and the deadzones added earlier only held it to a small, fast shake.
   The demo aircraft with 125 deg/s, a 0.15 s roll time constant and
   80 ms of control delay did it harder: the aileron hit its limits,
   turning back 4.4 times a second.
2. **The roll rate fed forward was the command differentiated.** Noise in
   the heading or the speed went to the aileron as roll rate.
3. **Pitch damping used the body's pitch rate.** In a turn a banked
   aircraft feels part of the turn as pitch rate (1 deg/s at standard
   rate) and every swing of the nose as more. The elevator was pushed
   down in each turn and shook with the yaw: on the delayed demo
   aircraft it turned back 4.5 times a second in the turn and 0.1 level.
4. **NAV on GPS corrected with the CDI.** The course came from the
   navigator's roll steering, the deviation from the CDI, and the two
   differ in a hold. A turn of the steered path was flown on track error
   alone, which needs 11° of error for a standard rate turn.

## Changes

Servos (`panels/sim/servo.go`):

- **A profile.** The bank the servos fly follows the command as a
  critically damped model (5 rad/s) inside the roll rate limit and
  20 deg/s² of roll acceleration. Its roll rate is clean.
- **Two ways to the aileron.** Forward: the aileron that gives the
  profile's roll rate on this aircraft, with nothing read back. Back: the
  bank error is closed at 2/s and roll rate that was not asked for is
  opposed with the aileron that would give that rate (`RollDamp` 1). A
  rate loop gain near 1 has no crossover to ring at, whatever the delay.
- **Roll power is learned.** Both ways go through `rollPower`, the roll
  rate full aileron gives at 120 kt. It starts at 80 deg/s. Each roll the
  flight director commands of 8° or more is a measurement: the bank
  gained over the aileron used. One roll moves the figure by at most 1.5
  times; a weaker aileron (more gain) is believed more slowly. It is
  kept between engagements. Gains scale with the speed, not its square.
- **The roll rate deadzone is gone.** It hid the ringing.
- **Pitch damping** uses the pitch attitude's rate, q·cos(bank) −
  r·sin(bank). The rate filter is 40 ms, not 80.

Flight director (`afcs.go`), NAV on GPS with roll steering:

- the deviation is from the steered path (`SteerXTKNM`), in CDI full
  scales as before;
- the bank the path's turn needs, atan(ground speed × turn rate / 1091),
  is commanded at once, from the rate the steering course turns at. A
  jump of more than 3° in one step is a new leg and is not counted.

Demo aircraft: `RollPower`, `RollTau` and `ControlDelay` options, and
body pitch and yaw rates as a banked aircraft feels them.

**Kept by aircraft.** The gateway keeps the roll power, the number of
rolls it was measured in and the trim strength by the aircraft's title, in
`<user cache dir>/fshub/servo/servo.json`. It loads them when the
simulator names the aircraft, saves them when the servos disengage (and
once a minute while engaged), and starts a new aircraft from the defaults.
The file holds the servos' own measurements only. It stays on that host: a
gateway on another host learns again. The demo aircraft has no title and
keeps nothing. `TestServoKeepsLearnedByAircraft` covers it.

## Evidence

- `TestServoNoShakeWithDelay` (125 deg/s, 0.15 s, 80 ms delay, rate noise
  ±0.15 deg/s): level and in 18° turns the aileron swings 0.003 and
  turns back about once a second, by half its deadband; the elevator 0.1
  times a second. Before: aileron swing 1.2 (limit to limit), 4.4 turns a
  second, elevator 4.5 in the turn. Roll power taken as 80, 120, 128,
  132 after each roll.
- `TestServoLearnsRollPower`: aircraft rolling 30, 50, 125 and 250 deg/s,
  60 ms delay. After six rolls the figure is 38, 55, 135 and 279, and all
  four fly the roll-out within 0.65° of the profile, with no overshoot.
- In gusts (not kept as a test): thirty rolls in moderate turbulence
  left the figure between 0.7 and 1.5 times the truth; in the storm
  between 0.55 and 1.1.
- `TestNAVFollowsRollSteering`: a steered path turning at 3°/s with the
  track on it gives 18° of FD bank; level after the turn, after a jump of
  the course, and with the CDI at full scale while on the steered path.
- `TestServoAltitudeHoldInTurbulence`: the bank now swings 9.9° peak to
  peak in the storm, more than the stiffer loop allowed; the limit in the
  test went from 8° to 12°.
- `go test ./...`, `go vet ./...` pass.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| The servos carry out the flight director's commands | PG 1.2; FAA ch. 4 | `TestServoHoldsBank`, `TestServoTurnEntryNoOvershoot` |
| Steady controls, level and in a turn | fshub; MSFS recording | `TestServoNoShakeWithDelay`, `TestServoStillInLevelFlight` |
| The same turn entry on any aircraft | fshub | `TestServoLearnsRollPower` |
| NAV follows the navigator's steered path | PG 2.5; FAA ch. 4 (GPSS) | `TestNAVFollowsRollSteering` |

## What differs or is not done yet

- Not flown in MSFS or X-Plane. The shake was measured in MSFS and
  reproduced on the demo aircraft with a delay; the fix is tested on the
  demo aircraft only. The simulator's real delay is not measured.
- The roll servo is softer: gusts move the bank more than before (about
  10° peak to peak in the demo's storm). That is the price of a steady
  yoke with the delay in the loop.
- The elevator's strength is not learned. The pitch gains are still
  fixed in elevator, and suit the demo aircraft.
- Roll power learned in a storm can be 0.55 of the truth, which nearly
  doubles the roll gains until calmer rolls correct it.
- The steering turn rate is taken from the steering course as it
  arrives (10 Hz), smoothed over 1 s. Fly-by turns on a real route with
  the new lead have not been flown; the route tests in `panels/all`
  pass.
- VOR and LOC tracking are unchanged.
- A trim strength learned in gusts is too high, and it is now kept too:
  the trim is slow until later engagements give it back, one step each.